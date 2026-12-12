// The world in 3D (3d-world.md section 10): a map's scene as the server sends it, the player predicted over it, the keys sent, and a new scene at each map change.
import type { TargetCamera } from '@babylonjs/core/Cameras/targetCamera';
import type { AbstractEngine } from '@babylonjs/core/Engines/abstractEngine';
import '@babylonjs/core/Lights/Shadows/shadowGeneratorSceneComponent';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { PrecisionDate } from '@babylonjs/core/Misc/precisionDate';
import type { Scene } from '@babylonjs/core/scene';

import { actions as actionData } from '@/gamedata/actions';
import { interest } from '@/gamedata/interest';
import { limits } from '@/gamedata/limits';
import { loot as lootData } from '@/gamedata/loot';
import { maps } from '@/gamedata/maps';
import { movement } from '@/gamedata/movement';
import { npcs as npcData } from '@/gamedata/npcs';
import { skills } from '@/gamedata/skills';
import { skillKeys } from '@/input/actions';
import type { Action } from '@/input/actions';
import { keyOf, keyTable } from '@/input/bindings';
import { backoff } from '@/lib/backoff';
import { FixedStep, ticksIn, tickTiming } from '@/lib/fixed-step';
import type { TickTiming } from '@/lib/fixed-step';
import { idempotencyKey } from '@/lib/id';
import { RequestError } from '@/net/socket';
import type { GameSocket } from '@/net/socket';
import { actionPoints } from '@/progression/actions';
import { keyable } from '@/progression/chains';
import { mobById } from '@/progression/mobs';
import { gateBetween } from '@/progression/places';
import { MARKER_TEXT, markerFor, npcById, npcsOn } from '@/progression/quests';
import type { Npc } from '@/progression/quests';
import { bonusAt, moveSpeedWithout, skillById, usedStage } from '@/progression/skills';
import type { Skill, Stage as SkillStage } from '@/progression/skills';
import { moveSpeedWith } from '@/progression/stats';
import { blocked } from '@/progression/statuses';
import type { StatusOn } from '@/progression/statuses';
import { ViewExpander } from '@/protocol/expand';
import { MobPose } from '@/protocol/messages';
import type { Data, PartyView } from '@/protocol/messages';
import type { Input } from '@/sim/input';
import { endClimb, endFlight, endSprint, plunge, unwinged } from '@/sim/step';
import type { Params, State, Way } from '@/sim/step';
import { height } from '@/sim/terrain';
import type { FighterLive } from '@/state/fighters';
import type { Spot as MapSpot } from '@/state/map-view';
import { isMember } from '@/state/party';
import type { PartyState } from '@/state/party';
import { picksInReach } from '@/state/pouches';
import { awayIn, countdownTicks, sideOf, walled } from '@/state/pvp';
import type { ShownStatus } from '@/state/statuses';
import type { Target } from '@/state/target';
import type { Destination } from '@/state/teleport';
import { OWN_LOOK } from '@/state/wardrobe';

import { beatsOf } from '../core/beats';
import type { Beats } from '../core/beats';
import { groundUnder } from '../core/ground';
import { loadArt } from '../effects/fx';
import type { Fx } from '../effects/fx';
import type { Body } from '../effects/types';
import { warnOnce } from '../effects/warn';
import type { GameHost } from '../host';
import { mapGround } from '../map-image';
import { ActionClock, attackIn, attackTiming, skillTiming } from '../systems/actions';
import type { ActionTiming } from '../systems/actions';
import { aimYaw } from '../systems/aim';
import type { Mark } from '../systems/aim';
import { Arrival } from '../systems/arrival';
import type { Held, Spot } from '../systems/arrival';
import { ChainMemory, liveSkill } from '../systems/chains';
import type { ChainNow } from '../systems/chains';
import { InvulnFlash, parseRef } from '../systems/combat-view';
import type { Ref } from '../systems/combat-view';
import { FeedWatch } from '../systems/feed-watch';
import { InputSender } from '../systems/input-sender';
import { RemotePlayers, RenderClock } from '../systems/interpolation';
import type { RemoteLook } from '../systems/interpolation';
import { Lock } from '../systems/lock';
import { initialTransition, transition } from '../systems/map-transition';
import type { TransitionAction, TransitionMsg, TransitionState } from '../systems/map-transition';
import type { Point } from '../systems/mob-attacks';
import { MobTracker } from '../systems/mobs';
import { PotionKeys } from '../systems/potion-keys';
import { Predictor, movementParams, wireState } from '../systems/prediction';
import type { Mark as MoveMark, OwnServerState, Pace } from '../systems/prediction';
import { healReach, SkillKeys } from '../systems/skill-keys';
import { moveStart, wayFor } from '../systems/skill-way';
import { relationOf } from '../systems/teams';
import type { GameControls } from '../view';

import { Actors } from './actors';
import type { ActorKind } from './actors';
import { Bars } from './bars';
import type { BattleMarks } from './battle-marks';
import type { Figure, Gait, Lighting, Pose } from './body';
import { STILL } from './body';
import type { ChunkSource } from './chunk-build';
import { Combat, playerBody } from './combat';
import { cutMobs } from './cut-mobs';
import { Drawn, gaitAt } from './drawn';
import type { Figures } from './figures';
import type { FishSchools } from './fish-schools';
import type { Flames } from './flames';
import { CHEST_M, cameraAt, clearShare, easeShare, heldView, pulledShare, yawOf } from './follow';
import { Labels } from './labels';
import type { LockRing } from './lock-ring';
import { drawnAs, mobLook, npcLook, playerLook } from './looks';
import type { ModelLook } from './looks';
import { loadMap, standsIn } from './map';
import type { WorldMap } from './map';
import { MapSession } from './map-session';
import type { ActionPose } from './model-looks';
import type { Models, ModelSource } from './models';
import { Named } from './named';
import { NumberLayer } from './numbers';
import type { Outline } from './outline';
import { Overlay } from './overlay';
import { Pacing } from './pacing';
import { fade, fogFor } from './place';
import type { Place } from './place';
import { PlungePress, struckFromDive, withPoses } from './poses';
import type { PouchMarks } from './pouch';
import type { PrepWall } from './prep-wall';
import type { RegionArea } from './region-bake';
import type { RoundShadows } from './round-shadows';
import type { SeaBubbles } from './sea-bubbles';
import type { SeaRays } from './sea-rays';
import type { ShieldBubbles } from './shield-bubbles';
import { teleportGlow } from './teleport-glow';

/** Who enters the world. */
export interface Player {
  readonly characterId: string;
  readonly cls: string;
  readonly name: string;
}

export interface WorldDeps {
  readonly engine: AbstractEngine;
  readonly socket: GameSocket;
  /** The page element the canvas fills, which labels and the fade lie over. */
  readonly parent: HTMLElement;
  readonly player: Player;
  readonly models: ModelSource;
  /** Builds a region's chunks off the page's thread; the world closes it as it leaves each map. */
  readonly chunks: ChunkSource;
  /** The page's clock in ms, which the keys, actions and frames share. */
  readonly now: () => number;
  /** What the world reads of the app's state and tells it. */
  readonly host: GameHost;
  /** Reloads the page, for a world that can't go on: a region whose chunk won't come. */
  readonly reload: () => void;
}

type Wire = Data<'snapshot'>['players'][number];
type MobWire = Data<'snapshot'>['mobs'][number];
/** A living mob's mark, rewritten in place each frame. */
type LiveMark = { -readonly [K in keyof Mark]: Mark[K] };

const FADE_MS = 250;
const RETRY = { baseMs: 500, capMs: 10_000, jitter: 'equal' } as const; // a map that didn't load tries again after a backoff
const RELOAD_MS = 3000; // a broken region's notice shows this long before the page reloads
/** The farthest one input can carry the player before the hold sees them: the longest move a skill makes, past their body's radius (large-regions.md section 10). Out of a match only a mob's 0.5 m knockback pushes a player. */
/** The ground the reveal reads round the player: its flood and the rock touching it, a cell more than 16 m out each way. */
const EXPLORE_GROUND_M = 22;
const CARRY_M =
  Math.max(
    ...skills
      .flatMap((s) => [...s.stages, ...s.traits.flatMap((t) => t.stage ?? [])])
      .map((st) => st.move?.distance ?? 0),
  ) + movement.radius;
const BANNER_MS = 1800;
const STALL_MS = 2000; // 40 ticks without a frame: the world has stalled, though the socket is open

const MAX_FRAME_MS = 100; // a frame after a stall moves no further than this
const GLOW_SLACK_MS = 500; // the channel's glow lasts this past its length, for the MapChange to come
const MARKS_MS = 100; // how often the map views' marks move
const EDGE_FADE_M = 8; // a body fades over this much before the side edge of what every frame brings
const LOCK_INSET = 0.08; // the share of the canvas's width and height in from each edge a mob must be for the lock to pick it
const CORRECTION_MS = 100; // a reset's jump is drawn as a shove over this
const DYING_MS = 1000; // a killed mob lies this long before it goes
const NAME_LIFT_M = 0.35; // a name over its head
const MARKER_LIFT_PX = 18; // a marker over its name
const PORTAL_LABEL_M = 2.2;
const PROMPT_LIFT_PX = 42; // the talk prompt over an NPC's name and marker
const POUCH_PROMPT_M = 0.9; // the loot prompt over a pouch, above a box's lid
const ZOOM_STEP = 0.125; // a zoom key's press, or a wheel's notch, of the way from close to far
const WHEEL_PX = 800; // a wheel's pixels from close to far, so a notch of 100 px is a step
const NAMED = 40; // other players named over their heads, the nearest the camera's target, besides the party and the lock (large-regions.md section 10)
const HURT_BAR_MS = 5000; // a mob's HP bar shows this long after it last lost HP, and while it's locked

/** The clip a skill plays: a block's guard, else the class's skill. */
const actionOf = (skill: Skill): ActionPose => (skill.effect === 'block' ? 'block' : 'skill');

/** The note under a player's name: BOT for a bot, Reconnecting for a fighter whose place is held through a drop (pvp.md section 13), none otherwise. */
function nameNote(bot: boolean, reconnecting: boolean): string {
  if (bot) {
    return 'BOT';
  }
  return reconnecting ? 'Reconnecting' : '';
}

/** How far to each side every frame brings bodies on a map sizeX by sizeZ: the block's side columns, from anywhere in the player's cell; null on a map one block holds from every cell, which the server sends whole (large-regions.md section 5). */
function sideEdge(sizeX: number, sizeZ: number): number | null {
  const nx = Math.max(1, Math.ceil(sizeX / interest.cell));
  const nz = Math.max(1, Math.ceil(sizeZ / interest.cell));
  const whole = nx - 1 <= interest.side && nz - 1 <= Math.min(interest.behind, interest.ahead);
  return whole ? null : interest.side * interest.cell;
}

/** A mob's pose on the wire as a body takes it. */
function poseOf(p: MobPose): Pose {
  switch (p) {
    case MobPose.FLINCH:
      return 'flinch';
    case MobPose.DOWN:
      return 'down';
    case MobPose.RISING:
      return 'rising';
    default:
      return 'up';
  }
}

