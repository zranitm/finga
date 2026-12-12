// A figure drawn for one of the map's bodies: made in the background, its turn eased toward its facing.
import { movement } from '@/gamedata/movement';
import { turn } from '@/lib/angle';
import { sprintSteps } from '@/sim/step';

import type { Beats } from '../core/beats';
import type { LookWire } from '../systems/interpolation';
import type { Point } from '../systems/mob-attacks';

import type { Figure, Gait, Pose } from './body';
import { drawnAs, playerLook } from './looks';
import type { ModelLook } from './looks';
import type { ActionPose } from './model-looks';
import type { Pacing } from './pacing';

const TURN_MS = 60; // a turn eases most of the way in this
const CAST_EDGE_M = 1; // starting at CAST_M less this, stopping at CAST_M more
export const CAST_M = 25; // another player casts a shadow within this of the camera's target; past it the shadow map spares their draws

/** A figure drawn for one of the map's bodies, made in the background; its turn eases toward its facing. */
export class Drawn {
  figure: Figure | null = null;
  yaw: number;
  pinned = false; // posed every frame whatever its pacing: the player's own, and the one locked
  private casting = true;
  private gone = false;
  private latest = 0; // the redraw whose figure it waits for; an older one that comes after is dropped
  private last: { x: number; y: number; z: number } | null = null;
  private posed: { p: Pose; at: number } = { p: 'up', at: 0 };
  private keyed: { cls: string; look: LookWire | undefined } | null = null;
  private readonly beat: number;
  readonly height: number; // how tall it stands, its look's
  private readonly middle: number; // how high its bounds' middle is over its feet
  private readonly reach: number; // and how far they reach round it, a hover and gear past its cylinder too

  /** as: what it's drawn as, which a redraw changes; pacing says which frames its bones are posed, sized as look. */
  constructor(
    made: Promise<Figure>,
    yaw: number,
    public as: string,
    private readonly pacing: Pacing,
    look: ModelLook,
  ) {
    this.yaw = yaw;
    this.beat = pacing.beat();
    this.height = look.height;
    this.middle = look.height / 2;
    this.reach = Math.hypot(look.height / 2, (look.width ?? look.height) / 2) + look.height / 2; // round its middle, and half its height more for a weapon or a wing swung out
    this.redraw(made, as);
  }

  /** Redraws a player when their class or what their look shows has changed; a frame's look is weighed only when it's a new one. */
  dress(cls: string, look: LookWire | undefined, made: (look: ModelLook) => Promise<Figure>): void {
    if (this.keyed?.cls === cls && this.keyed.look === look) {
      return;
    }
    this.keyed = { cls, look };
    const as = drawnAs(cls, look);
    if (as !== this.as) {
      this.redraw(made(playerLook(cls, look)), as); // a promotion or a wardrobe change
    }
  }

  /** Draws it as made from now on, once made is in, which a later redraw overtakes; till then it shows what it did. */
  redraw(made: Promise<Figure>, as: string): void {
    this.as = as;
    const mine = ++this.latest;
    made.then(
      (f) => {
        if (this.gone || mine !== this.latest) {
          f.dispose();
          return;
        }
        this.figure?.dispose();
        this.figure = f;
        f.cast(this.casting); // before any frame draws it
        f.enhance(this.glowing);
        if (this.posed.p !== 'up') {
          f.pose(this.posed.p, this.posed.at); // taken while it loaded
        }
      },
      () => undefined, // nothing new to draw; made() says why
    );
  }

  /** When the world's clock last saw it diving, for the strike that follows its landing. */
  diveAt = -Infinity;

  private glowing = 0; // the enhancement level of its weapon, which a figure made later takes up

  /** The level of the weapon it holds, for its glow; the figure drawn now and any made after take it. */
  enhance(level: number): void {
    this.glowing = level;
    this.figure?.enhance(level);
  }

  /** Draws it at (x, y, z) turned toward yaw, its gait by gait, or else by how far it moved since the last frame. */
  draw(x: number, y: number, z: number, yaw: number, now: number, dtMs: number, gait?: Gait): void {
    const last = this.last;
    const moved = last ? Math.hypot(x - last.x, z - last.z) : 0;
    if (last) {
      last.x = x;
      last.y = y;
      last.z = z;
    } else {
      this.last = { x, y, z };
    }
    this.yaw = turn(this.yaw, yaw, Math.min(1, dtMs / TURN_MS));
    const f = this.figure;
    if (!f) {
      return;
    }
    f.root.position.set(x, y, z);
    f.root.rotation.y = this.yaw;
    f.update(
      now,
      dtMs,
      gait ?? gaitAt(dtMs > 0 ? (moved * 1000) / dtMs : 0, true),
      this.pinned || this.pacing.poses(x, y + this.middle, z, this.reach, this.beat),
    );
  }

  act(kind: ActionPose, beats: Beats): void {
    this.figure?.act(kind, beats);
  }

  /** Shows or hides it, as the player's blink while invulnerable does. */
  show(on: boolean): void {
    this.figure?.root.setEnabled(on);
  }

  /** Draws it faded, as a dodge shows, or whole; set each frame. */
  fade(on: boolean): void {
    this.figure?.fade(on);
  }

  /** Casts its shadow while away, its distance from the camera's target, is within CAST_M, by a metre either way so one on the line doesn't flicker. */
  castAt(away: number): void {
    this.casting = away < CAST_M + (this.casting ? CAST_EDGE_M : -CAST_EDGE_M);
    this.figure?.cast(this.casting);
  }

  /** Takes pose p from at, once. */
  pose(p: Pose, at: number): void {
    if (p !== this.posed.p) {
      this.posed = { p, at };
      this.figure?.pose(p, at);
    }
  }

  get at(): Point | undefined {
    return this.last ?? undefined;
  }

  /** Whether it's drawn this frame: made, and not hidden. */
  get shown(): boolean {
    return this.figure?.root.isEnabled() ?? false;
  }

  dispose(): void {
    this.gone = true;
    this.figure?.dispose();
    this.figure = null;
  }
}

const STILL_SPEED = 0.1;
const RUN_SPEED = 3; // m/s: from here a body runs rather than walks
const SPRINT_AT = sprintSteps(movement); // a body sprints from this count of sub-steps walked

/** A body moving at speed m/s: still, walking or running. */
const GAITS = {
  still: [
    { pace: 'still', onGround: false },
    { pace: 'still', onGround: true },
  ],
  walk: [
    { pace: 'walk', onGround: false },
    { pace: 'walk', onGround: true },
  ],
  run: [
    { pace: 'run', onGround: false },
    { pace: 'run', onGround: true },
  ],
  sprint: [
    { pace: 'sprint', onGround: false },
    { pace: 'sprint', onGround: true },
  ],
} as const satisfies Record<Gait['pace'], readonly [Gait, Gait]>;

/** A body moving at speed m/s, its sprint's count at sprint: a count at the sprint's start sprints, whatever a buff makes the walk. */
export function gaitAt(speed: number, onGround: boolean, sprint = 0): Gait {
  const pace =
    speed < STILL_SPEED
      ? 'still'
      : sprint >= SPRINT_AT
        ? 'sprint'
        : speed < RUN_SPEED
          ? 'walk'
          : 'run';
  return GAITS[pace][onGround ? 1 : 0];
}
