// The player's own body, stepped ahead of the world on the sim it runs, and set right from each Delta's state for its last input.
import { movement } from '@/gamedata/movement';
import type { TickTiming } from '@/lib/fixed-step';
import { RingBuffer } from '@/lib/ring-buffer';
import type { Input } from '@/sim/input';
import { faster, fighting, speedFactor, step } from '@/sim/step';
import type { Blocker, Geometry, Params, State } from '@/sim/step';

/** How far back unacknowledged ticks are kept, at any tick rate. */
export const HISTORY_MS = 2000;
/** The frames of its mobs the world keeps (mobs.History), which bound the view an input blocks at. */
const KEPT_FRAMES = 8;

/** What only the player's own reconcile reads of its body, in an OwnState: each unset or zero when the body holds nothing of it. */
export interface OwnServerState {
  /** A skill's dash or leap under way; unset when none. */
  readonly move?:
    | {
        readonly vx: number;
        readonly vz: number;
        readonly left: number;
        readonly stop: boolean;
        readonly through: boolean;
        readonly clearX: number;
        readonly clearZ: number;
      }
    | undefined;
  /** Sub-steps left of a status holding it; 0 when none. */
  readonly held?: number;
  /** A status slowing its walk; unset when none. */
  readonly slow?: { readonly left: number; readonly factor: number } | undefined;
  /** The mode it last stepped in: walk mode, or sprint mode when false. */
  readonly walk?: boolean;
  /** Flight's State beside the wings: beats spent, the ceiling over the surface left, left it by a jump, the key's last sub-step. */
  readonly beats?: number;
  readonly ceiling?: number;
  readonly jumped?: boolean;
  readonly pressed?: boolean;
}

/** A body as the server sends it, in a PlayerView. */
export interface ServerState {
  readonly x: number;
  readonly y: number;
  readonly z: number;
  readonly vx: number;
  readonly vy: number;
  readonly vz: number;
  readonly onGround: boolean;
  readonly hx: number;
  readonly hz: number;
  /** Sub-steps walked toward a sprint; 0 when none. */
  readonly sprint?: number;
  /** Flight's State others draw: the wings open, a plunge under way; each unset when false. */
  readonly flying?: boolean;
  readonly plunging?: boolean;
  /** Its hold on a climb; unset when none. */
  readonly climb?:
    | {
        readonly kind: number;
        readonly index: number;
        readonly push: number;
        readonly mantle: number;
        readonly nx: number;
        readonly nz: number;
      }
    | undefined;
}

/** A hold on a climb as the sim holds it: each field out when zero, the whole out when all are. */
function climbOf(c: NonNullable<ServerState['climb']>): Pick<State, 'climb'> {
  const held = Object.fromEntries(Object.entries(c).filter(([, v]) => v !== 0));
  return Object.keys(held).length > 0 ? { climb: held } : {};
}

/** A body as the sim steps it: the view of it, and for the player's own, the state only its reconcile reads. */
export function wireState(s: ServerState, own: OwnServerState = {}): State {
  const body = {
    x: s.x,
    y: s.y,
    z: s.z,
    vx: s.vx,
    vy: s.vy,
    vz: s.vz,
    on_ground: s.onGround,
    hx: s.hx,
    hz: s.hz,
  };
  const m = own.move;
  const moving: State =
    m && m.left > 0
      ? {
          ...body,
          move: {
            vx: m.vx,
            vz: m.vz,
            left: m.left,
            stop: m.stop,
            ...(m.through && { through: true, clear_x: m.clearX, clear_z: m.clearZ }),
          },
        }
      : body;
  const held: State = own.held ? { ...moving, held: own.held } : moving;
  const sprint: State = s.sprint ? { ...held, sprint: s.sprint } : held;
  const walk: State = own.walk ? { ...sprint, walk: true } : sprint;
  const winged: State = {
    ...walk,
    ...(s.flying && { flying: true }),
    ...(own.beats && { beats: own.beats }),
    ...(own.ceiling && { ceiling: own.ceiling }),
    ...(own.jumped && { jumped: true }),
    ...(own.pressed && { pressed: true }),
    ...(s.plunging && { plunging: true }),
    ...(s.climb && climbOf(s.climb)),
  };
  return own.slow && own.slow.left > 0
    ? { ...winged, slow: { left: own.slow.left, factor: own.slow.factor } }
    : winged;
}

/** A pace from the first input past after, as the world switches a buff's move speed at its hit and back at its end; params is read as it applies, so it follows a sheet that came since. */
export interface Pace {
  readonly after: number;
  readonly params: () => Params;
}