export class World {
  private get host(): GameHost {
    return this.deps.host;
  }
  private session: MapSession | null = null; // what the map's scene is made of, built or not yet
  private get scene(): Scene | null {
    return this.session?.scene ?? null;
  }
  private get camera(): TargetCamera | null {
    return this.session?.camera ?? null;
  }
  private get figures(): Figures | null {
    return this.session?.figures ?? null;
  }
  private get models(): Models | null {
    return this.session?.models ?? null;
  }
  private get lighting(): Lighting | null {
    return this.session?.lighting ?? null;
  }
  private get roundShadows(): RoundShadows | null {
    return this.session?.roundShadows ?? null;
  }
  private get flames(): Flames | null {
    return this.session?.flames ?? null;
  }
  private get rays(): SeaRays | null {
    return this.session?.rays ?? null;
  }
  private get seaBubbles(): SeaBubbles | null {
    return this.session?.seaBubbles ?? null;
  }
  private get fish(): FishSchools | null {
    return this.session?.fish ?? null;
  }
  private get pouchMarks(): PouchMarks | null {
    return this.session?.pouchMarks ?? null;
  }
  private get place(): Place | null {
    return this.session?.place ?? null;
  }
  private get map(): WorldMap | null {
    return this.session?.map ?? null;
  }
  private get outline(): Outline | null {
    return this.session?.outline ?? null;
  }
  private get ring(): LockRing | null {
    return this.session?.ring ?? null;
  }
  private get bubbles(): ShieldBubbles | null {
    return this.session?.bubbles ?? null;
  }
  private get prepWall(): PrepWall | null {
    return this.session?.prepWall ?? null;
  }
  private get battleMarks(): BattleMarks | null {
    return this.session?.battleMarks ?? null;
  }
  private breathAt = 0; // the frame's moment, for the bubbles' walk over the bodies
  private combat: Combat | null = null;
  private attacksFailed = false; // the mobs' attacks threw while drawing, which is logged once
  private walledUp = false; // a match's prep wall stands, and attacks and skills wait for the round
  private keptSide = 0; // in a battle past its prep, the player's side, whose geometry has the other side's base standing; 0 elsewhere
  private remoteLooks: ReadonlyMap<string, RemoteLook> = new Map(); // as drawn this frame
  private lockedAt: MapSpot | null = null; // the lock as drawn, for the map views
  private lockedId: string | null = null; // and its ref, which the place opens round
  private readonly statusTimes = new Map<string, ShownStatus & { ends: number }>(); // by unit ref and status, as the HUD times them
  private marksDue = 0;
  private sideM: number | null = null; // how far to each side every frame brings bodies, on a map cut by cells; null on one sent whole
  private readonly edgeHidden = new Set<string>(); // the refs of bodies past it this frame, drawn nowhere
  private readonly leftSight = new Map<string, { at: MapSpot; spots: PartyState['spots'] }>(); // each party member who stopped being drawn: where, and the spots the server had told then
  private readonly markedUnits = new Map<string, readonly StatusOn[]>(); // showStatuses', less those past the side edge
  private readonly overlay: Overlay;
  private readonly labels: Labels;
  private readonly bars: Bars;
  private readonly numbers: NumberLayer;
  private readonly veil: HTMLDivElement;
  private visit = 0; // each build and teardown starts the next; a build that finishes for an old one is thrown away
  private resets0 = 0; // the resets of the maps before this one
  private arriving: Arrival | null = null;
  private fading: ReturnType<typeof setTimeout> | null = null;
  private retrying: ReturnType<typeof setTimeout> | null = null;
  private bannerEl: { readonly el: HTMLElement; timer: ReturnType<typeof setTimeout> } | null =
    null;
  private areaId = ''; // the region's area the server last said the player stands in; '' off a region
  private offs: (() => void)[] = [];
  private glow: (() => void) | null = null; // the teleport channel's
  private channel = 0; // the region's channel the latest Snapshot named; 0 off regions
  private readonly named = new Named(NAMED);
  private wheelOff: (() => void) | null = null;

  private mapId = '';
  private tickRateHz = 20;
  private timing: TickTiming = tickTiming(20, movement.dt);
  private clock = new FixedStep(this.timing);
  private renderClock = new RenderClock(this.timing.tickMs);
  private lastTick = 0;
  private feed = new FeedWatch(STALL_MS);
  private stalled = false;
  private placed = false; // set by the first frame that names the local player
  private groundHeld = false; // the region's ground round the player is still coming: their keys wait
  private heldSince = 0;
  private veiled = false; // the veil waits for what the arrival sees to be drawn
  private reloading = false;
  private latestOwn: OwnServerState | undefined; // the state only its reconcile reads, from the frame of latestMe
  private latestMe: Wire | null = null; // the newest frame of the local player, which places them after a respawn here
  private myTeam = 0; // the player's side in a match as their last frame gave it, kept while they're down
  private transitionState: TransitionState = initialTransition;

  private predictor: Predictor | null = null;
  private before: State | null = null; // the step before the predictor's last, the player drawn between them
  private correction: {
    readonly x: number;
    readonly y: number;
    readonly z: number;
    readonly from: number;
  } | null = null; // from the player as drawn to where a reset put them, eased away
  private readonly sender: InputSender; // the page's keys, so one held through a map change keeps walking
  private actions: ActionClock | null = null;
  private readonly plunge = new PlungePress(); // the press that starts a dive, sent once
  private attackHeld = false; // as the keys are: held through a map change
  private readonly flash = new InvulnFlash();
  private myDodge: { readonly from: number; readonly until: number } | null = null; // the own skill's dodge, from its start as predicted
  private myAim: { readonly yaw: number; readonly until: number; readonly target: string } | null =
    null; // the yaw the player's action turns them to, till its strike ends, and the lock's ref as it began
  private myWay: Way | null = null; // the way the player's moving skill goes, as its begin worked it out for its use to send
  private heldNow: Input | null = null; // the keys of the tick under way, which a skill's way along the keys reads
  private readonly remoteAims = new Map<string, { readonly yaw: number; readonly until: number }>();
  private readonly marks: LiveMark[] = []; // the mobs and, in a match, the enemies drawn this frame, which the lock holds, kept from frame to frame
  private readonly lock = new Lock();
  private readonly chainMemory = new ChainMemory(); // the player's latest hits and dodge on this map, as the world keeps them for chains
  private ackSeq = 0; // the input the newest frame acked
  private potionKeys: PotionKeys | null = null;
  private skillKeys: SkillKeys | null = null;

  private readonly actors = new Actors<Drawn>();
  private meCls = '';
  private readonly follow = new Vector3();
  private readonly pacing = new Pacing();
  private zoom = 0; // the zoom drawn, easing toward the setting
  private readonly lookAt = new Vector3();
  private reach = 1; // the share of its line from its target the camera sits at: 1 unless the ground would swallow it
  private readonly head = new Vector3();
  private remotes: RemotePlayers | null = null;
  private readonly deadRemotes = new Set<string>();
  private bossSent: MobWire | null = null; // the field boss as the frames last sent it for its bar, wherever it stands; never drawn from
  private mobs = new MobTracker(this.timing.tickMs);
  /** The map's frames' steps as whole views. */
  private view = new ViewExpander('');

  private constructor(private readonly deps: WorldDeps) {
    this.zoom = deps.host.settings.zoom();
    this.sender = new InputSender({
      send: (input, tick, view) => deps.socket.sendInput(input, tick, view),
      walk: () => this.host.settings.walk(),
    });
    this.overlay = new Overlay(deps.parent);
    this.labels = new Labels(this.overlay);
    this.bars = new Bars(this.overlay);
    this.numbers = new NumberLayer(this.overlay);
    this.veil = document.createElement('div');
    this.veil.style.cssText = `position:absolute;inset:0;background:#0a0c16;opacity:1;pointer-events:none;transition:opacity ${FADE_MS}ms`;
    deps.parent.appendChild(this.veil);
  }

  /** Enters the world on the map arriving holds, built under the veil once its map and models are in. */
  static open(deps: WorldDeps, arriving: Arrival): World {
    const w = new World(deps);
    w.bindWheel();
    w.load(arriving);
    return w;
  }

  /** How often the world was found elsewhere than the player was predicted, outside a new map or a rejoin. */
  get resets(): number {
    return this.resets0 + (this.predictor?.resets ?? 0);
  }

  /** What the player walks, as the world has them walk it and as the match's state says, from the next step: a match's prep wall, drawn, through prep and the count into a round (pvp.md section 3); in a battle after, their side's geometry, the other side's base standing (section 7); else the map's. */
  private setGround(predictor: Predictor): void {
    const map = this.map;
    if (!map) {
      return;
    }
    const match = this.host.match();
    const up = !!map.prepWall && walled(match?.phase);
    const side = !up && map.battle ? sideOf(match, this.deps.player.characterId) : 0;
    if (up === this.walledUp && side === this.keptSide) {
      return;
    }
    if (up !== this.walledUp) {
      this.prepWall?.show(up);
    }
    this.walledUp = up;
    this.keptSide = side;
    if (up) {
      predictor.setGeometry(map.prepWall.walled);
    } else {
      predictor.setGeometry(
        map.battle && side ? map.battle.kept[side === 1 ? 0 : 1] : map.geometry,
      );
    }
  }

  /** One frame of dtMs: the player stepped and sent at the world's tick, every body drawn, the camera eased after the player, then rendered. */
  frame(dtMs: number): void {
    const scene = this.scene;
    const predictor = this.predictor;
    const sender = this.sender;
    if (!scene || !predictor) {
      return;
    }
    const dt = Math.min(dtMs, MAX_FRAME_MS);
    const now = this.deps.now();
    this.setStalled(this.feed.stalled(now));
    this.setGround(predictor);
    const match = this.host.match();
    this.battleMarks?.show(
      match?.points ?? [],
      sideOf(match, this.deps.player.characterId),
      this.keptSide,
      now,
    );
    predictor.holdFor(countdownTicks(this.host.match(), this.timing.tickMs)); // known from prep's or the gap's end, before the count's first Delta
    if (this.placed) {
      const held = this.holdForGround(predictor.state, now);
      if (this.attackHeld) {
        this.attack(false);
      }
      for (const step of this.clock.advance(dt)) {
        if (this.transitionState.dead || this.stalled) {
          continue; // the server holds a dead player; a stalled world would take no input, so none is predicted
        }
        if (step.tickStart) {
          const view = this.renderClock.viewAt(now);
          const input = sender.tickStart(view, held); // sends it, so the socket's sequence is its own
          if (input === null) {
            continue; // not sent, as while the connection is down: no tick is predicted on a frozen sequence
          }
          this.heldNow = input;
          predictor.beginTick(this.deps.socket.sequence, input, view);
        }
        this.before = predictor.state;
        predictor.subStep();
      }
      this.explore(predictor.state);
    }
    this.pacing.next(
      this.follow.x,
      this.follow.z,
      scene.getRenderId() > 0 ? scene.getTransformMatrix() : null,
    );
    this.drawMe(now, dt);
    this.drawRemotes(now, dt);
    this.showShields(now);
    this.drawMobs(now, dt);
    this.showLock(now);
    this.outline?.ready();
    this.showStatuses(now);
    this.showChains();
    this.publishMarks(now);
    this.drawNpcs(now, dt);
    this.shadeBodies();
    this.moveCamera(dt);
    const seconds = (PrecisionDate.Now - this.deps.engine.startTime) / 1000; // the toon materials' clock for their light's flicker and the caustics
    this.flames?.frame(
      seconds,
      this.camera?.position.x ?? this.follow.x,
      this.camera?.position.z ?? this.follow.z,
    ); // its cards turned to the camera where this frame draws from
    if (this.camera) {
      this.rays?.frame(seconds, this.camera.position, this.follow);
      this.fish?.frame(seconds, this.camera.position, this.follow, this.floorAt);
    }
    this.breatheBodies(now);
    this.unveil();
    this.combat?.frame(now);
    this.closeDialogOutOfReach();
    this.closeShopOutOfReach();
    this.reachPouches();
    this.showPrompt();
    this.host.skillBar.endBuffs(now);
    if (this.camera) {
      this.overlay.frame(scene, this.camera);
      this.bars.place();
      this.labels.place();
      this.numbers.place(now);
      this.outline?.cull(this.camera);
    }
    scene.render();
  }

  dispose(): void {
    this.teardown();
    this.wheelOff?.();
    this.wheelOff = null;
    this.labels.dispose();
    this.bars.dispose();
    this.overlay.dispose();
    this.veil.remove();
  }

  /** Builds the map arriving names under the veil, again after a backoff each time it fails, until it stands or a teardown moves on. */
  private load(arriving: Arrival): void {
    const visit = ++this.visit;
    this.arriving = arriving;
    let attempt = 0;
    const tryBuild = () => {
      this.retrying = null;
      this.build(arriving, visit).catch((err: unknown) => {
        if (visit !== this.visit) {
          return;
        }
        console.info(
          `finga: map ${arriving.mapId} didn't load: ${err instanceof Error ? err.message : String(err)}`,
        );
        if (attempt === 0) {
          this.host.toast('The map didn’t load. Trying again…');
        }
        this.retrying = setTimeout(tryBuild, backoff(attempt++, RETRY));
      });
    };
    tryBuild();
  }

  /** Builds the map arriving names, then applies what it held; a map named meanwhile builds instead, and a teardown throws it away. */
  private async build(arriving: Arrival, visit: number): Promise<void> {
    const id = arriving.mapId;
    const [map, art] = await Promise.all([loadMap(id), loadArt()]);
    if (visit !== this.visit) {
      return;
    }
    if (arriving.mapId !== id) {
      return this.build(arriving, visit); // a MapChange or Welcome named another while it loaded
    }
    const session = await MapSession.build(
      {
        engine: this.deps.engine,
        models: this.deps.models,
        chunks: this.deps.chunks,
        now: this.deps.now,
        zoom: this.zoom,
        landed: () => this.landed(),
        broke: (k) => this.broke(map.id, k),
      },
      map,
      art,
    );
    if (visit !== this.visit) {
      session.dispose();
      return;
    }
    if (arriving.mapId !== id) {
      session.dispose();
      return this.build(arriving, visit);
    }
    this.session = session;
    const { fx } = session;
    fx.warm(); // every look's shaders built before a fight needs them
    this.host.map.showMap(
      map.id,
      [map.geometry.size_x, map.geometry.size_z],
      mapGround(map),
      map.waypoints,
    );
    this.host.map.settle(map.id, [map.geometry.size_x, map.geometry.size_z]); // the server's map of a place below, if it came first
    this.start(arriving, fx);
  }

  /** Starts the built map: its clocks and trackers, the player hidden until their frame, the NPCs and portal labels, and the socket's frames. */
  private start(arriving: Arrival, fx: Fx): void {
    const map = this.map!;
    const { socket, host } = this.deps;
    const { characterId } = this.deps.player;
    this.mapId = map.id;
    this.sideM = sideEdge(map.geometry.size_x, map.geometry.size_z);
    this.tickRateHz = arriving.tickRateHz;
    this.timing = tickTiming(this.tickRateHz, movement.dt);
    const combat = this.newCombat(fx);
    this.combat = combat;
    this.session?.own(combat, (c) => {
      c.dispose();
    });
    this.clock = new FixedStep(this.timing);
    this.renderClock = new RenderClock(this.timing.tickMs);
    this.mobs = new MobTracker(this.timing.tickMs);
    this.view = new ViewExpander(characterId);
    this.feed = new FeedWatch(STALL_MS);
    this.remotes = new RemotePlayers(characterId, this.timing.tickMs);
    this.actions = new ActionClock(this.timing.tickMs, this.deps.now, () => this.afterimage());
    this.predictor = new Predictor(
      map.geometry,
      this.timing,
      this.moves(this.moveSpeed()),
      (view) => [
        ...this.mobs.blockersAt(view),
        ...(this.remotes?.foesAt(view, this.myTeam, movement.radius, movement.enemy_height) ?? []),
      ],
    );
    const at = arriving.at;
    this.meCls = this.cls;
    this.actors.me = this.drawn(playerLook(this.meCls, undefined), at?.yaw ?? 0, this.meCls); // dressed by its first frame
    this.actors.me.pinned = true;
    if (at) {
      this.follow.set(at.x, at.y + CHEST_M, at.z);
      this.reach = 1;
    }
    this.potionKeys = this.newPotionKeys();
    this.skillKeys = this.newSkillKeys();
    for (const npc of npcsOn(map.id)) {
      const y = groundUnder(map, npc.x, npc.z);
      this.actors.npcs.set(npc.id, { view: this.drawn(npcLook(npc.look), npc.yaw), npc, y });
    }
    this.showMarkers();
    this.showPortalLabels();
    const m = maps.find((x) => x.id === map.id);
    if (m) {
      this.banner(m.name); // a region's area's follows with its Snapshot
    }
    this.pouchMarks?.show(this.host.pouches.state().pouches);
    this.offs.push(
      host.pouches.onPouches((pouches) => {
        this.pouchMarks?.show(pouches);
      }),
      host.onQuests(() => {
        this.showMarkers();
      }),
      host.character.onChange((now, before) => {
        if (now?.level !== before?.level) {
          this.showMarkers();
        }
        if (now && now.class !== this.meCls) {
          this.meCls = now.class;
          this.dressMe();
        }
        if (now?.sheet !== before?.sheet) {
          this.predictor?.setParams(this.moves(this.moveSpeed()));
        }
      }),
      host.onInventory(() => {
        this.showMarkers();
      }),
      host.onChannel((to) => {
        this.channelGlow(fx, to);
      }),
      // A potion drunk from a key or the inventory shows what it restored over the drinker only.
      host.onDrank((hp) => {
        this.combat?.restored(hp);
      }),
      socket.on('snapshot', (m) => this.onWorld(m), 'scene'),
      socket.on('delta', (m) => this.onWorld(m), 'scene'),
      socket.on('died', (m) => this.onWorld(m), 'scene'),
      socket.on('respawned', (m) => this.onWorld(m), 'scene'),
      socket.on('welcome', (m) => this.onWelcome(m.d.mapId, m.d.tickRateHz), 'scene'),
      socket.on('mapChange', (m) => this.onTransition(m), 'scene'),
      socket.on('areaEntered', (m) => this.onWorld(m), 'scene'),
      socket.on(
        'damage',
        (m) => {
          this.combat?.damage(m.d, m.tick);
          this.guardedBy(m.d);
          const me = `p:${this.deps.player.characterId}`;
          if (m.d.source === me || m.d.target === me) {
            this.predictor?.fought(m.tick, ticksIn(actionData.combat_ms, this.timing.tickMs));
          }
        },
        'scene',
      ),
      socket.on('levelUp', () => this.combat?.levelUp(), 'scene'),
      socket.on('walletChanged', (m) => this.combat?.gold(m.d, m.tick), 'scene'),
      socket.on('attackUsed', (m) => this.onAttackUsed(m.d), 'scene'),
      socket.on('skillUsed', (m) => this.onSkillUsed(m.d), 'scene'),
      socket.on('mobAttacked', (m) => this.combat?.mobAttacked(m.d, m.tick), 'scene'),
    );
    for (const m of arriving.take()) {
      this.onWorld(m);
    }
    this.arriving = null;
    this.veiled = true;
    this.unveil();
  }

  /** Lifts the veil once what the camera's target sees is drawn: at once on a map, a region's chunks round it first. */
  private unveil(): void {
    if (this.veiled && this.place?.ready(this.follow.x, this.follow.z)) {
      this.veiled = false;
      this.veil.style.opacity = '0';
    }
  }

  /** Runs the reveal on the player's own predicted position, in a place below, once the ground round them is in. */
  private explore(s: State): void {
    const region = this.map?.region;
    const id = this.map?.id;
    if (
      !region ||
      !id ||
      this.host.map.exploredPlace() !== id ||
      !region.ground.covers(s.x, s.z, EXPLORE_GROUND_M)
    ) {
      return; // only a place below the server sent a map of, with the ground its reveal reads in
    }
    this.host.map.explore(id, s.x, s.z, region.ground.geometry.terrain);
  }

  /** Whether the player's keys wait for the region's ground: while a chunk is missing within the farthest one input could carry them, a move under way included, and its solids' reach past that, as they travel with their centre's chunk (large-regions.md section 10). Every arrival meets it, a walk to the ground's edge too. */
  private holdForGround(s: State, now: number): boolean {
    const region = this.map?.region;
    const held = !!region && !region.ground.covers(s.x, s.z, CARRY_M + region.region.solids.reach);
    if (held !== this.groundHeld) {
      this.groundHeld = held;
      this.host.setGroundLoading(held);
      if (held) {
        this.heldSince = now;
        console.info(
          `finga: the keys wait for the ground round (${s.x.toFixed(1)}, ${s.z.toFixed(1)})`,
        );
      } else {
        console.info(`finga: the ground came after ${Math.round(now - this.heldSince)} ms`);
      }
    }
    return held;
  }

  /** A region's chunk failed every try: says so, and reloads the page, which fetches the bake afresh. */
  private broke(mapId: string, chunk: string): void {
    if (this.reloading) {
      return;
    }
    this.reloading = true;
    console.info(`finga: chunk ${chunk} of ${mapId} won't load; reloading`);
    this.host.toast('The map’s ground didn’t load. Reloading…');
    setTimeout(() => this.deps.reload(), RELOAD_MS);
  }

  /** The keys the app binds, as the world takes them: held ones and the actions only a world answers. */
  readonly controls: GameControls = {
    press: (a, again) => {
      if (a === 'attack') {
        this.attackHeld = true;
        if (!again) {
          this.attack(true); // a key held again after a release-all repeats as a held key does
        }
        return;
      }
      this.sender.press(a);
    },
    release: (a) => {
      if (a === 'attack') {
        this.attackHeld = false;
        return;
      }
      this.sender.release(a);
    },
    releaseAll: () => {
      this.attackHeld = false;
      this.sender.releaseAll();
    },
    act: (action) => {
      this.keyAction(action);
    },
  };