/** A skill's move from the first input past after, as the world starts it there: start lands a blink, or starts a dash or leap, on the state over that tick's ground. */
export interface Mark {
  readonly after: number;
  readonly start: (s: State, g: Geometry, p: Params) => State;
  /** A break-free's: it ends the hold first, as the world does. */
  readonly breaks: boolean;
}

interface TickEntry {
  readonly seq: number;
  readonly input: Input;
  /** The tick of the mobs drawn as it was predicted, which the world blocks it against and a replay uses again. */
  readonly view: number;
  /** The paces applied at its start, in order. */
  readonly paces: Pace[];
  /** The marks started at its start, after its paces, which a replay starts again. */
  readonly marks: Mark[];
  /** The pace its steps run at, which a replay runs them at again. */
  p: Params;
  steps: number;
  state: State;
}

/** The movement a player predicts with: its move speed over everyone's one pace, as the world moves it. */
export function movementParams(moveSpeed: number): Params {
  return faster(movement, speedFactor(moveSpeed));
}

/** The same body to the bit: the sims run alike, so any difference is the world's own, a push or a blocker the client didn't see. */
function same(a: State, b: State): boolean {
  return (
    a.x === b.x &&
    a.y === b.y &&
    a.z === b.z &&
    a.vx === b.vx &&
    a.vy === b.vy &&
    a.vz === b.vz &&
    a.on_ground === b.on_ground &&
    a.hx === b.hx &&
    a.hz === b.hz &&
    a.move?.vx === b.move?.vx &&
    a.move?.vz === b.move?.vz &&
    a.move?.left === b.move?.left &&
    a.move?.stop === b.move?.stop &&
    a.move?.through === b.move?.through &&
    a.move?.clear_x === b.move?.clear_x &&
    a.move?.clear_z === b.move?.clear_z &&
    a.held === b.held &&
    a.slow?.left === b.slow?.left &&
    a.slow?.factor === b.slow?.factor &&
    a.sprint === b.sprint &&
    a.walk === b.walk &&
    a.flying === b.flying &&
    a.beats === b.beats &&
    a.ceiling === b.ceiling &&
    a.jumped === b.jumped &&
    a.pressed === b.pressed &&
    a.plunging === b.plunging &&
    a.climb?.kind === b.climb?.kind &&
    a.climb?.index === b.climb?.index &&
    a.climb?.push === b.climb?.push &&
    a.climb?.mantle === b.climb?.mantle &&
    a.climb?.nx === b.climb?.nx &&
    a.climb?.nz === b.climb?.nz
  );
}

export class Predictor {
  state: State;
  /** How often the world was found elsewhere and the prediction replayed from it. */
  resets = 0;
  private readonly history: RingBuffer<TickEntry>;
  private readonly stepsPerTick: number;
  private current: TickEntry | null = null;
  private currentG: Geometry;
  /** Paces waiting for the first input past their seq, and for each applied one, the params it set and those it replaced. */
  private paces: Pace[] = [];
  /** Marks waiting for the first input past their seq. */
  private marks: Mark[] = [];
  private readonly applied = new WeakMap<
    Pace,
    { readonly set: Params; readonly replaced: Params }
  >();
  /** The last server state the history was settled on, and the input it acknowledged. */
  private server: { readonly state: State; readonly seq: number } | null = null;
  /** The last input acknowledged and the tick it ran at, from which the world runs one input a tick. */
  private ack: { readonly seq: number; readonly tick: number } | null = null;
  /** The world's ticks the player is in combat, until the last exclusive, which it steps with no sprint. */
  private fight: { readonly from: number; readonly until: number } | null = null;
  /** The world's ticks a match's count into a round holds the player still, until the last exclusive. */
  private countdown: { readonly from: number; readonly until: number } | null = null;

  /** timing is the world's: its ticks, and the movement steps each holds; blockersAt is the mobs at a view, which block the player. */
  constructor(
    private g: Geometry,
    timing: Pick<TickTiming, 'tickMs' | 'stepsPerTick'>,
    private p: Params,
    private readonly blockersAt: (view: number) => readonly Blocker[],
  ) {
    this.currentG = g;
    this.stepsPerTick = timing.stepsPerTick;
    this.history = new RingBuffer<TickEntry>(Math.ceil(HISTORY_MS / timing.tickMs));
    this.state = { x: 0, y: 0, z: 0, vx: 0, vy: 0, vz: 0, on_ground: true, hx: 0, hz: 1 };
  }

  /** The solids the world walks the player against from the next step, as a match's prep wall stands or falls; what was predicted before it, the usual reconciliation corrects. */
  setGeometry(g: Geometry): void {
    this.g = g;
  }

  /** A new move speed applies from the next step; what was predicted before it, the usual reconciliation corrects. */
  setParams(p: Params): void {
    this.p = p;
    if (this.current) {
      this.current.p = p;
    }
  }

  /** Every later input replays from server, and no pace or mark waits: a new map or a rejoin starts afresh. */
  reset(server: State): void {
    this.state = server;
    this.history.clear();
    this.current = null;
    this.paces = [];
    this.marks = [];
    this.server = { state: server, seq: -1 };
    this.ack = null;
  }

  /** Sets the pace from the first input past after, reading params then; dropPace takes it back. */
  pace(after: number, params: () => Params): Pace {
    const m = { after, params };
    this.paces.push(m);
    return m;
  }

  /** Takes back a refused buff's pace: one still waiting goes, and one applied gives its ticks and those since the pace it replaced, replayed from the last server state. */
  dropPace(m: Pace): void {
    if (this.paces.includes(m)) {
      this.paces = this.paces.filter((k) => k !== m);
      return;
    }
    const a = this.applied.get(m);
    if (!a) {
      return;
    }
    let since = false;
    for (const e of this.history) {
      const i = e.paces.indexOf(m);
      if (i >= 0) {
        e.paces.splice(i, 1);
        since = true;
      }
      if (since && e.p === a.set) {
        e.p = a.replaced;
      }
    }
    if (this.p === a.set) {
      this.p = a.replaced;
    }
    if (this.server) {
      this.replayFrom(this.server.state, this.server.seq);
    }
  }

  /** A Damage naming the player at tick: the world has them in combat from the next tick until ticks after it, stepping them with no sprint (large-regions.md section 7), so what was predicted since replays as it will run there. */
  fought(tick: number, ticks: number): void {
    const f = this.fight;
    this.fight = { from: f && tick < f.until ? f.from : tick + 1, until: tick + ticks };
    if (this.server) {
      this.replayFrom(this.server.state, this.server.seq);
    }
  }

  /** A rejoin is a new player to the world, out of combat. */
  endFight(): void {
    this.fight = null;
  }

  /** The ticks a match's count into a round holds the player still, as the world sets each input's hold to the count's end at the tick it runs it (pvp.md section 13); what was predicted since replays as it will run there. Null for none. */
  holdFor(ticks: { readonly from: number; readonly until: number } | null): void {
    const c = this.countdown;
    if (c?.from === ticks?.from && c?.until === ticks?.until) {
      return;
    }
    this.countdown = ticks;
    if (this.server) {
      this.replayFrom(this.server.state, this.server.seq);
    }
  }

  /** Starts a skill's move from the first input past after, a break-free's ending the hold first; dropMark takes it back. */
  mark(after: number, start: Mark['start'], breaks = false): Mark {
    const m = { after, start, breaks };
    this.marks.push(m);
    return m;
  }

  /** Takes back a refused skill's move: one still waiting goes, and one started leaves its tick, the ticks since replaying from the last server state. */
  dropMark(m: Mark): void {
    if (this.marks.includes(m)) {
      this.marks = this.marks.filter((k) => k !== m);
      return;
    }
    for (const e of this.history) {
      const i = e.marks.indexOf(m);
      if (i >= 0) {
        e.marks.splice(i, 1);
      }
    }
    if (this.server) {
      this.replayFrom(this.server.state, this.server.seq);
    }
  }

  beginTick(seq: number, input: Input, view: number): void {
    const paced = this.paces.filter((m) => m.after < seq);
    if (paced.length > 0) {
      this.paces = this.paces.filter((m) => m.after >= seq);
      for (const m of paced) {
        const set = m.params();
        this.applied.set(m, { set, replaced: this.p });
        this.p = set;
      }
    }
    const marked = this.marks.filter((m) => m.after < seq);
    this.marks = this.marks.filter((m) => m.after >= seq);
    this.current = {
      seq,
      input,
      view,
      paces: paced,
      marks: marked,
      p: this.p,
      steps: 0,
      state: this.state,
    };
    this.currentG = this.at(this.current);
    this.state = started(this.held(this.state, this.current), marked, this.currentG, this.p);
    this.current.state = this.state;
    this.history.push(this.current);
  }

  subStep(): void {
    const t = this.current;
    if (!t || t.steps >= this.stepsPerTick) {
      return;
    }
    this.state = step(this.state, t.input, this.currentG, this.paceOf(t));
    t.steps++;
    t.state = this.state;
  }

  /** Where the current tick's input leaves the player once its steps have all run, as the world has them when it runs that tick; where they stand before any. */
  tickEnd(): State {
    const t = this.current;
    return t ? this.finish(t, this.state, this.currentG) : this.state;
  }