  /** The wheel over the world zooms the camera, in place of scrolling the page: by its pixels, or a step a notch where it counts lines or pages. */
  private bindWheel(): void {
    const parent = this.deps.parent;
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      this.zoomBy(
        e.deltaMode === WheelEvent.DOM_DELTA_PIXEL
          ? e.deltaY / WHEEL_PX
          : Math.sign(e.deltaY) * ZOOM_STEP,
      );
    };
    parent.addEventListener('wheel', wheel, { passive: false });
    this.wheelOff = () => parent.removeEventListener('wheel', wheel);
  }

  /** Moves the zoom setting by d, held between close and far. */
  private zoomBy(d: number): void {
    const { settings } = this.host;
    settings.setZoom(Math.min(1, Math.max(0, settings.zoom() + d)));
  }

  private keyAction(action: Action): void {
    const key = (skillKeys as readonly Action[]).indexOf(action);
    if (key >= 0) {
      if (this.free()) {
        this.skillKeys?.press(key);
      }
      return;
    }
    switch (action) {
      case 'zoomIn':
        this.zoomBy(-ZOOM_STEP);
        return;
      case 'zoomOut':
        this.zoomBy(ZOOM_STEP);
        return;
      case 'talk':
        this.talk();
        return;
      case 'loot':
        this.loot();
        return;
      case 'nextTarget':
        this.nextTarget();
        return;
      case 'hpPotion':
        if (this.free()) {
          this.potionKeys?.press();
        }
        return;
      default:
        return;
    }
  }

  /** Whether the player may act: placed, the world not stalled, alive. */
  private free(): boolean {
    return this.placed && !this.stalled && !this.groundHeld && !this.transitionState.dead;
  }

  private onWorld(m: Held): void {
    this.feed.heard();
    switch (m.t) {
      case 'snapshot':
        this.channel = m.d.channel;
        this.host.map.inChannel(m.d.channel); // with the map it's of, which a teardown cleared
        this.enteredArea(m.d.area);
        this.view.snapshot(m.d.players, m.d.mobs);
        this.onSnapshot(m.d.players, m.d.mobs, m.d.boss, m.d.ownState, this.tickOf(m.tick));
        return;
      case 'delta':
        this.onDelta(m.d, this.view.delta(m.d), this.tickOf(m.tick));
        return;
      case 'died':
        this.onTransition({ t: 'died', d: m.d });
        return;
      case 'respawned':
        this.onTransition({ t: 'respawned', d: m.d });
        return;
      case 'areaEntered':
        this.enteredArea(m.d.area);
        return;
    }
  }

  /** proto3 sends no tick as 0. */
  private tickOf(tick: number): number {
    this.lastTick = tick === 0 ? this.lastTick + 1 : tick;
    return this.lastTick;
  }

  private onSnapshot(
    players: readonly Wire[],
    mobs: readonly MobWire[],
    boss: MobWire | undefined,
    own: OwnServerState | undefined,
    tick: number,
  ): void {
    const now = this.deps.now();
    const t = tick * this.timing.tickMs;
    this.renderClock.update(tick, now);
    this.bossSent = boss ?? null;
    this.remotes?.applySnapshot(t, players);
    this.mobs.applySnapshot(t, mobs);
    this.deadRemotes.clear();
    for (const p of players) {
      if (p.dead && p.id !== this.deps.player.characterId) {
        this.deadRemotes.add(p.id);
      }
    }
    const me = players.find((p) => p.id === this.deps.player.characterId);
    if (me) {
      this.latestMe = me;
      this.latestOwn = own;
      this.dressMe();
      this.myTeam = me.team;
      this.placeAt(me);
      this.flash.set(me.invulnerable, now);
    }
  }

  private onDelta(
    d: Data<'delta'>,
    seen: { players: readonly Wire[]; mobs: readonly MobWire[] },
    tick: number,
  ): void {
    const now = this.deps.now();
    this.ackSeq = d.ackSeq;
    const t = tick * this.timing.tickMs;
    this.renderClock.update(tick, now);
    const unseen = d.unseen;
    const removedPlayers = unseen ? [...d.removedPlayers, ...unseen.players] : d.removedPlayers; // out of sight, a player goes as one who left
    this.remotes?.applyDelta(t, seen.players, removedPlayers);
    this.mobs.applyDelta(t, seen.mobs, d.removedMobs, unseen?.mobs ?? []);
    if (d.boss) {
      this.bossSent = d.boss;
    }
    const leaving = new Set(removedPlayers);
    for (const p of seen.players) {
      if (p.id === this.deps.player.characterId) {
        continue;
      }
      if (p.dead) {
        this.deadRemotes.add(p.id);
      } else if (!leaving.has(p.id)) {
        this.deadRemotes.delete(p.id); // one leaving keeps its last pose till its figure goes, drawn behind the frame
      }
    }
    const me = seen.players.find((p) => p.id === this.deps.player.characterId);
    if (!me || !this.predictor) {
      return;
    }
    const acting = !this.restrained().act;
    this.latestMe = me;
    this.latestOwn = d.ownState;
    this.dressMe();
    this.myTeam = me.team;
    if (acting && this.restrained().act) {
      this.stopAction(now);
    }
    this.flash.set(me.invulnerable, now);
    if (!this.placed) {
      this.placeAt(me); // after a respawn here whose frame hadn't come
      return;
    }
    if (!this.transitionState.dead) {
      const resets = this.predictor.resets;
      this.predictor.reconcile(wireState(me, d.ownState), d.ackSeq, tick);
      if (this.predictor.resets !== resets) {
        this.corrected(now);
      }
    }
    this.host.character.setHp(me.hp);
    this.host.character.setShield(me.shield);
  }

  /** The world put the player elsewhere than predicted, as a knockback does: the sim takes it at once, and the drawn player eases there from where they were drawn. */
  private corrected(now: number): void {
    const p = this.predictor;
    const at = this.actors.me?.at;
    if (!p || !at) {
      return;
    }
    const s = p.state;
    this.correction = { x: at.x - s.x, y: at.y - s.y, z: at.z - s.z, from: now }; // from where it's drawn, a correction still easing too
    this.before = s; // drawn from the new state on, not blended across the jump
  }

  /** How much of a correction is still drawn at now: all of it as it starts, easing out to none by CORRECTION_MS. */
  private easing(c: { readonly from: number }, now: number): number {
    const k = Math.min(1, Math.max(0, (now - c.from) / CORRECTION_MS));
    return (1 - k) * (1 - k);
  }

  /** Sets the prediction on the server's state of the player, and shows them. */
  private placeAt(me: Wire): void {
    if (!this.predictor) {
      return;
    }
    this.predictor.reset(wireState(me, this.latestOwn));
    this.before = this.predictor.state;
    this.correction = null; // a placement jumps
    if (!this.placed) {
      this.follow.set(me.x, me.y + CHEST_M, me.z);
      this.reach = 1;
      if (this.actors.me) {
        this.actors.me.yaw = yawOf(me.hx, me.hz);
      }
    }
    this.placed = true;
    this.host.character.setHp(me.hp);
    this.host.character.setShield(me.shield);
  }

  private drawMe(now: number, dtMs: number): void {
    const me = this.actors.me;
    const p = this.predictor;
    if (!me || !p || !this.placed) {
      return;
    }
    const a = this.before ?? p.state;
    const b = p.state;
    const f = this.clock.fraction;
    const speed = Math.hypot(b.vx, b.vz);
    const c = this.correction;
    const left = c ? this.easing(c, now) : 0;
    if (c && left === 0) {
      this.correction = null;
    }
    const x = a.x + (b.x - a.x) * f + (c?.x ?? 0) * left;
    const y = a.y + (b.y - a.y) * f + (c?.y ?? 0) * left;
    const z = a.z + (b.z - a.z) * f + (c?.z ?? 0) * left;
    const aim = this.myAim && now < this.myAim.until ? this.myAim.yaw : yawOf(b.hx, b.hz);
    me.enhance(this.latestMe?.look?.weaponEnhancement ?? 0);
    const gait = withPoses(gaitAt(speed, b.on_ground, b.sprint), b);
    me.draw(x, y, z, aim, now, dtMs, gait);
    this.dives(this.deps.player.characterId, me, gait, { x, y, z });
    me.pose(this.transitionState.dead ? 'dead' : 'up', now);
    me.show(this.flash.shown(now));
    const dodge = this.myDodge;
    me.fade(dodge !== null && dodge.from <= now && now < dodge.until);
    if (me.figure) {
      this.combat?.ready(me.figure);
    }
    this.labels.set('me', 'self', this.deps.player.name, x, y + movement.height + NAME_LIFT_M, z);
  }

  private drawRemotes(now: number, dtMs: number): void {
    this.edgeHidden.clear(); // drawing the remotes and the mobs fills it again
    const remotes = this.remotes;
    const renderTime = this.renderClock.renderTime(now);
    if (!remotes || renderTime === null) {
      return;
    }
    const { shown, looks, gone } = remotes.render(renderTime);
    this.named.pick(shown, this.follow);
    const members = this.host.party();
    this.remoteLooks = looks;
    let changed = gone.length > 0;
    for (const id of gone) {
      const at = this.actors.players.get(id)?.at;
      if (at && this.sideM !== null && isMember(this.host.party(), id)) {
        this.leftSight.set(id, { at: { x: at.x, z: at.z }, spots: this.host.partySpots() });
      }
      this.actors.players.get(id)?.dispose();
      this.actors.players.delete(id);
      this.deadRemotes.delete(id);
      this.labels.delete(`p:${id}`);
      this.remoteAims.delete(id);
      this.combat?.forget(id);
    }
    const away = awayIn(this.host.match());
    for (const [id, s] of shown) {
      let v = this.actors.players.get(id);
      const cls = remotes.classOf(id);
      const look = remotes.lookOf(id);
      if (!v) {
        v = this.drawn(playerLook(cls, look), yawOf(s.hx, s.hz), drawnAs(cls, look));
        this.actors.players.set(id, v);
        changed = true;
      }
      v.dress(cls, look, this.dressing);
      v.enhance(look?.weaponEnhancement ?? 0);
      v.pinned = this.lockedId === `p:${id}`;
      const aim = this.remoteAims.get(id);
      const gait = withPoses(gaitAt(Math.hypot(s.vx, s.vz), s.on_ground, s.sprint), s);
      v.draw(s.x, s.y, s.z, aim && now < aim.until ? aim.yaw : yawOf(s.hx, s.hz), now, dtMs, gait);
      this.dives(id, v, gait, { x: s.x, y: s.y, z: s.z });
      v.pose(this.deadRemotes.has(id) ? 'dead' : 'up', now);
      const edge = this.edgeOf(`p:${id}`, s.x);
      v.show(edge !== 'hidden');
      v.fade(edge === 'faded' || (looks.get(id)?.dodging ?? false));
      v.castAt(Math.hypot(s.x - this.follow.x, s.z - this.follow.z));
      if (
        edge === 'hidden' ||
        !(this.named.has(id) || isMember(members, id) || this.lockedId === `p:${id}`)
      ) {
        this.labels.delete(`p:${id}`);
        continue;
      }
      const info = remotes.infoOf(id);
      const side = relationOf(this.myTeam, info?.team ?? 0);
      this.labels.set(
        `p:${id}`,
        side === 'none' ? 'player' : side,
        remotes.nameOf(id),
        s.x,
        s.y + movement.height + NAME_LIFT_M,
        s.z,
        0,
        nameNote(info?.bot === true, away.has(id)),
      );
    }
    if (changed) {
      this.host.setNearby(
        [...this.actors.players.keys()].map((id) => ({ id, name: remotes.nameOf(id) })),
      );
    }
  }

  /** How body ref at x is drawn across from the player: whole within the distance every frame brings, faded over its last EDGE_FADE_M, and not at all past it, where it comes and goes with the player's cell (large-regions.md section 5). */
  private edgeOf(ref: string, x: number): 'whole' | 'faded' | 'hidden' {
    const across = Math.abs(x - this.follow.x);
    const edge =
      this.sideM === null || across < this.sideM - EDGE_FADE_M
        ? 'whole'
        : across <= this.sideM
          ? 'faded'
          : 'hidden';
    if (edge === 'hidden') {
      this.edgeHidden.add(ref);
    }
    return edge;
  }

  /** What the mobs' attacks draw this frame; one that throws is logged once and skipped, so the frame still renders. */
  private attacksDrawn(renderTime: number, now: number, shown: Parameters<Combat['mobsDrawn']>[3]) {
    try {
      return this.combat?.mobsDrawn(renderTime, this.playerTime(renderTime), now, shown);
    } catch (err) {
      if (!this.attacksFailed) {
        this.attacksFailed = true;
        console.error('finga: the mobs’ attacks failed to draw', err);
      }
      return undefined;
    }
  }

  /** The server's time the drawn player stands at, which a mob's strike at them is drawn on; the render time before an ack, or once it passes a player held still by death or a stall. */
  private playerTime(renderTime: number): number {
    const tick = this.predictor?.tickAt(this.clock.fraction);
    return Math.max(renderTime, tick == null ? renderTime : tick * this.timing.tickMs);
  }

  private drawMobs(now: number, dtMs: number): void {
    const renderTime = this.renderClock.renderTime(now);
    if (renderTime === null) {
      return;
    }
    const { shown, gone, unseen } = this.mobs.render(renderTime);
    const carried = this.attacksDrawn(renderTime, now, shown);
    for (const id of gone) {
      const type = this.actors.mobTypes.get(id);
      const v = this.forgetMob(id);
      if (v) {
        v.pose('dead', now);
        this.actors.dying.push({ id, type, view: v, until: now + DYING_MS });
      }
    }
    for (const id of unseen) {
      this.forgetMob(id)?.dispose(); // out of sight: it goes as it is
    }
    for (let i = this.actors.dying.length - 1; i >= 0; i--) {
      const d = this.actors.dying[i]!;
      if (now >= d.until) {
        d.view.dispose();
        this.actors.dying.splice(i, 1);
      } else {
        const at = d.view.at;
        if (at) {
          d.view.draw(at.x, at.y, at.z, d.view.yaw, now, dtMs, STILL);
        }
      }
    }
    let marked = 0;
    for (const [id, wire] of shown) {
      const m = mobById(wire.type);
      const c = carried?.get(id);
      const s = c ? { ...wire, ...c } : wire; // drawn, and aimed at, where its hop or charge carries it
      const mark = this.markAt(marked++);
      mark.id = `m:${id}`;
      mark.x = s.x;
      mark.z = s.z;
      mark.radius = m?.radius ?? 0;
      mark.hp = s.hp;
      const middle = s.y + (m?.height ?? 0) / 2; // seen through last frame's camera
      const edge = this.edgeOf(mark.id, s.x);
      mark.inView = edge !== 'hidden' && this.overlay.within(s.x, middle, s.z, LOCK_INSET);
      mark.inFrame = edge !== 'hidden' && this.overlay.within(s.x, middle, s.z, 0);
      const hurt = this.actors.mobHurt.get(id);
      if (!hurt) {
        this.actors.mobHurt.set(id, { hp: s.hp, at: -Infinity });
      } else if (s.hp !== hurt.hp) {
        hurt.at = s.hp < hurt.hp ? now : hurt.at;
        hurt.hp = s.hp;
      }
      const barred = now - (hurt?.at ?? -Infinity) < HURT_BAR_MS || this.lockedId === mark.id;
      if (m && !m.boss && s.hp > 0 && edge !== 'hidden' && barred) {
        this.bars.set(id, s.x, s.y + m.height, s.z, s.hp, s.maxHp, m.elite);
      } else {
        this.bars.delete(id); // a boss's is the bar at the top; a killed one's is gone
      }
      let v = this.actors.mobs.get(id);
      if (!v) {
        v = this.drawn(mobLook(s.type), s.yaw);
        this.actors.mobs.set(id, v);
        this.actors.mobTypes.set(id, s.type);
      }
      v.pinned = this.lockedId === mark.id;
      v.draw(s.x, s.y, s.z, s.yaw, now, dtMs);
      v.pose(poseOf(s.pose), now - s.poseMs);
      v.show(edge !== 'hidden');
      v.fade(edge === 'faded');
    }
    this.marks.length = this.markFoes(marked);
    const boss = this.host.fieldBoss();
    const drawn = boss && shown.get(boss.mobId);
    const sent = boss && this.bossSent?.id === boss.mobId ? this.bossSent : null;
    const hp = drawn ?? sent; // the boss bar shows what is drawn, else the boss as the frames send it from anywhere on the map
    this.host.setFieldBossHp(hp ? { hp: hp.hp, maxHp: hp.maxHp } : null);
  }

  /** Stops drawing mob id: its figure, which it returns, its type and its bar. */
  private forgetMob(id: number): Drawn | undefined {
    const v = this.actors.mobs.get(id);
    this.actors.mobs.delete(id);
    this.actors.mobTypes.delete(id);
    this.bars.delete(id);
    this.actors.mobHurt.delete(id);
    return v;
  }

  /** The mark kept at i, made the first time. */
  private markAt(i: number): LiveMark {
    return (this.marks[i] ??= {
      id: '',
      x: 0,
      z: 0,
      radius: 0,
      hp: 0,
      inView: false,
      inFrame: false,
    });
  }

  /** In a match, the enemies drawn this frame marked after the mobs, from i on, for the lock to hold too: the count of marks after them. */
  private markFoes(i: number): number {
    const remotes = this.remotes;
    const mine = this.myTeam;
    if (!remotes || mine === 0) {
      return i;
    }
    let marked = i;
    for (const [id, v] of this.actors.players) {
      const p = remotes.infoOf(id);
      const at = v.at;
      if (!p || !at || relationOf(mine, p.team) !== 'foe') {
        continue;
      }
      const mark = this.markAt(marked++);
      mark.id = `p:${id}`;
      mark.x = at.x;
      mark.z = at.z;
      mark.radius = movement.radius;
      mark.hp = this.deadRemotes.has(id) ? 0 : p.hp;
      const middle = at.y + movement.height / 2;
      mark.inView = this.overlay.within(at.x, middle, at.z, LOCK_INSET);
      mark.inFrame = this.overlay.within(at.x, middle, at.z, 0);
    }
    return marked;
  }

  private drawNpcs(now: number, dtMs: number): void {
    for (const { view, npc, y } of this.actors.npcs.values()) {
      view.draw(npc.x, y, npc.z, npc.yaw, now, dtMs, STILL);
    }
  }

  /** A cave's round shadows this frame, under each body drawn near the camera's target: the player, the others, the mobs, the dying and the NPCs. */
  private shadeBodies(): void {
    const round = this.roundShadows;
    if (!round) {
      return;
    }
    round.begin(this.follow.x, this.follow.z);
    this.actors.each(this.shade);
    round.end();
  }

  /** A sea's bubbles this frame: its drawn vents near the camera's target stream, and each body drawn near it, the dying aside, breathes out a few now and then. */
  private breatheBodies(now: number): void {
    const bubbles = this.seaBubbles;
    if (!bubbles || !this.place) {
      return;
    }
    bubbles.frame(this.follow.x, this.follow.z, this.place.vents());
    this.breathAt = now;
    this.actors.each(this.breatheBody);
  }

  // made once, so a frame's walk over the bodies makes nothing; a body that is dying breathes none
  private readonly breatheBody = (kind: ActorKind, v: Drawn) => {
    const at = v.at;
    if (kind !== 'dying' && at && v.shown) {
      this.seaBubbles?.breathe(
        v,
        at.x,
        at.y + v.height,
        at.z,
        this.follow.x,
        this.follow.z,
        this.breathAt,
      );
    }
  };
  private readonly floorAt = (x: number, z: number) => groundUnder(this.map!, x, z);

  /** v's round shadow, a body of radius r, if it's drawn: under its feet, on a solid's top it stands on too. */
  private readonly shade = (_kind: ActorKind, v: Drawn, r: number) => {
    const at = v.at;
    if (at && v.shown) {
      this.roundShadows?.add(at.x, at.y, at.z, r);
    }
  };

  /** Eases the camera toward the player's chest by the time passed, held so the map's edge stops it, fades what stands between them, and opens the place round the chest and the mobs fighting them. */
  private moveCamera(dtMs: number): void {
    const camera = this.camera;
    const map = this.map;
    const at = this.actors.me?.at;
    if (!camera || !map || !at || !this.placed) {
      return;
    }
    const share = easeShare(dtMs);
    const zoom = this.host.settings.zoom();
    if (this.zoom !== zoom) {
      this.zoom = Math.abs(zoom - this.zoom) < 1e-3 ? zoom : this.zoom + (zoom - this.zoom) * share;
      fogFor(this.scene!, map.sky, this.zoom);
    }
    this.follow.x += (at.x - this.follow.x) * share;
    this.follow.y += (at.y + CHEST_M - this.follow.y) * share;
    this.follow.z += (at.z - this.follow.z) * share;
    const engine = this.deps.engine;
    const aspect =
      engine.getRenderHeight() > 0 ? engine.getRenderWidth() / engine.getRenderHeight() : 16 / 9;
    const look = heldView(
      this.follow,
      map.geometry.size_x,
      map.geometry.size_z,
      aspect,
      this.zoom,
      this.lookAt,
    );
    cameraAt(look.x, look.y, look.z, this.zoom, camera.position);
    const terrain = map.geometry.terrain;
    this.reach = pulledShare(
      this.reach,
      clearShare(look, camera.position, (x, z) => height(terrain, x, z)),
      share,
    );
    camera.position.x = look.x + (camera.position.x - look.x) * this.reach;
    camera.position.y = look.y + (camera.position.y - look.y) * this.reach;
    camera.position.z = look.z + (camera.position.z - look.z) * this.reach;
    camera.setTarget(look);
    if (this.place) {
      this.place.follow(look.x, look.z);
      const head = this.head.set(at.x, at.y + movement.height, at.z);
      fade(camera.position, head, this.place.looks.around(camera.position, head), dtMs);
    }
    const opened = cutMobs(
      at.x,
      at.z,
      this.lockedId,
      (ref) => {
        const r = parseRef(ref);
        return r?.kind === 'mob' && (this.combat?.attacking(r.id) ?? false);
      },
      this.marks,
    );
    this.lighting?.palette.cutAround(
      at.x,
      at.y + CHEST_M,
      at.z,
      opened.flatMap((m) => {
        const r = parseRef(m.id);
        const body = r && this.bodyOf(r);
        return body ? [body] : [];
      }),
    );
  }

  /** The unit a ref names as drawn: a mob, the player or another player. */
  private drawnOf(r: Ref): Drawn | null | undefined {
    return this.actors.viewOf(r, this.deps.player.characterId);
  }

  /** The fight drawn on this map, reading who's drawn where from the views. */
  private newCombat(fx: Fx): Combat {
    const me = this.deps.player.characterId;
    return new Combat(
      {
        me,
        now: this.deps.now,
        tickMs: this.timing.tickMs,
        body: (r) => this.bodyOf(r),
        meAtTickEnd: () => {
          const p = this.predictor?.tickEnd();
          return this.placed && p ? playerBody(p.x, p.y, p.z) : undefined;
        },
        figure: (r) => this.drawnOf(r)?.figure ?? null,
        mobType: (id) => this.actors.mobTypes.get(id),
        mobAt: (id, tick) => this.mobs.placeAt(id, tick),
        mobPoses: (id) => this.mobs.posesOf(id),
        mobGone: (id) => this.mobs.goneAt(id),
        healedBy: (stage) => this.healedBy(stage),
      },
      fx,
      this.numbers,
    );
  }

  /** Where a player or mob is drawn now: the player as predicted, once placed, and a killed mob as it lies; undefined for one not drawn here. */
  /** A bubble round each player drawn with shield left: the player's own as the newest frame has it, others' as drawn. */
  private showShields(now: number): void {
    const on = new Map<string, { x: number; y: number; z: number }>();
    const mine = this.actors.me?.figure;
    if (mine && (this.latestMe?.shield ?? 0) > 0) {
      on.set('me', mine.root.position);
    }
    for (const [id, v] of this.actors.players) {
      if (
        v.figure &&
        (this.remoteLooks.get(id)?.shield ?? 0) > 0 &&
        !this.edgeHidden.has(`p:${id}`)
      ) {
        on.set(`p:${id}`, v.figure.root.position);
      }
    }
    this.bubbles?.show(on, now);
  }

  private bodyOf(r: Ref): Body | undefined {
    if (r.kind === 'mob') {
      const dead = this.actors.mobs.has(r.id)
        ? undefined
        : this.actors.dying.find((d) => d.id === r.id);
      const at = (dead?.view ?? this.actors.mobs.get(r.id))?.at;
      const m = mobById(dead ? dead.type : this.actors.mobTypes.get(r.id));
      return at && m && { ...at, radius: m.radius, height: m.height };
    }
    if (r.id === this.deps.player.characterId) {
      const p = this.predictor?.state;
      return this.placed && p ? playerBody(p.x, p.y, p.z) : undefined;
    }
    const at = this.actors.players.get(r.id)?.at;
    return at && playerBody(at.x, at.y, at.z);
  }

  /** Redraws the player when their class or what their newest frame says they wear has changed, and tells the wardrobe what's worn. */
  private dressMe(): void {
    this.actors.me?.dress(this.meCls, this.latestMe?.look, this.dressing);
    this.host.wear(this.latestMe?.look ?? OWN_LOOK);
  }

  private readonly dressing = (look: ModelLook) => this.made(look);

  /** A figure for look, drawn as as, made in the background. */
  private drawn(look: ModelLook, yaw: number, as = look.file): Drawn {
    return new Drawn(this.made(look), yaw, as, this.pacing, look);
  }

  /** A figure for look; a model that fails to load, but for its map going first, says why once. */
  private made(look: ModelLook): Promise<Figure> {
    const { figures, scene } = this;
    const made = figures ? figures.make(look) : Promise.reject(new Error('no scene'));
    made.catch((err: unknown) => {
      if (scene && !scene.isDisposed) {
        warnOnce(
          `${look.file} didn't load (${err instanceof Error ? err.message : String(err)}), so it isn't drawn`,
        );
      }
    });
    return made;
  }

  /** The player's class: the store's, which a promotion changes, else the one the world was entered with. */
  private get cls(): string {
    return this.host.character.now()?.class ?? this.deps.player.cls;
  }

  /** The region's area the player stands in, from its bake; undefined off a region. */
  private area(): RegionArea | undefined {
    return this.map?.region?.region.areas.find((a) => a.id === this.areaId);
  }

  /** Whether the player stands where nobody fights: a region's town area. */
  private inTown(): boolean {
    return this.area()?.kind === 'town';
  }

  /** The movement this map steps the player with at moveSpeed: no wings in a match or a place below. */
  private moves(moveSpeed: number): Params {
    const map = this.map;
    const p = movementParams(moveSpeed);
    return map?.prepWall || map?.battle || map?.region?.region.under ? unwinged(p) : p;
  }

  private moveSpeed(): number {
    return this.host.character.now()?.sheet?.derived?.moveSpeed ?? 0;
  }

  private setStalled(stalled: boolean): void {
    if (stalled !== this.stalled) {
      this.stalled = stalled;
      this.host.setWorldStalled(stalled);
    }
  }

  /** The yaw an action aims along: to the lock, in or out of its reach, else the player's heading, as a heal, aiming at no one, always does; and the lock's ref for the world to hit first, "" for none. */
  private aimFor(heals: boolean): { readonly yaw: number; readonly target: string } {
    this.lock.endRun(); // an attack or a skill going out ends the run of Tabs
    const s = this.predictor?.state;
    if (!s) {
      return { yaw: 0, target: '' };
    }
    const heading = yawOf(s.hx, s.hz);
    if (heals) {
      return { yaw: heading, target: '' };
    }
    const locked = this.lock.update(s.x, s.z, this.marks);
    return { yaw: aimYaw(s.x, s.z, heading, locked), target: locked?.id ?? '' };
  }

  /** Each unit drawn with its statuses as the newest frames list them, each until its end tick: their marks on them, and the HUD's icons for the player, the lock and party members here. */
  private showStatuses(now: number): void {
    const tick = this.lastTick;
    const units = new Map<string, readonly StatusOn[]>();
    const put = (ref: string, on: readonly StatusOn[]) => {
      units.set(
        ref,
        on.filter((s) => s.ends > tick),
      );
    };
    const me = this.latestMe;
    if (me && this.actors.me) {
      put(`p:${me.id}`, me.statuses);
    }
    for (const id of this.actors.players.keys()) {
      put(`p:${id}`, this.remotes?.statusesOf(id) ?? []);
    }
    for (const id of this.actors.mobs.keys()) {
      put(`m:${id}`, this.mobs.statusesOf(id));
    }
    let marked: ReadonlyMap<string, readonly StatusOn[]> = units;
    if (this.edgeHidden.size > 0) {
      this.markedUnits.clear();
      for (const [ref, on] of units) {
        if (!this.edgeHidden.has(ref)) {
          this.markedUnits.set(ref, on);
        }
      }
      marked = this.markedUnits;
    }
    this.combat?.statuses(marked);
    this.publishStatuses(units, now);
  }

  /** The HUD's statuses: the player's own, the locked mob's, and each party member's on this map, each timed from when it first showed, or restarted, to its end tick; and in a match, each fighter's for their frame, with their level and HP. */
  private publishStatuses(units: ReadonlyMap<string, readonly StatusOn[]>, now: number): void {
    const seen = new Set<string>();
    const timed = (ref: string): ShownStatus[] =>
      (units.get(ref) ?? []).map((s) => {
        const key = `${ref} ${s.id}`;
        seen.add(key);
        let t = this.statusTimes.get(key);
        if (t?.ends !== s.ends) {
          t = {
            id: s.id,
            ends: s.ends,
            from: now,
            until: now + (s.ends - this.lastTick) * this.timing.tickMs,
          };
          this.statusTimes.set(key, t);
        }
        return { id: t.id, from: t.from, until: t.until };
      });
    const me = this.deps.player.characterId;
    const here: Record<string, ShownStatus[] | null> = {};
    for (const m of this.host.party()?.members ?? []) {
      const known = m.characterId === me ? null : this.mateAt(m);
      if (known) {
        here[m.characterId] = known.drawn ? timed(`p:${m.characterId}`) : null; // out of sight: the frames don't bring theirs
      }
    }
    this.host.showStatuses({
      me: timed(`p:${me}`),
      target: this.lockedId === null ? [] : timed(this.lockedId),
      party: here,
    });
    const fought: Record<string, FighterLive> = {};
    for (const f of this.host.match()?.sides.flat() ?? []) {
      const p = this.remotes?.infoOf(f.id); // never the player, who isn't among the remotes
      if (p) {
        const down = this.deadRemotes.has(f.id);
        fought[f.id] = {
          level: p.level,
          hp: down ? 0 : p.hp,
          maxHp: p.maxHp,
          down,
          statuses: timed(`p:${f.id}`),
        };
      }
    }
    this.host.showFighters(fought);
    for (const key of this.statusTimes.keys()) {
      if (!seen.has(key)) {
        this.statusTimes.delete(key);
      }
    }
  }

  /** Keeps the lock on the units drawn this frame and marks it with the outline and the ring, on a map with combat while the player may act; meanwhile the lock waits. */
  private showLock(now: number): void {
    const s = this.predictor?.state;
    const locked =
      s && !this.inTown() && this.free() ? this.lock.update(s.x, s.z, this.marks) : null;
    const ref = locked ? parseRef(locked.id) : undefined;
    const view = ref && this.drawnOf(ref);
    const at = view?.at;
    const height =
      ref?.kind === 'mob' ? mobById(this.actors.mobTypes.get(ref.id))?.height : movement.height;
    this.outline?.mark(
      locked && view?.figure
        ? { figure: view.figure, height: height ?? movement.height, radius: locked.radius }
        : null,
    );
    this.ring?.show(locked && at ? { ...at, radius: locked.radius } : null, now);
    this.lockedAt = locked && at ? { x: at.x, z: at.z } : null;
    this.lockedId = locked?.id ?? null;
    this.host.showTarget(locked && ref ? this.targetOf(ref, locked) : null);
  }

  /** The target window's lock: a mob's kind and its HP as drawn, a player's name, class, level and HP as of the newest frame. */
  private targetOf(ref: Ref, m: Mark): Target | null {
    if (ref.kind === 'mob') {
      const type = this.actors.mobTypes.get(ref.id);
      return type ? { kind: 'mob', ref: m.id, type, hp: m.hp } : null;
    }
    const p = this.remotes?.infoOf(ref.id);
    return p
      ? {
          kind: 'player',
          ref: m.id,
          name: p.name,
          cls: p.cls,
          level: p.level,
          hp: m.hp,
          maxHp: p.maxHp,
          bot: p.bot,
        }
      : null;
  }

  /** A unit's statuses as of the newest frame, by its ref. */
  private statusesAt(ref: string): readonly StatusOn[] {
    const r = parseRef(ref);
    if (r?.kind === 'mob') {
      return this.mobs.statusesOf(r.id);
    }
    return r ? (this.remotes?.statusesOf(r.id) ?? []) : [];
  }

  /** What each key offers now, for the skill bar: its root, or the follow-up its chain gives now, judged on the lock as drawn. */
  private showChains(): void {
    const bar = this.host.skillBar;
    const cls = this.host.character.now()?.class ?? '';
    const n = this.chainNow(this.marks.find((m) => m.id === this.lockedId) ?? null);
    bar.showLive(bar.slots().map((root) => (root && n ? liveSkill(cls, root, n) : root)));
  }

  /** What chains are judged by now, with the lock as given: the input a press would go with, the player's points and cooldowns, their latest hits and dodge, and how far the lock is and its statuses as of the newest frame. */
  private chainNow(locked: Mark | null): ChainNow | null {
    const c = this.host.character.now();
    const s = this.predictor?.state;
    if (!c || !s) {
      return null;
    }
    return {
      seq: this.deps.socket.sequence,
      tickMs: this.timing.tickMs,
      now: this.deps.now(),
      invested: c.sheet?.skills?.invested ?? {},
      cooldowns: this.host.skillBar.cooldowns(),
      hits: this.chainMemory.hits,
      dodged: this.chainMemory.dodged,
      blocked: this.chainMemory.blocked,
      held: this.restrained().held,
      cantAct: this.restrained().act,
      lock: locked && {
        far: Math.hypot(locked.x - s.x, locked.z - s.z),
        statuses: this.statusesAt(locked.id),
        tick: this.lastTick,
      },
    };
  }

  /** A mob's attack passed through the player's own dodge, or their block stopped it: the world sends a tick's frame before its events, so the newest frame acked the input it counts the counter from. */
  private guardedBy(d: Data<'damage'>): void {
    const to = parseRef(d.target);
    if (to?.kind !== 'player' || to.id !== this.deps.player.characterId) {
      return;
    }
    if (d.dodge) {
      this.chainMemory.dodge(this.ackSeq);
    } else if (d.block) {
      this.chainMemory.block(this.ackSeq);
    }
  }

  /** Where the map views mark the player, the party members on this map, the lock and the field boss, as drawn, about ten times a second. */
  private publishMarks(now: number): void {
    if (now < this.marksDue) {
      return;
    }
    this.marksDue = now + MARKS_MS;
    const s = this.predictor?.state;
    const me = this.actors.me?.at;
    const joined = this.host.party();
    const spots = this.host.partySpots();
    const members = joined?.members ?? [];
    for (const [id, left] of this.leftSight) {
      if (left.spots !== spots) {
        this.leftSight.delete(id); // the server has spoken since, a second at most
      }
    }
    const boss = this.host.fieldBoss();
    const bossAt = boss ? this.actors.mobs.get(boss.mobId)?.at : undefined;
    this.host.map.mark({
      me: me && s ? { x: me.x, z: me.z, yaw: yawOf(s.hx, s.hz) } : null,
      party: members.flatMap((m) => {
        if (m.characterId === this.deps.player.characterId) {
          return [];
        }
        const at = this.mateAt(m)?.at;
        if (at) {
          return [{ id: m.characterId, name: m.name, x: at.x, z: at.z }];
        }
        const gate =
          m.online && m.channel === this.channel ? gateBetween(this.mapId, m.mapId) : null; // in the place below, or the region above, through the paired channel
        return gate
          ? [{ id: m.characterId, name: m.name, x: gate.x, z: gate.z, gate: true as const }]
          : [];
      }),
      lock: this.lockedAt,
      boss: bossAt ? { x: bossAt.x, z: bossAt.z } : null,
    });
  }

  /** Where party member m stands here as far as the player knows: drawn; or, on a map cut by cells, online and out of sight where the server's latest spots list them, or where last drawn till it next speaks (large-regions.md section 5). */
  private mateAt(m: PartyView['members'][number]): { at: MapSpot; drawn: boolean } | null {
    const drawn = this.actors.players.get(m.characterId)?.at;
    if (drawn) {
      return { at: drawn, drawn: true };
    }
    if (!m.online || m.mapId !== this.mapId || m.channel !== this.channel) {
      return null;
    }
    const spots = this.host.partySpots();
    const left = this.leftSight.get(m.characterId);
    const at = spots[m.characterId] ?? (left?.spots === spots ? left.at : undefined);
    return at ? { at, drawn: false } : null;
  }

  /** Tab: locks the nearest mob or enemy not yet locked in this run of Tabs, on a map with combat while the player may act. */
  private nextTarget(): void {
    const s = this.predictor?.state;
    if (s && !this.inTown() && this.free()) {
      this.lock.next(s.x, s.z, this.marks);
    }
  }

  /** A fresh press or a held key attacks as soon as an attack may start: at a cancelable skill's cancel point, or as the running action ends; a held key never goes ahead of a press waiting for its moment. */
  private attack(fresh: boolean): void {
    const clock = this.actions;
    if (this.walledUp || !this.free() || !clock || this.restrained().act) {
      return; // the server runs no combat before a round, and drops an attack a status stops
    }
    if (!this.plunge.allows(this.predictor?.state ?? {})) {
      return; // a dive is the action, and a press that started one is said once
    }
    if (fresh) {
      if (!clock.press('attack', () => this.attack(true))) {
        return;
      }
    } else if (clock.waiting()) {
      return;
    } else if (!clock.canStart('attack')) {
      clock.repeatWhenFree(() => this.attackHeld && this.attack(false));
      return;
    }
    const { yaw: aim, target } = this.aimFor(false);
    const seq = this.deps.socket.sequence;
    if (!this.deps.socket.sendAction('attack', { aim, target })) {
      return;
    }
    this.predictor?.mark(seq, (s, _g, p) => plunge(endClimb(endSprint(s)), p)); // the world ends the sprint's count and a climb, and a flier dives, from the input after the press
    if (this.predictor?.state.flying) {
      this.plunge.sent();
      return; // a flier's attack is the plunge: no swing to play
    }
    this.host.endChannel(); // an attack starting cancels the channel
    const timing = attackTiming(this.host.character.now()?.sheet, this.cls, this.timing.tickMs);
    clock.begin(timing);
    const beats = this.act(timing, 'attack');
    this.myAim = { yaw: aim, until: beats.strikeEnd, target }; // facing free once it has struck, as a skill's
    const p = this.predictor?.state;
    if (p) {
      this.combat?.attack(
        this.deps.player.characterId,
        this.cls,
        beats,
        playerBody(p.x, p.y, p.z),
        aim,
      );
    }
  }

  /** A status that stops acting ends the player's own action, as the world ends it: its swing and look go, a flinch takes over, and no press waits for its moment. */
  private stopAction(now: number): void {
    this.actions?.reset();
    this.myAim = null;
    this.myDodge = null;
    this.actors.me?.figure?.pose('flinch', now);
    this.combat?.stopped(this.deps.player.characterId);
  }

  /** What the player's statuses keep them from, as the world last sent them. */
  private restrained(): { act: boolean; skills: boolean; held: boolean } {
    return blocked(this.latestMe?.statuses ?? [], this.lastTick);
  }

  /** The player's own action drawn from now over its beats. */
  private act(timing: ActionTiming, kind: ActionPose): Beats {
    const beats = beatsOf(timing, this.deps.now(), this.timing.tickMs);
    this.actors.me?.act(kind, beats);
    return beats;
  }

  /** A body in a dive: its streak follows it, and the world's clock notes it, for the strike its landing brings. */
  private dives(id: string, view: Drawn, gait: Gait, at: Point): void {
    const diving = gait.air?.dive === true;
    if (diving) {
      view.diveAt = this.deps.now();
    }
    this.combat?.dive(`p:${id}`, diving, at);
  }

  /** Another player's basic attack, drawn over its length; the player's own, already drawn, says the world counted it. A plunge's strike, the action the world sends once a dive lands, is the class's chop with a ring of dust at the landing spot, whoever's it is. */
  private onAttackUsed(d: Data<'attackUsed'>): void {
    const mine = d.attacker === this.deps.player.characterId;
    if (mine) {
      this.actions?.counted();
    }
    const v = mine ? this.actors.me : this.actors.players.get(d.attacker);
    const cls = mine ? this.cls : this.remotes?.classOf(d.attacker);
    const at = v?.at;
    if (!v || !cls || !at) {
      return;
    }
    const struck = struckFromDive(this.deps.now(), v.diveAt);
    if (mine && !struck) {
      return;
    }
    const beats = beatsOf(attackIn(cls, d.lengthTicks), this.deps.now(), this.timing.tickMs);
    v.act(struck ? 'plunge' : 'attack', beats);
    this.remoteAims.set(d.attacker, { yaw: d.aim, until: beats.strikeEnd });
    if (struck) {
      this.combat?.plungeStrike(at);
      return;
    }
    this.combat?.attack(d.attacker, cls, beats, playerBody(at.x, at.y, at.z), d.aim);
  }

  /** Another player's skill, drawn from its arrival at the stage its trait gives; the player's own buff is timed here for the character window. */
  private onSkillUsed(d: Data<'skillUsed'>): void {
    const skill = skillById(d.skill);
    const stage = skill && usedStage(skill, d.stage, d.trait);
    if (!skill || !stage) {
      return;
    }
    if (d.caster !== this.deps.player.characterId) {
      const v = this.actors.players.get(d.caster);
      const at = v?.at;
      if (v && at) {
        const timing = skillTiming(stage, this.timing.tickMs);
        const beats = beatsOf(timing, this.deps.now(), this.timing.tickMs);
        v.act(actionOf(skill), beats);
        this.remoteAims.set(d.caster, { yaw: d.aim, until: beats.strikeEnd });
        this.combat?.skill(
          d.caster,
          skill,
          stage,
          beats,
          playerBody(at.x, at.y, at.z),
          d.aim,
          parseRef(d.target),
        );
      }
      return;
    }
    if (skill.effect === 'buff') {
      const points = this.host.character.now()?.sheet?.skills?.invested[d.skill] ?? 0;
      this.host.skillBar.buff({
        skill: d.skill,
        points,
        trait: d.trait,
        until: this.deps.now() + stage.duration_ms,
      });
    }
  }

  /** A buff that speeds the player paces the prediction as the world moves them: faster from the input after its hit, back from the one after its end. */
  private buffPaces(skill: Skill, stage: SkillStage, timing: ActionTiming): readonly Pace[] {
    const c = this.host.character.now();
    const bonus =
      skill.effect === 'buff'
        ? (bonusAt(stage.bonus, c?.sheet?.skills?.invested[skill.id] ?? 0).moveSpeed ?? 0)
        : 0;
    const predictor = this.predictor;
    if (bonus <= 0 || !predictor) {
      return [];
    }
    const fast = this.moves(moveSpeedWith(c?.sheet?.derived?.moveSpeed ?? 0, bonus));
    const hit = this.deps.socket.sequence + actionPoints(timing.ticks, stage.hit, stage.cancel).hit;
    return [
      predictor.pace(hit, () => fast),
      predictor.pace(hit + ticksIn(stage.duration_ms, this.timing.tickMs), () => {
        const now = this.host.character.now();
        const sheet = {
          moveSpeed: now?.sheet?.derived?.moveSpeed ?? 0,
          skillsMoveSpeed: now?.sheet?.derivedSkills?.moveSpeed ?? 0,
        };
        const invested = now?.sheet?.skills?.invested ?? {};
        return this.moves(
          moveSpeedWithout(sheet, now?.class ?? '', invested, this.host.skillBar.buffs(), skill.id),
        );
      }),
    ];
  }

  /** A moving skill's way, kept for its use to send, and its move marked to start from the input after the press, as the world starts it, a break-free ending the hold first; null for a skill that neither moves nor breaks free. */
  private startMove(skill: Skill, stage: SkillStage, target: string): MoveMark | null {
    const s = this.predictor?.state;
    const move = stage.move;
    const lock = this.marks.find((m) => m.id === target) ?? null;
    this.myWay = move && s ? wayFor(move, s, this.heldNow, lock) : null;
    if (!this.predictor) {
      return null;
    }
    const seq = this.deps.socket.sequence;
    if (!move || !this.myWay) {
      return skill.breaks_control ? this.predictor.mark(seq, (at) => at, true) : null;
    }
    const steps = ticksIn(move.time_ms, this.timing.tickMs) * this.timing.stepsPerTick;
    const after = seq + (move.delay_ms > 0 ? ticksIn(move.delay_ms, this.timing.tickMs) : 0); // ticksIn holds any time to a tick at least
    return this.predictor.mark(after, moveStart(move, this.myWay, steps), skill.breaks_control);
  }

  /** The player's own skill starts as sent: its action, beats, pace and move; the undo, for a refusal, takes them back. */
  private beginSkill(skill: Skill, stage: SkillStage): () => void {
    this.host.endChannel(); // a skill starting cancels the channel
    const timing = skillTiming(stage, this.timing.tickMs);
    const giveBack = this.actions?.begin(timing) ?? (() => undefined);
    const paces = this.buffPaces(skill, stage, timing);
    const beats = this.act(timing, actionOf(skill));
    const aim = { ...this.aimFor(skill.effect === 'heal'), until: beats.strikeEnd };
    this.myAim = aim;
    const dodge =
      stage.dodge_ms > 0 ? { from: beats.start, until: beats.start + stage.dodge_ms } : null;
    if (dodge) {
      this.myDodge = dodge;
    }
    const mark = this.startMove(skill, stage, aim.target);
    const p = this.predictor?.state;
    if (p) {
      this.combat?.skill(
        this.deps.player.characterId,
        skill,
        stage,
        beats,
        playerBody(p.x, p.y, p.z),
        aim.yaw,
        parseRef(aim.target),
      );
    }
    return () => {
      giveBack();
      if (this.myAim === aim) {
        this.myAim = null;
      }
      if (dodge && this.myDodge === dodge) {
        this.myDodge = null;
      }
      if (mark) {
        this.predictor?.dropMark(mark);
      }
      for (const m of paces.toReversed()) {
        this.predictor?.dropPace(m); // the last applied first, so each gives back the pace before it
      }
    };
  }

  private newSkillKeys(): SkillKeys {
    const socket = this.deps.socket;
    return new SkillKeys({
      slots: () => this.host.skillBar.slots(),
      caster: () => {
        const c = this.host.character.now();
        const p = this.predictor?.state;
        return c
          ? {
              invested: c.sheet?.skills?.invested ?? {},
              traits: c.sheet?.skills?.traits ?? {},
              energy: this.host.energyShown(),
              cooldownSpeed: c.sheet?.derived?.cooldownSpeed ?? 0,
              dead: this.transitionState.dead,
              cantAct: this.restrained().act,
              silenced: this.restrained().skills,
              held: this.restrained().held,
              hurt: c.hp < c.maxHp,
              feet: this.placed && p ? { x: p.x, y: p.y, z: p.z } : null,
              hurtAllies: this.hurtAllies(c.id).map((a) => a.at),
            }
          : null;
      },
      notStarted: () => this.walledUp,
      diving: () => this.predictor?.state.plunging === true,
      tickMs: this.timing.tickMs,
      now: this.deps.now,
      cooldowns: () => this.host.skillBar.cooldowns(),
      cool: (skill, cooldown) => this.host.skillBar.cool(skill, cooldown),
      keyable: (skill) => keyable(this.host.character.now()?.class ?? '', skill),
      live: (root) => {
        const s = this.predictor?.state;
        const locked = s ? this.lock.update(s.x, s.z, this.marks) : null; // the lock the press would aim at
        const n = this.chainNow(locked);
        return n ? liveSkill(this.host.character.now()?.class ?? '', root, n) : root;
      },
      remember: (skill, stage) =>
        this.chainMemory.used(
          skill,
          socket.sequence,
          actionPoints(skillTiming(stage, this.timing.tickMs).ticks, stage.hit, stage.cancel).hit,
        ),
      use: (skill, root) => {
        this.predictor?.mark(socket.sequence, (s) => endClimb(endFlight(endSprint(s)))); // the press, sent, ends the sprint's count, the flight and a climb from its next input, as the world ends them
        return socket.request(
          'useSkill',
          {
            skill,
            chainRoot: root,
            aim: this.myAim?.yaw ?? 0,
            target: this.myAim?.target ?? '',
            ...(this.myWay && { way: this.myWay }),
          },
          socket.sequence,
        ); // the aim, lock and way its begin just took
      },
      notice: (text) => this.host.toast(text),
      free: (again) => this.actions?.press('skill', again) ?? false,
      awaitCount: (again) => this.actions?.awaitCount(again) ?? false,
      begin: (skill, stage) => this.beginSkill(skill, stage),
      spend: (cost) => this.host.spendEnergy(socket.sequence, cost),
    });
  }

  private newPotionKeys(): PotionKeys {
    return new PotionKeys({
      vitals: () => this.host.character.now(),
      useTab: () => this.host.useTab(),
      use: (potion) =>
        this.deps.socket.request('useItem', {
          idempotencyKey: idempotencyKey(),
          itemId: potion.itemId,
          template: potion.template,
        }),
      drank: (template, hp) => this.host.drank(template, hp),
      notice: (text) => this.host.toast(text),
    });
  }

  /** The teleport channel's glow round the player, from the Response till the channel ends; a moment past its length, should no MapChange or cancel come. */
  private channelGlow(fx: Fx, to: Destination | null): void {
    this.glow?.();
    this.glow =
      to === null
        ? null
        : teleportGlow(
            fx,
            fx.now() + limits.teleport_channel_ms + GLOW_SLACK_MS,
            () => this.actors.me?.at,
          );
  }

  /** The player's own cancel: the pose it cut off, left where it's drawn. */
  private afterimage(): void {
    const me = this.actors.me;
    const at = me?.at;
    if (me && at) {
      this.combat?.afterimage(at, me.yaw, me.figure);
    }
  }

  /** Whom the player's own heal finds, as the world picks: themselves if hurt, then the nearest hurt members it reaches. */
  private healedBy(stage: SkillStage): string[] {
    const c = this.host.character.now();
    const feet = this.predictor?.state;
    if (!c || !feet) {
      return [];
    }
    const radius = stage.shape?.radius ?? 0;
    const allies = this.hurtAllies(c.id)
      .flatMap((a) => (a.at ? [{ ref: `p:${a.id}`, d: healReach(feet, a.at) }] : []))
      .filter((a) => a.d <= radius)
      .sort((a, b) => a.d - b.d)
      .map((a) => a.ref);
    return [...(c.hp < c.maxHp ? [`p:${c.id}`] : []), ...allies].slice(0, stage.targets);
  }

  /** The party members alive on this map below full HP, but for self, and where each is drawn, null for one not yet. */
  private hurtAllies(self: string): { id: string; at: Point | null }[] {
    return (this.host.party()?.members ?? [])
      .filter(
        (m) =>
          m.characterId !== self &&
          m.online &&
          m.mapId === this.mapId &&
          m.channel === this.channel &&
          m.hp > 0 &&
          m.hp < m.maxHp,
      )
      .map((m) => ({ id: m.characterId, at: this.actors.players.get(m.characterId)?.at ?? null }));
  }

  /** A press the server answers: a refusal is said as a notice. */
  private press(sent: Promise<unknown>): void {
    sent.catch((err: unknown) => {
      if (err instanceof RequestError && err.code !== 'disconnected' && err.code !== 'timeout') {
        this.host.toast(err.message);
      }
    });
  }

  /** The talk key enters the portal the player stands in, else talks to the nearest NPC within reach. */
  private talk(): void {
    const p = this.predictor?.state;
    const map = this.map;
    if (!p || !map || !this.free()) {
      return;
    }
    if (standsIn(p, map)) {
      this.press(this.deps.socket.request('enterPortal', {}, this.deps.socket.sequence));
      return;
    }
    const npc = this.nearestInReach(p);
    if (!npc) {
      return;
    }
    this.press(this.deps.socket.request('talk', { npcId: npc.id }, this.deps.socket.sequence));
  }

  /** The loot key opens the loot window on the player's pouches within reach; while it's open, it takes every item in them. */
  private loot(): void {
    const s = this.host.pouches.state();
    if (!this.free() || s.inReach.length === 0) {
      return;
    }
    if (!this.host.windows.open().includes('loot')) {
      this.host.windows.openWindow('loot');
      return;
    }
    void s.take(picksInReach(s), (picks) =>
      this.deps.socket.request('takeLoot', { picks: [...picks] }, this.deps.socket.sequence),
    );
  }

  /** How far the player's middle is from a pouch, as the server measures loot reach. */
  private reachToPouch(x: number, y: number, z: number, p: State): number {
    return Math.hypot(x - p.x, y - (p.y + movement.height / 2), z - p.z);
  }

  /** The player's pouches within reach, by id, for the window and the prompt; the window closes once none is, or the player died. */
  private reachPouches(): void {
    const p = this.predictor?.state;
    const inReach =
      p && this.placed && !this.transitionState.dead
        ? this.host.pouches
            .state()
            .pouches.filter((o) => this.reachToPouch(o.x, o.y, o.z, p) <= lootData.reach)
            .map((o) => o.id)
        : [];
    this.host.pouches.setInReach(inReach);
    if (inReach.length === 0 && this.host.windows.open().includes('loot')) {
      this.host.windows.closeWindow('loot');
    }
  }

  /** How far the player's middle is from an NPC's point, as the server measures talk reach. */
  private reachTo(npc: Npc, p: State): number {
    const ground = this.map ? groundUnder(this.map, npc.x, npc.z) : 0;
    return Math.hypot(Math.hypot(npc.x - p.x, npc.z - p.z), p.y + movement.height / 2 - ground);
  }

  private nearestInReach(p: State): Npc | undefined {
    return npcsOn(this.mapId)
      .map((npc) => ({ npc, d: this.reachTo(npc, p) }))
      .filter((n) => n.d <= npcData.talk_reach)
      .sort((a, b) => a.d - b.d)[0]?.npc;
  }

  /** The NPC's dialog closes once the player dies, walks out of its reach, or leaves its map. */
  private closeDialogOutOfReach(): void {
    if (!this.host.windows.open().includes('npc')) {
      return;
    }
    const dialog = this.host.windows.dialog();
    const npc = dialog ? npcById(dialog.npcId) : undefined;
    const p = this.predictor?.state;
    if (
      !npc ||
      !p ||
      npc.map !== this.mapId ||
      this.reachTo(npc, p) > npcData.talk_reach ||
      this.transitionState.dead
    ) {
      this.host.windows.closeWindow('npc');
    }
  }

  /** The shop, the marketplace and the forge close, as the dialog does, once the player dies, walks out of the shopkeeper's, broker's or blacksmith's reach, or leaves its map; the world checks the reach on every call. */
  private closeShopOutOfReach(): void {
    const p = this.predictor?.state;
    for (const [name, id] of [
      ['shop', this.host.windows.shopNpc()],
      ['market', this.host.windows.marketNpc()],
      ['forge', this.host.windows.forgeNpc()],
    ] as const) {
      if (!this.host.windows.open().includes(name)) {
        continue;
      }
      const npc = id ? npcById(id) : undefined;
      if (
        !npc ||
        !p ||
        npc.map !== this.mapId ||
        this.reachTo(npc, p) > npcData.talk_reach ||
        this.transitionState.dead
      ) {
        this.host.windows.closeWindow(name);
      }
    }
  }

  /** The talk key's prompt over the portal the player stands in, else over the NPC in reach whose dialog isn't open (key-bindings.md section 6). */
  private showPrompt(): void {
    const p = this.predictor?.state;
    const map = this.map;
    const key = keyOf(keyTable(this.host.settings.keys()), 'talk', this.host.settings.printed());
    const portal = p && map && this.free() ? standsIn(p, map) : undefined;
    const npc =
      p && !portal && this.free() && !this.host.windows.open().includes('npc')
        ? this.nearestInReach(p)
        : undefined;
    if (portal && map) {
      const y = groundUnder(map, portal.x, portal.z) + PORTAL_LABEL_M;
      this.labels.set('prompt', 'prompt', `${key} Enter`, portal.x, y, portal.z, MARKER_LIFT_PX);
    } else if (npc) {
      const y = (this.actors.npcs.get(npc.id)?.y ?? 0) + movement.height + NAME_LIFT_M;
      this.labels.set('prompt', 'prompt', `${key} Talk`, npc.x, y, npc.z, PROMPT_LIFT_PX);
    } else {
      this.labels.set('prompt', 'prompt', '', 0, 0, 0);
    }
    this.showLootPrompt(p);
  }

  /** The loot key's prompt over the nearest pouch in reach while the loot window is shut. */
  private showLootPrompt(p: State | undefined): void {
    const s = this.host.pouches.state();
    const near =
      p && this.free() && !this.host.windows.open().includes('loot')
        ? s.pouches
            .filter((o) => s.inReach.includes(o.id))
            .map((o) => ({ o, d: this.reachToPouch(o.x, o.y, o.z, p) }))
            .sort((a, b) => a.d - b.d)[0]?.o
        : undefined;
    if (!near) {
      this.labels.set('loot-prompt', 'prompt', '', 0, 0, 0);
      return;
    }
    const key = keyOf(keyTable(this.host.settings.keys()), 'loot', this.host.settings.printed());
    this.labels.set(
      'loot-prompt',
      'prompt',
      `${key} Loot`,
      near.x,
      near.y + POUCH_PROMPT_M,
      near.z,
    );
  }

  /** Stands the NPCs, their marks and the portals' labels on a region's ground that came after they were placed. */
  private landed(): void {
    const map = this.map;
    if (!map) {
      return;
    }
    for (const n of this.actors.npcs.values()) {
      n.y = groundUnder(map, n.npc.x, n.npc.z);
    }
    this.showMarkers();
    this.showPortalLabels();
  }

  /** Each portal's label, over its ground, naming the map it leads to. */
  private showPortalLabels(): void {
    const map = this.map!;
    for (const p of map.portals) {
      const name = maps.find((m) => m.id === p.to)?.name ?? p.to;
      this.labels.set(
        `portal:${p.name}`,
        'portal',
        `To ${name}`,
        p.x,
        groundUnder(map, p.x, p.z) + PORTAL_LABEL_M,
        p.z,
      );
    }
  }

  /** Each NPC's name, and over it the marker of what it has for the player. */
  private showMarkers(): void {
    const player = this.host.questPlayer();
    for (const { npc, y } of this.actors.npcs.values()) {
      const id = npc.id;
      const top = y + movement.height + NAME_LIFT_M;
      this.labels.set(`npc:${id}`, 'npc', npc.name, npc.x, top, npc.z);
      const marker = markerFor(npc, player);
      this.labels.set(
        `mark:${id}`,
        'marker',
        marker ? MARKER_TEXT[marker] : '',
        npc.x,
        top,
        npc.z,
        MARKER_LIFT_PX,
      );
    }
  }

  /** Into a region's area, on a join or a step: its banner, its name and a hunting area's levels. */
  private enteredArea(id: string): void {
    this.areaId = id;
    this.host.map.inArea(id);
    const a = this.area();
    if (a) {
      this.banner(a.kind === 'hunting' ? `${a.name} · Lv ${a.levels[0]}–${a.levels[1]}` : a.name);
    }
  }

  /** The text along the top a while, as a map or an area is entered. */
  private banner(text: string): void {
    const el = document.createElement('div');
    el.style.cssText = `position:absolute;left:0;right:0;top:28px;text-align:center;color:#f4f4f8;font:600 22px sans-serif;text-shadow:0 0 4px #0a0c16;pointer-events:none;transition:opacity ${2 * FADE_MS}ms`;
    el.textContent = text;
    this.deps.parent.appendChild(el);
    const banner = {
      el,
      timer: setTimeout(() => {
        el.style.opacity = '0';
        banner.timer = setTimeout(() => this.dropBanner(), 2 * FADE_MS);
      }, BANNER_MS),
    };
    this.dropBanner();
    this.bannerEl = banner;
  }

  private dropBanner(): void {
    if (this.bannerEl) {
      clearTimeout(this.bannerEl.timer);
      this.bannerEl.el.remove();
      this.bannerEl = null;
    }
  }

  /** After a reconnect or a rejoin the server made: the same map waits for the next Snapshot; another map, or tick rate, builds anew. */
  private onWelcome(mapId: string, tickRateHz: number): void {
    this.feed.heard();
    if (mapId !== this.mapId || tickRateHz !== this.tickRateHz) {
      this.restartOn(mapId, tickRateHz, false);
      return;
    }
    this.transitionState = initialTransition;
    this.actions?.reset();
    this.lock.clear();
    this.chainMemory.clear(); // a rejoin is a new player to the world
    this.predictor?.endFight();
    this.placed = false;
    this.clearOthers();
  }

  private onTransition(msg: TransitionMsg): void {
    const r = transition(this.transitionState, msg, this.deps.player.characterId, this.mapId);
    this.transitionState = r.state;
    for (const a of r.actions) {
      this.applyTransition(a);
    }
  }

  private applyTransition(a: TransitionAction): void {
    switch (a.type) {
      case 'die':
        this.latestMe = null; // a frame from before the death can't place a respawn
        this.flash.set(false, this.deps.now());
        this.myDodge = null;
        this.actions?.reset();
        this.lock.clear();
        this.host.skillBar.endBuffs(); // the world ends them at death
        this.host.character.setDead(true);
        this.host.windows.closeWindow('npc');
        this.host.windows.closeWindow('shop');
        this.host.windows.closeWindow('market');
        return;
      case 'respawn-here':
        this.myDodge = null;
        this.actions?.reset(); // a round's reset gets up the one still standing too, mid-swing or mid-dodge (pvp.md section 7)
        this.lock.clear();
        this.host.character.setHp(a.hp);
        this.host.character.setDead(false);
        if (this.latestMe && !this.latestMe.dead) {
          this.placeAt(this.latestMe); // the world sends a tick's frame before its events, so the respawn's frame came first
        } else {
          this.placed = false; // its frame is still to come
        }
        return;
      case 'change-map':
        this.host.character.setDead(false);
        this.restartOn(a.mapId, this.tickRateHz, true, a.at);
        return;
    }
  }

  /** From now on an Arrival holds the next map's messages; the old map goes once the veil is down, and the new one builds from what it held. */
  private restartOn(mapId: string, tickRateHz: number, fade: boolean, at?: Spot): void {
    const next = new Arrival(this.deps.socket, mapId, tickRateHz, at);
    this.stopListening();
    this.placed = false;
    this.veil.style.opacity = '1';
    const go = () => {
      this.fading = null;
      this.arriving = null; // the old map's teardown mustn't take the new one's messages
      this.teardown();
      this.load(next);
    };
    if (fade) {
      this.arriving = next; // a teardown during the fade lets go of it
      this.fading = setTimeout(go, FADE_MS);
      return;
    }
    go();
  }

  private stopListening(): void {
    for (const off of this.offs) {
      off();
    }
    this.offs = [];
  }

  /** Lets go of everyone drawn from the frames, as on a rejoin. */
  private clearOthers(): void {
    this.remotes?.clear();
    this.mobs.clear();
    this.combat?.clear();
    this.renderClock.reset();
    this.actors.clearOthers((id) => this.labels.delete(`p:${id}`));
    this.remoteAims.clear();
    this.deadRemotes.clear();
    this.host.forgetNearby();
    this.bars.clear();
    this.marks.length = 0;
    this.pouchMarks?.dispose();
    this.host.pouches.setInReach([]);
  }

  /** Takes the map down: its scene and all it drew, its listeners and keys' state; the next build starts afresh. */
  private teardown(): void {
    this.visit++;
    this.resets0 += this.predictor?.resets ?? 0;
    if (this.fading !== null) {
      clearTimeout(this.fading);
      this.fading = null;
    }
    if (this.retrying !== null) {
      clearTimeout(this.retrying);
      this.retrying = null;
    }
    this.dropBanner();
    this.latestMe = null;
    this.latestOwn = undefined;
    this.stopListening();
    this.arriving?.take(); // a build never finished, or a fade under way
    this.arriving = null;
    this.deps.chunks.close(); // the next region starts them again
    this.clearOthers();
    this.actors.clearOwn();
    this.labels.clear();
    this.actions?.reset();
    this.actions = null;
    this.lock.clear();
    this.chainMemory.clear();
    this.predictor = null;
    this.before = null;
    this.correction = null;
    this.potionKeys = null;
    this.skillKeys = null;
    this.combat = null;
    this.walledUp = false;
    this.keptSide = 0;
    this.remoteLooks = new Map();
    this.leftSight.clear(); // where a member was last drawn is the old map's
    this.lastTick = 0; // the next map's clock is its own
    this.host.showTarget(null);
    this.host.map.reset();
    this.lockedAt = null;
    this.lockedId = null;
    this.marksDue = 0;
    this.myAim = null;
    this.myDodge = null;
    this.overlay.reset();
    this.flash.set(false, 0);
    this.placed = false;
    this.transitionState = initialTransition;
    this.setStalled(false);
    if (this.groundHeld) {
      this.groundHeld = false;
      this.host.setGroundLoading(false);
    }
    this.session?.dispose(); // its scene and all made on it, the last made first; a region's chunk work and stones' listener outlive the scene
    this.session = null;
  }
}