  /** from run on by the steps tick e has left, with its input and pace, over g. */
  private finish(e: TickEntry, from: State, g: Geometry): State {
    let s = from;
    const p = this.paceOf(e);
    for (let i = e.steps; i < this.stepsPerTick; i++) {
      s = step(s, e.input, g, p);
    }
    return s;
  }

  /** The pace e's steps run at: its own, with no sprint while the world has the player in combat as it runs e, one tick an input on from the last ack. */
  private paceOf(e: Pick<TickEntry, 'seq' | 'p'>): Params {
    const f = this.fight;
    if (!f || !this.ack) {
      return e.p;
    }
    const tick = this.ack.tick + e.seq - this.ack.seq;
    return tick >= f.from && tick < f.until ? fighting(e.p) : e.p;
  }

  /** s as the world holds it as it runs e: still at least till the count into a round ends, one tick an input on from the last ack. */
  private held(s: State, e: Pick<TickEntry, 'seq'>): State {
    const c = this.countdown;
    if (!c || !this.ack) {
      return s;
    }
    const tick = this.ack.tick + e.seq - this.ack.seq;
    const held = (c.until - tick) * this.stepsPerTick;
    return tick >= c.from && held > (s.held ?? 0) ? { ...s, held } : s;
  }

  /** The server tick, fraction and all, that the player drawn f of the way through the last step stands at: its input's tick, the world running one input a tick from the last ack; null before an ack. */
  tickAt(f: number): number | null {
    const t = this.current;
    if (!this.ack || !t) {
      return null;
    }
    return (
      this.ack.tick + t.seq - this.ack.seq - 1 + Math.max(0, t.steps - 1 + f) / this.stepsPerTick
    );
  }

  /** Settles on the world's state after input ackSeq, which ran at tick: on any difference, resets to it and replays the later inputs. */
  reconcile(server: State, ackSeq: number, tick: number): void {
    const entry = this.history.find((e) => e.seq, ackSeq);
    if (!entry) {
      const newest = this.history.last();
      if (newest && ackSeq > newest.seq) {
        const waiting = this.marks.filter((m) => m.after >= ackSeq); // the world started the rest
        this.reset(server);
        this.marks = waiting;
        this.ack = { seq: ackSeq, tick };
        this.resets++;
      }
      return; // older than the history: a stale Delta
    }
    this.ack = { seq: ackSeq, tick };
    // The server has run the whole tick; the client may be part way through it.
    const predicted = this.finish(entry, entry.state, this.at(entry));
    if (!same(predicted, server)) {
      entry.steps = this.stepsPerTick; // the server's state ends the tick, so a part-run one has no steps left
      this.replayFrom(server, ackSeq);
      this.resets++;
    }
    this.history.retain((e) => e.seq > ackSeq);
    this.server = { state: server, seq: ackSeq };
  }

  /** The map with the mobs blocking that the world blocks e against. */
  private at(e: Pick<TickEntry, 'seq' | 'view'>): Geometry {
    const blockers = this.blockersAt(this.seen(e));
    return blockers.length === 0 ? this.g : { ...this.g, blockers };
  }

  /** e's view held within the frames the world keeps at the tick it runs e, as its seen does: one tick an input on from the last ack. */
  private seen(e: Pick<TickEntry, 'seq' | 'view'>): number {
    if (!this.ack) {
      return e.view;
    }
    const tick = this.ack.tick + e.seq - this.ack.seq;
    if (tick <= 0) {
      return 0;
    }
    return Math.min(Math.max(e.view, tick - Math.min(tick, KEPT_FRAMES)), tick - 1);
  }

  private replayFrom(server: State, seq: number): void {
    let s = server;
    for (const e of this.history) {
      if (e.seq <= seq) {
        continue;
      }
      const g = this.at(e);
      const p = this.paceOf(e);
      s = started(this.held(s, e), e.marks, g, e.p);
      for (let i = 0; i < e.steps; i++) {
        s = step(s, e.input, g, p);
      }
      e.state = s;
    }
    this.state = s;
  }
}

/** s with each mark's move started on it, in order, as the world starts none on a body a status holds; a break-free's ends the hold first. */
function started(s: State, marks: readonly Mark[], g: Geometry, p: Params): State {
  return marks.reduce((at, m) => {
    const from = m.breaks ? unheld(at) : at;
    return (from.held ?? 0) > 0 ? from : m.start(from, g, p);
  }, s);
}

function unheld(s: State): State {
  const { held, ...free } = s;
  return held === undefined ? s : free;
}
