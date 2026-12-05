// Mirrors server/internal/shared/sim/sim.go op for op, so testdata/movement replays on both: metres, x east, y up, z north, no trigonometry.
import type { Input } from './input';
import { near } from './solids';
import type { Solids } from './solids';
import { barred, faced, height, steep, top, walled } from './terrain';
import type { Terrain } from './terrain';

/** √½, a diagonal heading's share on each axis, written out so no trigonometry is needed. */
export const DIAGONAL = 0.7071067811865476;

export interface Params {
  readonly dt: number; // one sub-step, 1/60 s
  readonly walk_speed: number; // m/s
  readonly jump_velocity: number; // m/s, upward
  readonly gravity: number; // m/s²
  readonly max_fall_speed: number; // m/s
  readonly radius: number; // the body's cylinder
  readonly height: number;
  readonly step: number; // a solid's top up to this far above the feet is stepped onto
  readonly max_slope: number; // a rise per metre; a cell rising more is steep
  readonly snap: number; // the most the ground may fall away under a walking body before it falls
  /** How walking out of combat breaks into a sprint; absent never sprints, as in combat. */
  readonly sprint?: Sprint;
  /** How a jump pressed in the air beats wings, out of combat; absent never flies, as in combat. */
  readonly flight?: Flight;
  /** How a body out of combat grabs and climbs a climbable surface; absent never climbs, as in combat. */
  readonly climb?: Climb;
}

/** Pushing into a climbable surface whose top is more than above over the feet for grab seconds grabs on; up, down and along go at speed, and at the top the body pulls up over mantle seconds (climbing.md section 5). */
export interface Climb {
  readonly grab: number; // s of pushing into it
  readonly speed: number; // m/s up, down and along
  readonly above: number; // m: only a top this far over the feet is climbed
  readonly mantle: number; // s to pull up onto a top
}

/** A body's hold on a climb: kind is the surface climbed, 1 a box and 2 a cylinder, with index its solid; push counts the sub-steps pushing into a climbable surface before the grab; mantle is the sub-steps left of the pull up, whose way in is (nx, nz). Each is absent when zero, as the server leaves it out. */
export interface Cling {
  readonly kind?: number;
  readonly index?: number;
  readonly push?: number;
  readonly mantle?: number;
  readonly nx?: number;
  readonly nz?: number;
}

/** Beats wingbeats from leaving a surface to landing, each lifting the body to beat m/s; the feet never rise more than ceiling over the surface left; a flier falls no faster than sink; ground open or more below a jump's feet opens the wings by themselves; an attack pressed in flight dives at plunge (flight.md section 4). */
export interface Flight {
  readonly beats: number;
  readonly beat: number; // m/s upward
  readonly ceiling: number; // m over the surface the body left
  readonly sink: number; // m/s, the fastest a flier falls
  readonly open: number; // m of ground below a jump's feet that opens the wings
  readonly plunge: number; // m/s downward
}

/** After after seconds of walking out of combat, the walk runs speed times as fast (large-regions.md section 7). */
export interface Sprint {
  readonly after: number; // s
  readonly speed: number; // × the walk speed
}

/** p as a body in combat moves, as Go's Params.Fighting: it never sprints, flies or climbs. */
export function fighting(p: Params): Params {
  const { sprint, flight, climb, ...rest } = p;
  return sprint || flight || climb ? rest : p;
}

/** p with no wings and no climb, as a match and a place below step a player (flight.md section 5, climbing.md section 6). */
export function unwinged(p: Params): Params {
  const { flight, climb, ...rest } = p;
  return flight || climb ? rest : p;
}

/** How many sub-steps of walking break into a sprint, 0 for none, as Go's SprintSteps. */
export function sprintSteps(p: Params): number {
  return p.sprint && p.sprint.after > 0 ? Math.round(p.sprint.after / p.dt) : 0;
}

/** s with its sprint's count ended, as an attack or a skill pressed ends it. */
export function endSprint(s: State): State {
  const { sprint, ...rest } = s;
  return sprint ? rest : s;
}

/** s letting go of a climb, as an attack or a skill pressed does: it falls as from a jump. */
export function endClimb(s: State): State {
  return s.climb ? omit(s, 'climb') : s;
}

/** s with its flight ended, as a skill pressed ends it: it falls the rest of the way, the ground below no longer opening the wings by themselves, and the beats it spent stay spent. */
export function endFlight(s: State): State {
  return s.flying || s.jumped ? omit(s, 'flying', 'jumped') : s;
}

/** s without the optional fields named, which the server leaves out when zero. */
function omit(s: State, ...names: (keyof State)[]): State {
  const rest: Partial<Record<keyof State, unknown>> = { ...s };
  for (const name of names) {
    delete rest[name];
  }
  return rest as unknown as State;
}

/** s diving straight down at the plunge's speed from a flight, as an attack pressed in flight starts it; s as it was when it isn't flying or p has no flight. */
export function plunge(s: State, p: Params): State {
  if (!s.flying || !p.flight || p.flight.plunge <= 0) {
    return s;
  }
  return { ...omit(s, 'flying', 'move'), plunging: true, vy: -p.flight.plunge };
}

/** 1 plus a move speed, rounded to thousandths as Go's SpeedFactor rounds it, so both multiply by the same number. */
export function speedFactor(moveSpeed: number): number {
  return Math.round((1 + moveSpeed) * 1000) / 1000;
}

/** p played f times as fast, as the server's Params.Faster: speeds by f and gravity by f², so a jump takes 1/f of the time. */
export function faster(p: Params, f: number): Params {
  if (f === 1) {
    return p;
  }
  return {
    ...p,
    walk_speed: p.walk_speed * f,
    jump_velocity: p.jump_velocity * f,
    max_fall_speed: p.max_fall_speed * f,
    gravity: p.gravity * (f * f),
    ...(p.climb && {
      climb: {
        ...p.climb,
        speed: p.climb.speed * f,
        grab: p.climb.grab / f,
        mantle: p.climb.mantle / f,
      },
    }),
    ...(p.flight && {
      flight: {
        ...p.flight,
        beat: p.flight.beat * f,
        sink: p.flight.sink * f,
        plunge: p.flight.plunge * f,
      },
    }),
  };
}

/** An upright box up to top, centred at (x, z), half_w along the unit axis (ux, uz) and half_d across it; axis-aligned is (1, 0). */
export interface Box {
  readonly x: number;
  readonly z: number;
  readonly half_w: number;
  readonly half_d: number;
  readonly ux: number;
  readonly uz: number;
  readonly top: number;
  /** A player climbs it, out of combat; absent when not. */
  readonly climb?: boolean;
  /** A house's: the height its walls end at, over which a gable rises to top along the long side; absent for a flat top. */
  readonly roof?: boolean;
  readonly eaves?: number;
}

/** An upright cylinder up to top. */
export interface Cylinder {
  readonly x: number;
  readonly z: number;
  readonly radius: number;
  readonly top: number;
  /** A player climbs it, out of combat; absent when not. */
  readonly climb?: boolean;
}

/** A mob's circle from bottom to top: a body overlapping it may not move its centre closer. */
export interface Blocker {
  readonly x: number;
  readonly z: number;
  readonly radius: number;
  readonly bottom: number;
  readonly top: number;
}

/** A map's ground and solids, size_x by size_z metres with walls at the edges, and the mobs the caller sets per step. */
export interface Geometry {
  readonly size_x: number;
  readonly size_z: number;
  readonly terrain: Terrain;
  readonly boxes: readonly Box[];
  readonly cylinders: readonly Cylinder[];
  readonly blockers?: readonly Blocker[];
  /** Its boxes and cylinders bucketed, set by indexed; without them every query scans every one. */
  readonly buckets?: Solids;
}

/** A body's movement state, (x, y, z) at the centre of its feet, y up, facing the unit heading (hx, hz). */
export interface State {
  readonly x: number;
  readonly y: number;
  readonly z: number;
  readonly vx: number;
  readonly vy: number;
  readonly vz: number;
  readonly on_ground: boolean;
  readonly hx: number;
  readonly hz: number;
  /** A skill's dash or leap under way; absent when none, as the server leaves it out. */
  readonly move?: Move;
  /** Sub-steps left of a status holding the body: no keys, no jump, no skill's move, gravity still running; absent when none. */
  readonly held?: number;
  /** A status slowing the walk; absent when none. */
  readonly slow?: Slow;
  /** Sub-steps walked toward a sprint, held at sprintSteps once there: from the next, it sprints; absent when none. */
  readonly sprint?: number;
  /** The mode it last stepped in: walk mode, absent in sprint mode. */
  readonly walk?: boolean;
  /** The wings are open: it sinks no faster than the flight's sink and moves at the sprint's speed; absent when none. */
  readonly flying?: boolean;
  /** Wingbeats spent since it left a surface; absent when none. */
  readonly beats?: number;
  /** The height its feet may not rise past in flight: the surface it left plus the flight's ceiling; absent before it has left one. */
  readonly ceiling?: number;
  /** It left the surface by a jump, so ground far below opens the wings by themselves. */
  readonly jumped?: boolean;
  /** The jump key at the last sub-step, so a press is told from a hold. */
  readonly pressed?: boolean;
  /** Diving at the plunge's speed, whatever keys are held, until it lands. */
  readonly plunging?: boolean;
  /** Its hold on a climb, or the count toward one; absent when none. */
  readonly climb?: Cling;
}

/** A status slowing the walk: factor × the walk speed for left more sub-steps; a skill's move keeps its speed. */
export interface Slow {
  readonly left: number;
  readonly factor: number;
}

const NO_KEYS: Input = { left: false, right: false, up: false, down: false, jump: false };

/** A skill's dash or leap under way: (vx, vz) replaces the walk for left more sub-steps. With stop it ends at a mob's body; with through it passes mobs, and if it runs out inside one it ends at (clear_x, clear_z), the farthest point it reached that no mob's body held. Those three are absent otherwise, as the server leaves them out. */
export interface Move {
  readonly vx: number;
  readonly vz: number;
  readonly left: number;
  readonly stop: boolean;
  readonly through?: boolean;
  readonly clear_x?: number;
  readonly clear_z?: number;
}

/** How a dash or leap meets mobs' bodies, as the server's Mobs: stopped by one along the way it pushes, sliding along it; ended at the first it meets; or passing through them, to end clear of every body. */
export type Mobs = 'slide' | 'stop' | 'through';

/** A skill's move: along the unit (x, z) for length metres. */
export interface Way {
  readonly x: number;
  readonly z: number;
  readonly length: number;
}

/** Starts a skill's dash along w over n sub-steps, meeting mobs as m says, as the server's Dash; a leap also hops, so as to land on flat ground as it ends. */
export function dash(s: State, w: Way, n: number, m: Mobs, leap: boolean, p: Params): State {
  if (n < 1) {
    return s;
  }
  const speed = w.length / (n * p.dt);
  const move: Move = {
    vx: w.x * speed,
    vz: w.z * speed,
    left: n,
    stop: m === 'stop',
    ...(m === 'through' && { through: true, clear_x: s.x, clear_z: s.z }),
  };
  return leap
    ? { ...s, move, vy: (p.gravity * p.dt * (n + 1)) / 2, on_ground: false }
    : { ...s, move };
}

/** How far apart a blink tests its way. */
const BLINK_STEP = 0.25;

/** Moves s at once along w, as far as it can, as the server's Blink: tested every BLINK_STEP, it stops short of a solid, an uphill steep cell or the map's edge, passes through mobs, and ends at the farthest point tested that no mob's body holds. */
export function blink(s: State, w: Way, g: Geometry, p: Params): State {
  const walls: Geometry = { ...g, blockers: [] };
  let at = s;
  let end = s;
  for (let gone = 0; gone < w.length;) {
    let d = w.length - gone;
    if (d > BLINK_STEP) {
      d = BLINK_STEP;
    }
    let next = at;
    const dx = w.x * d;
    if (dx !== 0) {
      if (slide(next, dx, false, walls, p)[0] !== dx) {
        break;
      }
      next = { ...next, x: next.x + dx };
    }
    const dz = w.z * d;
    if (dz !== 0) {
      if (slide(next, dz, true, walls, p)[0] !== dz) {
        break;
      }
      next = { ...next, z: next.z + dz };
    }
    at = next;
    gone = gone + d;
    if (!inMob(at, g, p)) {
      end = at;
    }
  }
  return end;
}

/** Whether a mob's body holds s's. */
function inMob(s: State, g: Geometry, p: Params): boolean {
  for (const b of g.blockers ?? []) {
    if (s.y < b.top && s.y + p.height > b.bottom) {
      const dx = s.x - b.x;
      const dz = s.z - b.z;
      const r = b.radius + p.radius;
      if (dx * dx + dz * dz < r * r) {
        return true;
      }
    }
  }
  return false;
}

/** Advances s by one sub-step in the server's order. */
export function step(s: State, pressed: Input, g: Geometry, p: Params): State {
  const flight = p.flight && p.flight.beats > 0 ? p.flight : undefined;
  const {
    sprint: walked = 0,
    walk: wasWalk,
    flying: wasFlying,
    beats: spent = 0,
    ceiling: capped = 0,
    jumped: leapt = false,
    pressed: wasPressed = false,
    plunging: wasPlunging,
    ...uncounted
  } = s;
  const held = (s.held ?? 0) > 0; // held where it is, its heading kept, a skill's move ended
  let flying = wasFlying === true && !held && flight !== undefined;
  let plunging = wasPlunging === true && !held && flight !== undefined;
  // a dive's keys move nothing, but a held jump key is still a held key
  const input = held
    ? NO_KEYS
    : plunging
      ? { ...pressed, left: false, right: false, up: false, down: false }
      : pressed;
  const walk = pressed.walk === true; // a hold keeps the mode
  const climbs = p.climb !== undefined && p.climb.speed > 0;
  if (s.climb?.kind && (held || !climbs)) {
    s = omit(s, 'climb'); // held or in combat: it lets go and falls
  }
  if (s.climb?.kind) {
    return climbing(s, input, walk, g, p);
  }
  let x = keys(input.right, input.left);
  let z = keys(input.up, input.down);
  if (x !== 0 && z !== 0) {
    x = x * DIAGONAL;
    z = z * DIAGONAL;
  }
  let { hx, hz, vy, on_ground: onGround } = s;
  if (x !== 0 || z !== 0) {
    hx = x;
    hz = z;
  }
  const moving = !held && (s.move?.left ?? 0) > 0;
  const walks = (x !== 0 || z !== 0) && !moving;
  const sprintAt = sprintSteps(p);
  let beats = spent;
  let ceiling = capped;
  let jumped = leapt;
  const sprinting = walks && sprintAt > 0 && walked >= sprintAt && !walk;
  // standing, a skill's move, a hold, a fight or walk mode ends the count; a jump keeps it; back to sprint mode while walking, it sprints from the next sub-step
  const count =
    !walks || sprintAt === 0 || walk
      ? 0
      : wasWalk
        ? sprintAt
        : walked < sprintAt
          ? walked + 1
          : walked;
  if (flight && !onGround) {
    if (ceiling === 0) {
      ceiling = s.y + flight.ceiling; // in the air with no surface left on record, as after a leap or a knock
    }
    if (!plunging) {
      // a press, not a hold, while rising slower than a beat lifts
      if (input.jump && !wasPressed && beats < flight.beats && vy < flight.beat) {
        vy = flight.beat;
        beats = beats + 1;
        flying = true;
      }
      // a jump off a high place opens the wings by themselves
      if (jumped && !flying && s.y - ground(s.x, s.z, s.y + p.step, g) >= flight.open) {
        flying = true;
      }
    }
  }
  let speed = flying
    ? p.walk_speed * Math.max(p.sprint?.speed ?? 0, 1) // from the moment the wings open, at the sprint's speed
    : sprinting
      ? p.walk_speed * p.sprint!.speed
      : p.walk_speed;
  if ((s.slow?.left ?? 0) > 0) {
    speed = speed * s.slow!.factor;
  }
  // a skill's move replaces the walk
  const vx = moving ? s.move!.vx : x * speed;
  const vz = moving ? s.move!.vz : z * speed;

  if (onGround && input.jump) {
    vy = p.jump_velocity;
    onGround = false;
    if (flight) {
      jumped = true;
      beats = 0;
      ceiling = s.y + flight.ceiling;
    }
  }

  if (plunging) {
    vy = -flight!.plunge; // gravity and the fall's clamp don't touch a dive
  } else if (flying && vy < -flight!.sink) {
    vy = Math.min(vy + p.gravity * p.dt, -flight!.sink); // a fall faster than the sink slows toward it, never past it
  } else if (flying) {
    vy = Math.max(vy - p.gravity * p.dt, -flight!.sink);
  } else {
    vy -= p.gravity * p.dt;
    if (vy < -p.max_fall_speed) {
      vy = -p.max_fall_speed;
    }
  }

  let at: State = { ...uncounted, vx, vy, vz, on_ground: onGround, hx, hz };
  let intoSteep = false; // moved into a cell steep along the way it moved
  let cut = true; // every key's move was cut short
  let cylinder = -1; // the cylinder that cut one
  let atMob = false; // whether a mob's body cut a move short
  // what the body slides against: no mobs for a move passing through them
  const solids: Geometry = moving && s.move!.through ? { ...g, blockers: [] } : g;
  const dx = at.vx * p.dt;
  const dz = at.vz * p.dt;
  if (dx !== 0) {
    const [moved, into, by, mob] = slide(at, dx, false, solids, p);
    at = { ...at, x: at.x + moved, vx: moved !== dx ? 0 : at.vx };
    intoSteep = into;
    atMob = mob;
    if (moved === dx) {
      cut = false;
    } else if (cylinder < 0) {
      cylinder = by;
    }
  }
  if (dz !== 0) {
    const [moved, into, by, mob] = slide(at, dz, true, solids, p);
    at = { ...at, z: at.z + moved, vz: moved !== dz ? 0 : at.vz };
    intoSteep = intoSteep || into;
    atMob = atMob || mob;
    if (moved === dz) {
      cut = false;
    } else if (cylinder < 0) {
      cylinder = by;
    }
  }
  if (cut && cylinder >= 0) {
    const [rounded, into] = round(at, g.cylinders[cylinder]!, dx, dz, solids, p);
    at = rounded;
    intoSteep = intoSteep || into;
  }

  const walking = at.on_ground;
  const from = at.y;
  let y = at.y + at.vy * p.dt;
  vy = at.vy;
  if (flying && y > ceiling) {
    y = ceiling; // the feet never rise past the surface left plus the ceiling
    vy = 0;
  }
  const under = ground(at.x, at.z, from + p.step, g);
  if (y <= under && vy <= 0) {
    y = under; // lands, or keeps walking up a slope
    vy = 0;
    onGround = true;
  } else if (y < under) {
    y = under; // rising past a lip: lifted onto it, still rising
    onGround = false;
  } else if (walking && !intoSteep && y - under <= p.snap) {
    y = under; // walks down a slope instead of hopping, but falls off a cliff
    vy = 0;
    onGround = true;
  } else {
    onGround = false;
  }
  if (onGround) {
    flying = false; // landing folds the wings and gives the beats back
    plunging = false;
    jumped = false;
    beats = 0;
    ceiling = 0;
  }
  const { move, held: heldFor, slow, ...body } = at;
  let next: State = {
    ...body,
    y,
    vy,
    on_ground: onGround,
    ...(flying && { flying }),
    ...(plunging && { plunging }),
    ...(jumped && { jumped }),
    ...(beats > 0 && { beats }),
    ...(ceiling !== 0 && { ceiling }),
    ...((flight !== undefined || climbs) && input.jump && { pressed: true }),
    ...(count > 0 && { sprint: count }),
    ...(walk && { walk }),
  };
  next = s.climb ? { ...next, climb: s.climb } : omit(next, 'climb'); // what the top of the step left of its hold
  if (!climbs) {
    next = endClimb(next);
  } else if (moving) {
    next = pushing(next, 0); // a skill's move runs its course
  } else {
    next = grabbing(next, x, z, g, p);
  }
  if (moving && move) {
    const inside = move.through === true && inMob(next, g, p);
    const kept = move.through && !inside ? { ...move, clear_x: next.x, clear_z: next.z } : move;
    const left = move.left - 1;
    if (left > 0 && !(move.stop && atMob)) {
      next = { ...next, move: { ...kept, left } };
    } else if (inside) {
      next = { ...next, x: move.clear_x!, z: move.clear_z! }; // run out inside a mob: back to the farthest point clear of them, as a blink ends
    }
  } else if (move && !held) {
    next = { ...next, move };
  }
  if (heldFor !== undefined && heldFor > 1) {
    next = { ...next, held: heldFor - 1 };
  }
  if (slow && slow.left > 1) {
    next = { ...next, slow: { ...slow, left: slow.left - 1 } };
  }
  return next;
}

/** s with its climb's push count at n, the rest of its climb as it was; absent when all zero. */
function pushing(s: State, n: number): State {
  const rest = { ...s.climb };
  if (n > 0) {
    rest.push = n;
  } else {
    delete rest.push;
  }
  const kept = rest;
  return Object.keys(kept).length > 0 ? { ...s, climb: kept } : omit(s, 'climb');
}

/** c with each zero field left out, as the server leaves them out. */
function cling(c: Cling): Cling {
  return Object.fromEntries(Object.entries(c).filter(([, v]) => v !== 0));
}

/** How many sub-steps seconds take, at least one, as Go's climbSteps. */
function climbSteps(seconds: number, p: Params): number {
  return Math.max(1, Math.round(seconds / p.dt));
}

/** How far in a pull up ends, as Go's mantleInset. */
const MANTLE_INSET = 0.6;
/** The share of the keys' push that counts as into a surface. */
const PRESSES_INTO = 0.5;
/** How near the contact distance a body is taken to touch. */
const TOUCHES = 1e-6;
/** Sub-steps of a push off the wall, 0.2 s. */
const PUSH_OFF_STEPS = 12;

interface Surface {
  readonly qx: number;
  readonly qz: number;
  readonly nx: number;
  readonly nz: number;
  readonly gap: number;
  readonly inset: number;
  readonly top: number;
  readonly ok: boolean;
}

/** Where (x, z) lies against solid idx of kind (1 a box, 2 a cylinder): the nearest point of its footprint, the unit way out from it, how far off, how far in a pull up ends, and its top; ok is false for a point inside the footprint or on its edge. As Go's surface. */
function surface(g: Geometry, kind: number, idx: number, x: number, z: number): Surface {
  const none: Surface = { qx: 0, qz: 0, nx: 0, nz: 0, gap: 0, inset: 0, top: 0, ok: false };
  if (kind === 2) {
    const c = g.cylinders[idx]!;
    const inset = Math.min(MANTLE_INSET, c.radius);
    const dx = x - c.x;
    const dz = z - c.z;
    const d = Math.sqrt(dx * dx + dz * dz);
    if (d <= c.radius) {
      return { ...none, inset, top: c.top };
    }
    const nx = dx / d;
    const nz = dz / d;
    return {
      qx: c.x + nx * c.radius,
      qz: c.z + nz * c.radius,
      nx,
      nz,
      gap: d - c.radius,
      inset,
      top: c.top,
      ok: true,
    };
  }
  const b = g.boxes[idx]!;
  const dx = x - b.x;
  const dz = z - b.z;
  const u = dx * b.ux + dz * b.uz;
  const v = dz * b.ux - dx * b.uz;
  const qu = Math.max(-b.half_w, Math.min(u, b.half_w));
  const qv = Math.max(-b.half_d, Math.min(v, b.half_d));
  const gu = u - qu;
  const gv = v - qv;
  const d = Math.sqrt(gu * gu + gv * gv);
  if (d === 0) {
    return { ...none, inset: Math.min(MANTLE_INSET, b.half_w, b.half_d), top: b.top };
  }
  const nu = gu / d;
  const nv = gv / d;
  const nx = nu * b.ux - nv * b.uz;
  const nz = nu * b.uz + nv * b.ux;
  return {
    qx: b.x + qu * b.ux - qv * b.uz,
    qz: b.z + qu * b.uz + qv * b.ux,
    nx,
    nz,
    gap: d,
    inset: boxInset(b, nx, nz),
    top: b.top,
    ok: true,
  };
}

/** The climbable solid s touches whose top is more than above over its feet, the nearest to its contact distance. As Go's clingTo. */
function clingTo(s: State, g: Geometry, p: Params): [number, number] | null {
  const r = p.radius + TOUCHES;
  let best = Infinity;
  let found: [number, number] | null = null;
  const consider = (kind: number, i: number, top: number) => {
    if (top <= s.y + p.climb!.above) {
      return;
    }
    const f = surface(g, kind, i, s.x, s.z);
    if (f.ok) {
      const off = Math.abs(f.gap - p.radius);
      if (off <= TOUCHES && off < best) {
        best = off;
        found = [kind, i];
      }
    }
  };
  for (const i of near(g, false, s.x - r, s.z - r, s.x + r, s.z + r)) {
    const b = g.boxes[i]!;
    if (b.climb) {
      consider(1, i, b.top);
    }
  }
  for (const i of near(g, true, s.x - r, s.z - r, s.x + r, s.z + r)) {
    const c = g.cylinders[i]!;
    if (c.climb) {
      consider(2, i, c.top);
    }
  }
  return found;
}

/** Counts a sub-step of pushing (x, z) into a climbable surface s touches, and grabs on at the count; any other sub-step ends the count. As Go's grabbing. */
function grabbing(s: State, x: number, z: number, g: Geometry, p: Params): State {
  const hit = clingTo(s, g, p);
  if (hit) {
    const [kind, idx] = hit;
    const f = surface(g, kind, idx, s.x, s.z);
    if (f.ok && -(x * f.nx + z * f.nz) > PRESSES_INTO) {
      const push = (s.climb?.push ?? 0) + 1;
      if (push >= climbSteps(p.climb!.grab, p)) {
        const held = omit(s, 'move', 'sprint', 'flying', 'plunging', 'jumped', 'beats', 'ceiling');
        return {
          ...held,
          climb: { kind, ...(idx !== 0 && { index: idx }) },
          x: f.qx + f.nx * p.radius,
          z: f.qz + f.nz * p.radius,
          vx: 0,
          vy: 0,
          vz: 0,
          on_ground: false,
        };
      }
      return pushing(s, push);
    }
  } else {
    const face = facing(s, x, z, g, p);
    if (face && -(x * face[0] + z * face[1]) > PRESSES_INTO) {
      const push = (s.climb?.push ?? 0) + 1;
      if (push >= climbSteps(p.climb!.grab, p)) {
        const held = omit(s, 'move', 'sprint', 'flying', 'plunging', 'jumped', 'beats', 'ceiling');
        return {
          ...held,
          climb: cling({ kind: 3, nx: face[0], nz: face[1] }),
          vx: 0,
          vy: 0,
          vz: 0,
          on_ground: false,
        };
      }
      return pushing(s, push);
    }
  }
  return pushing(s, 0);
}

/** Whether the box's footprint holds (x, z), its edges included. */
function holds(b: Box, x: number, z: number): boolean {
  const dx = x - b.x;
  const dz = z - b.z;
  return Math.abs(dx * b.ux + dz * b.uz) <= b.half_w && Math.abs(dz * b.ux - dx * b.uz) <= b.half_d;
}

/** The height of the box's top over (x, z): top for a flat box, and for a house the gable rising from the eaves at its long sides to the ridge along its middle. As Go's roofAt. */
function roofAt(b: Box, x: number, z: number): number {
  if (!b.roof) {
    return b.top;
  }
  const dx = x - b.x;
  const dz = z - b.z;
  const u = dx * b.ux + dz * b.uz;
  const v = dz * b.ux - dx * b.uz;
  let across = Math.abs(v) / b.half_d;
  if (b.half_w < b.half_d) {
    across = Math.abs(u) / b.half_w;
  }
  across = Math.min(across, 1);
  const eaves = b.eaves ?? 0;
  return eaves + (b.top - eaves) * (1 - across);
}

/** How steep the gable is: a rise per metre from the eaves to the ridge across the short half. */
function roofSlope(b: Box): number {
  return (b.top - (b.eaves ?? 0)) / Math.min(b.half_w, b.half_d);
}

/** Whether the box is higher than y where a body at (x, z) meets it: its top over the nearest point of its footprint, so a roof's low edge lets a body above the eaves over it. As Go's holdsAbove. */
function holdsAbove(b: Box, x: number, z: number, y: number): boolean {
  if (!b.roof) {
    return b.top > y;
  }
  const dx = x - b.x;
  const dz = z - b.z;
  const u = dx * b.ux + dz * b.uz;
  const v = dz * b.ux - dx * b.uz;
  const qu = Math.max(-b.half_w, Math.min(u, b.half_w));
  const qv = Math.max(-b.half_d, Math.min(v, b.half_d));
  return roofAt(b, b.x + qu * b.ux - qv * b.uz, b.z + qu * b.uz + qv * b.ux) > y;
}

/** How far in a pull up onto box b comes out from its edge where the way out is (nx, nz): onto a house's ridge, across the short half from a long side, else 0.6 m, or the middle of a small top. As Go's boxInset. */
function boxInset(b: Box, nx: number, nz: number): number {
  if (!b.roof) {
    return Math.min(MANTLE_INSET, b.half_w, b.half_d);
  }
  let ax = b.ux;
  let az = b.uz;
  let across = b.half_d;
  if (b.half_w < b.half_d) {
    ax = -b.uz;
    az = b.ux;
    across = b.half_w;
  }
  if (Math.abs(nx * ax + nz * az) < PRESSES_INTO) {
    return across;
  }
  return Math.min(MANTLE_INSET, b.half_w, b.half_d);
}

/** How far in the pull up c is making goes. As Go's mantleIn. */
function mantleIn(g: Geometry, c: Cling): number {
  if (c.kind === 2) {
    return Math.min(MANTLE_INSET, g.cylinders[c.index ?? 0]!.radius);
  }
  return c.kind === 1 ? boxInset(g.boxes[c.index ?? 0]!, c.nx ?? 0, c.nz ?? 0) : 0;
}

/** The height of the surface c holds where (x, z) is: a house's roof there, else the solid's top. As Go's topAt. */
function topAt(g: Geometry, c: Cling, x: number, z: number): number {
  if (c.kind === 2) {
    return g.cylinders[c.index ?? 0]!.top;
  }
  return c.kind === 1 ? roofAt(g.boxes[c.index ?? 0]!, x, z) : 0;
}

/** Whether a body of s's feet may stand at (x, z) on the wall c: as a move of the walk would, clear of every other solid and mob, not into a wall cell, and not onto a cliff's face from outside one. As Go's fits. */
function fits(s: State, x: number, z: number, c: Cling, g: Geometry, p: Params): boolean {
  if (
    (walled(g.terrain, x, z) && !walled(g.terrain, s.x, s.z)) ||
    (barred(g.terrain, x, z) && !barred(g.terrain, s.x, s.z))
  ) {
    return false;
  }
  return fitsAt(x, z, s.y, c, g, p);
}

/** Whether a body with feet at y stands at (x, z) overlapping no solid but the one c holds, whose top is over a step above y, and no mob. As Go's fitsAt. */
function fitsAt(x: number, z: number, y: number, c: Cling, g: Geometry, p: Params): boolean {
  if (walled(g.terrain, x, z)) {
    return false; // deep water, the ring and a cave's rock are walls at any height: no climb ends in one
  }
  const r = p.radius - TOUCHES;
  const x0 = x - p.radius;
  const z0 = z - p.radius;
  const x1 = x + p.radius;
  const z1 = z + p.radius;
  for (const i of near(g, false, x0, z0, x1, z1)) {
    if (g.boxes[i]!.top > y + p.step && !(c.kind === 1 && (c.index ?? 0) === i)) {
      const f = surface(g, 1, i, x, z);
      if (!f.ok || f.gap < r) {
        return false;
      }
    }
  }
  for (const i of near(g, true, x0, z0, x1, z1)) {
    if (g.cylinders[i]!.top > y + p.step && !(c.kind === 2 && (c.index ?? 0) === i)) {
      const f = surface(g, 2, i, x, z);
      if (!f.ok || f.gap < r) {
        return false;
      }
    }
  }
  for (const b of g.blockers ?? []) {
    if (y < b.top && y + p.height > b.bottom) {
      const dx = x - b.x;
      const dz = z - b.z;
      const reach = b.radius + r;
      if (dx * dx + dz * dz < reach * reach) {
        return false;
      }
    }
  }
  return true;
}

/** A face's search step along the way, and the most steps. As Go's faceReach and faceSteps. */
const FACE_REACH = 0.25;
const FACE_STEPS = 36;
const FACE_MORE = 12;
/** The step between the points that follow a face's slope. */
const SLOPE_STEP = 0.05;
/** How far past a body's centre a face's cell is looked for. */
const FACE_PROBE = 0.15;

/** The way downhill where the ground first rises on the way from (x, z) toward (ux, uz), from the rise a half cell either side; null when it doesn't rise within FACE_STEPS. As Go's faceNormal. */
function faceNormal(
  g: Geometry,
  x: number,
  z: number,
  ux: number,
  uz: number,
): [number, number] | null {
  const h = g.terrain.cell * 0.5;
  for (let i = 0; i < FACE_STEPS; i++) {
    const d = i * FACE_REACH;
    const px = x + ux * d;
    const pz = z + uz * d;
    const gx = height(g.terrain, px + h, pz) - height(g.terrain, px - h, pz);
    const gz = height(g.terrain, px, pz + h) - height(g.terrain, px, pz - h);
    const m = Math.sqrt(gx * gx + gz * gz);
    if (m >= 1e-9) {
      return [-gx / m, -gz / m];
    }
  }
  return null;
}

/** Whether (x, z) is in a face's cell and no wall's. */
function climbable(g: Geometry, x: number, z: number): boolean {
  return faced(g.terrain, x, z) && !walled(g.terrain, x, z);
}

/** Where a pull up from (x, z) up the face with way downhill (nx, nz) comes out: the way to go and the ground where it ends 0.6 m in from the face's edge, null when the face runs on past FACE_STEPS; room is whether the body's footprint there is clear of every barred cell, the end moving in up to FACE_MORE steps until it is. As Go's faceTop. */
function faceTop(
  g: Geometry,
  x: number,
  z: number,
  nx: number,
  nz: number,
  r: number,
): { dx: number; dz: number; top: number; room: boolean } | null {
  for (let i = 1; i <= FACE_STEPS; i++) {
    const d = i * FACE_REACH;
    if (barred(g.terrain, x - nx * d, z - nz * d)) {
      continue;
    }
    for (let j = 0; j <= FACE_MORE; j++) {
      const e = d + MANTLE_INSET + j * FACE_REACH;
      const dx = -(nx * e);
      const dz = -(nz * e);
      if (clearFootprint(g, x + dx, z + dz, r)) {
        return { dx, dz, top: height(g.terrain, x + dx, z + dz), room: true };
      }
    }
    const dx = -(nx * (d + MANTLE_INSET));
    const dz = -(nz * (d + MANTLE_INSET));
    return { dx, dz, top: height(g.terrain, x + dx, z + dz), room: false };
  }
  return null;
}

/** Whether no barred cell lies under a body of radius r at (x, z): its middle and eight points round its edge. As Go's clearFootprint. */
function clearFootprint(g: Geometry, x: number, z: number, r: number): boolean {
  const d = r * DIAGONAL;
  for (const [ox, oz] of [
    [0, 0],
    [r, 0],
    [-r, 0],
    [0, r],
    [0, -r],
    [d, d],
    [d, -d],
    [-d, d],
    [-d, -d],
  ] as const) {
    if (barred(g.terrain, x + ox, z + oz)) {
      return false;
    }
  }
  return true;
}

/** The way downhill of the face a body at s pushing (x, z) walks into: its cell just ahead, the body outside every barred cell, and its top more than above over the feet. As Go's facing. */
function facing(s: State, x: number, z: number, g: Geometry, p: Params): [number, number] | null {
  if ((x === 0 && z === 0) || barred(g.terrain, s.x, s.z)) {
    return null;
  }
  const qx = s.x + x * FACE_PROBE;
  const qz = s.z + z * FACE_PROBE;
  if (!climbable(g, qx, qz)) {
    return null;
  }
  const n = faceNormal(g, qx, qz, x, z);
  if (!n) {
    return null;
  }
  const f = faceTop(g, s.x, s.z, n[0], n[1], p.radius);
  return f && f.top > s.y + p.climb!.above ? n : null;
}

/** Where the ground along the way uphill from (x, z) reaches height y, no more than most away: the body follows a sloped face, at the pace the climb allows; (x, z) itself if it already stands there. As Go's slopePoint. */
function slopePoint(
  g: Geometry,
  x: number,
  z: number,
  nx: number,
  nz: number,
  y: number,
  most: number,
): [number, number] {
  const h = height(g.terrain, x, z);
  const dir = h > y ? -1 : 1; // uphill along -n, or downhill
  let prev = h;
  for (let t = SLOPE_STEP; ; t = t + SLOPE_STEP) {
    const at = Math.min(t, most);
    const px = x - nx * dir * at;
    const pz = z - nz * dir * at;
    const cur = height(g.terrain, px, pz);
    if ((dir > 0 && cur >= y) || (dir < 0 && cur <= y)) {
      if (cur === prev) {
        return [px, pz];
      }
      const back = Math.max(
        0,
        Math.min(at - SLOPE_STEP + SLOPE_STEP * ((y - prev) / (cur - prev)), most),
      );
      return [x - nx * dir * back, z - nz * dir * back];
    }
    if (at === most) {
      return [px, pz];
    }
    prev = cur;
  }
}

/** Whether a climber on a face may hang at (x, z): not in a wall's cell, and clear of every solid and mob. As Go's fitsFace. */
function fitsFace(s: State, x: number, z: number, c: Cling, g: Geometry, p: Params): boolean {
  return !walled(g.terrain, x, z) && fitsAt(x, z, s.y, c, g, p);
}

/** How near under the top a climber's feet may be and count as there. As Go's arrived. */
const ARRIVED = 0.05;

/** Ends a climb the body's cell no longer holds: a body whose feet reached the ground the face comes out on is pulled up first, so a climb that reaches the top always ends in the pull up whatever the pace; one that hasn't lets go. As Go's letGo. */
function letGo(s: State, c: Cling, g: Geometry, p: Params): State {
  const f = faceTop(g, s.x, s.z, c.nx ?? 0, c.nz ?? 0, p.radius);
  if (
    f &&
    f.room &&
    Math.abs(f.top - s.y) <= ARRIVED &&
    fitsAt(s.x + f.dx, s.z + f.dz, f.top, c, g, p)
  ) {
    return {
      ...s,
      y: f.top,
      climb: cling({ ...c, mantle: climbSteps(p.climb!.mantle, p), nx: f.dx, nz: f.dz }),
    };
  }
  return omit(s, 'climb');
}

/** One sub-step on a cliff's face, as Go's climbingFace: uphill climbs, downhill descends, across moves along the contour where the face goes on, feet reaching the ground over the edge start the pull up, the ground below ends the climb, and a press pushes off downhill. */
function climbingFace(
  s: State,
  x: number,
  z: number,
  press: boolean,
  g: Geometry,
  p: Params,
): State {
  const c = s.climb!;
  const cnx = c.nx ?? 0;
  const cnz = c.nz ?? 0;
  if ((c.mantle ?? 0) > 0) {
    const m = climbSteps(p.climb!.mantle, p);
    const left = c.mantle! - 1;
    const t = { ...s, x: s.x + cnx / m, z: s.z + cnz / m };
    if (left === 0) {
      return { ...omit(t, 'climb'), y: height(g.terrain, t.x, t.z), on_ground: true };
    }
    return { ...t, climb: cling({ ...c, mantle: left }) };
  }
  let ax = s.x - cnx * FACE_PROBE;
  let az = s.z - cnz * FACE_PROBE;
  if (!climbable(g, ax, az)) {
    ax = s.x; // at the face's lip the probe is past its cells while the body is still over them
    az = s.z;
  }
  const n = climbable(g, ax, az) ? faceNormal(g, ax, az, -cnx, -cnz) : null;
  if (!n) {
    return letGo(s, c, g, p);
  }
  const [nx, nz] = n;
  if (press) {
    // off the face, downhill with a jump's rise
    return {
      ...omit(s, 'climb', 'beats'),
      vy: p.jump_velocity,
      on_ground: false,
      jumped: true,
      ...(p.flight && p.flight.beats > 0 && { ceiling: s.y + p.flight.ceiling }),
      move: { vx: nx * p.walk_speed, vz: nz * p.walk_speed, left: PUSH_OFF_STEPS, stop: false },
    };
  }
  let t: State = { ...s, climb: cling({ ...c, nx, nz }), hx: -nx, hz: -nz };
  const step = p.climb!.speed * p.dt;
  const into = -(x * nx + z * nz);
  const along = x * -nz + z * nx;
  const a = along * step;
  const px = s.x + a * -nz;
  const pz = s.z + a * nx;
  if (climbable(g, px - nx * FACE_PROBE, pz - nz * FACE_PROBE) && fitsFace(s, px, pz, c, g, p)) {
    t = { ...t, x: px, z: pz }; // along only where the face goes on
  }
  const y = s.y + into * step;
  const [sx, sz] = slopePoint(g, t.x, t.z, nx, nz, y, 2 * step);
  if ((sx !== t.x || sz !== t.z) && fitsFace(s, sx, sz, c, g, p)) {
    t = { ...t, x: sx, z: sz }; // against the face, where the ground reaches its feet, if a body may stand there
  }
  const f = faceTop(g, t.x, t.z, nx, nz, p.radius);
  const floor = ground(t.x, t.z, y, g);
  if (f && y >= f.top) {
    if (f.room && fitsAt(t.x + f.dx, t.z + f.dz, f.top, c, g, p)) {
      // pulled up only onto ground with room, clear of the face's cells
      return {
        ...t,
        y: f.top,
        climb: cling({ ...t.climb, mantle: climbSteps(p.climb!.mantle, p), nx: f.dx, nz: f.dz }),
      };
    }
    return { ...t, y: f.top };
  }
  if (!f) {
    return omit(t, 'climb'); // the face runs on past what a climb reaches
  }
  if (y <= floor && into < 0) {
    return { ...omit(t, 'climb'), y: floor, on_ground: true };
  }
  return { ...t, y };
}

/** The point v moved toward goal by at most most. As Go's stepToward. */
function stepToward(v: number, goal: number, most: number): number {
  const d = goal - v;
  if (d > most) {
    return v + most;
  }
  if (d < -most) {
    return v - most;
  }
  return goal;
}

/** One sub-step on a house, as Go's climbingRoof: its walls climb as any box's do, but above the eaves the climber follows the gable in toward the ridge so its feet stay on the roof, and at the ridge the pull up is short; along runs parallel to the ridge and stops at the ends. */
function climbingRoof(
  s: State,
  x: number,
  z: number,
  press: boolean,
  g: Geometry,
  p: Params,
  b: Box,
): State {
  let c = s.climb!;
  if ((c.mantle ?? 0) > 0) {
    const m = climbSteps(p.climb!.mantle, p);
    const left = c.mantle! - 1;
    const t = { ...s, x: s.x + (c.nx ?? 0) / m, z: s.z + (c.nz ?? 0) / m };
    if (left === 0) {
      return { ...omit(t, 'climb'), y: roofAt(b, t.x, t.z), on_ground: true };
    }
    return { ...t, climb: cling({ ...c, mantle: left }) };
  }
  let cur = s;
  if (!c.nx && !c.nz) {
    // grabbed: the wall it is against
    const f = surface(g, c.kind!, c.index ?? 0, s.x, s.z);
    if (!f.ok) {
      return omit(s, 'climb');
    }
    const w = roofWall(b, f.nx, f.nz);
    c = cling({ ...c, nx: w.wx, nz: w.wz });
    cur = { ...s, climb: c };
  }
  const { alongU, sign, wx: nx, wz: nz } = roofWall(b, c.nx ?? 0, c.nz ?? 0);
  if (press) {
    // off the wall, away from it with a jump's rise
    return {
      ...omit(cur, 'climb', 'beats'),
      vy: p.jump_velocity,
      on_ground: false,
      jumped: true,
      ...(p.flight && p.flight.beats > 0 && { ceiling: cur.y + p.flight.ceiling }),
      move: { vx: nx * p.walk_speed, vz: nz * p.walk_speed, left: PUSH_OFF_STEPS, stop: false },
    };
  }
  let t: State = { ...cur, hx: -nx, hz: -nz };
  const step = p.climb!.speed * p.dt;
  const into = -(x * nx + z * nz);
  const along = x * -nz + z * nx;
  const ridgeIsU = b.half_w >= b.half_d;
  const dx = s.x - b.x;
  const dz = s.z - b.z;
  const u = dx * b.ux + dz * b.uz;
  const v = dz * b.ux - dx * b.uz;
  const halfN = alongU ? b.half_w : b.half_d;
  const halfA = alongU ? b.half_d : b.half_w;
  const coordN = alongU ? u : v;
  let coordA = alongU ? v : u;
  const tx = -nz;
  const tz = nx;
  const au = tx * b.ux + tz * b.uz;
  const av = tz * b.ux - tx * b.uz;
  const da = along * step;
  coordA = Math.max(-halfA, Math.min(coordA + da * (alongU ? av : au), halfA));
  const y = s.y + into * step;
  const ridgeFacing = alongU === ridgeIsU;
  const across = ridgeFacing ? halfA : halfN;
  const rise = b.top - b.eaves!;
  let depth = p.radius;
  let target = coordA;
  if (ridgeFacing) {
    const edge = b.eaves! + rise * (1 - Math.abs(coordA) / across);
    if (y > edge) {
      const a = across * (1 - (y - b.eaves!) / rise);
      target = Math.abs(Math.max(a, 0)) * (coordA < 0 || Object.is(coordA, -0) ? -1 : 1);
    }
  } else if (y > b.eaves!) {
    depth = -Math.min(across * ((y - b.eaves!) / rise), across);
  }
  if (ridgeFacing) {
    coordA = stepToward(coordA, target, 2 * step);
  }
  let curDepth = sign * coordN - halfN;
  curDepth = stepToward(curDepth, depth, 2 * step);
  const coordNew = sign * (halfN + curDepth);
  const wu = alongU ? coordNew : coordA;
  const wv = alongU ? coordA : coordNew;
  const nxp = b.x + wu * b.ux - wv * b.uz;
  const nzp = b.z + wu * b.uz + wv * b.ux;
  if (fitsAt(nxp, nzp, y, c, g, p)) {
    t = { ...t, x: nxp, z: nzp };
  }
  const atRidge =
    !ridgeFacing && y > b.eaves! && depth <= -across + 1e-9 && Math.abs(curDepth - depth) < 1e-9;
  const floor = height(g.terrain, t.x, t.z);
  if (y >= b.top) {
    if (ridgeFacing) {
      const d = p.radius + MANTLE_INSET;
      if (fitsAt(t.x - nx * d, t.z - nz * d, b.top, c, g, p)) {
        return {
          ...t,
          y: b.top,
          climb: cling({
            ...c,
            mantle: climbSteps(p.climb!.mantle, p),
            nx: -(nx * d),
            nz: -(nz * d),
          }),
        };
      }
    } else if (atRidge) {
      return { ...omit(t, 'climb'), y: b.top, on_ground: true };
    }
    return { ...t, y: b.top };
  }
  if (y <= floor && into < 0) {
    return { ...omit(t, 'climb'), y: floor, on_ground: true };
  }
  return { ...t, y };
}

/** The wall a climber faces on a house, from the stored way out: whether its axis is the length, its side's sign, and the unit way out in the world. As Go's wall. */
function roofWall(
  b: Box,
  nx: number,
  nz: number,
): { alongU: boolean; sign: number; wx: number; wz: number } {
  const nu = nx * b.ux + nz * b.uz;
  const nv = nz * b.ux - nx * b.uz;
  if (Math.abs(nu) >= Math.abs(nv)) {
    const sign = nu < 0 ? -1 : 1;
    return { alongU: true, sign, wx: sign * b.ux, wz: sign * b.uz };
  }
  const sign = nv < 0 ? -1 : 1;
  return { alongU: false, sign, wx: -sign * b.uz, wz: sign * b.ux };
}

/** One sub-step on the wall, as Go's climbing: the keys' part into the surface climbs up, out of it down, along it moves along, all at the climb's speed; feet reaching the top start the pull up, the ground ends the climb, a press of jump pushes off, and the pull up moves the body onto the top. */
function climbing(s: State, input: Input, walk: boolean, g: Geometry, p: Params): State {
  let x = keys(input.right, input.left);
  let z = keys(input.up, input.down);
  if (x !== 0 && z !== 0) {
    x = x * DIAGONAL;
    z = z * DIAGONAL;
  }
  const press = input.jump && s.pressed !== true;
  const c = s.climb!;
  const kind = c.kind!;
  const index = c.index ?? 0;
  const base = omit(s, 'sprint', 'walk', 'pressed');
  if (kind === 1 && g.boxes[index]!.roof) {
    return climbingRoof(
      {
        ...base,
        vx: 0,
        vy: 0,
        vz: 0,
        ...(walk && { walk }),
        ...(input.jump && { pressed: true }),
      },
      x,
      z,
      press,
      g,
      p,
      g.boxes[index]!,
    );
  }
  if (kind === 3) {
    return climbingFace(
      {
        ...base,
        vx: 0,
        vy: 0,
        vz: 0,
        ...(walk && { walk }),
        ...(input.jump && { pressed: true }),
      },
      x,
      z,
      press,
      g,
      p,
    );
  }
  let t: State = {
    ...base,
    vx: 0,
    vy: 0,
    vz: 0,
    ...(walk && { walk }),
    ...(input.jump && { pressed: true }),
  };
  const f = surface(g, kind, index, s.x, s.z);
  if ((c.mantle ?? 0) > 0) {
    const step = (p.radius + mantleIn(g, c)) / climbSteps(p.climb!.mantle, p);
    const left = c.mantle! - 1;
    t = { ...t, x: s.x - (c.nx ?? 0) * step, z: s.z - (c.nz ?? 0) * step };
    if (left === 0) {
      return { ...omit(t, 'climb'), y: topAt(g, c, t.x, t.z), on_ground: true };
    }
    return { ...t, climb: cling({ ...c, mantle: left }) };
  }
  if (!f.ok) {
    return omit(t, 'climb');
  }
  if (press) {
    // off the wall, away from it with a jump's rise
    return {
      ...omit(t, 'climb', 'beats'),
      vy: p.jump_velocity,
      on_ground: false,
      jumped: true,
      ...(p.flight && p.flight.beats > 0 && { ceiling: s.y + p.flight.ceiling }),
      move: {
        vx: f.nx * p.walk_speed,
        vz: f.nz * p.walk_speed,
        left: PUSH_OFF_STEPS,
        stop: false,
      },
    };
  }
  t = { ...t, hx: -f.nx, hz: -f.nz };
  const step = p.climb!.speed * p.dt;
  const into = -(x * f.nx + z * f.nz);
  const along = x * -f.nz + z * f.nx;
  const a = along * step;
  const r = surface(g, kind, index, s.x + a * -f.nz, s.z + a * f.nx);
  if (r.ok) {
    const x = r.qx + r.nx * p.radius;
    const z = r.qz + r.nz * p.radius;
    if (fits(s, x, z, c, g, p)) {
      t = { ...t, x, z }; // along only where a body may stand
    }
  }
  const y = s.y + into * step;
  const floor = ground(t.x, t.z, y, g);
  if (y >= f.top) {
    const ex = t.x - f.nx * (p.radius + f.inset);
    const ez = t.z - f.nz * (p.radius + f.inset);
    if (fitsAt(ex, ez, f.top, c, g, p)) {
      // pulled up only onto a top with room
      return {
        ...t,
        y: f.top,
        climb: cling({ ...c, mantle: climbSteps(p.climb!.mantle, p), nx: f.nx, nz: f.nz }),
      };
    }
    return { ...t, y: f.top };
  }
  if (y <= floor && into < 0) {
    return { ...omit(t, 'climb'), y: floor, on_ground: true };
  }
  return { ...t, y };
}

/** 1 for the first key alone, -1 for the second alone, else 0. */
function keys(plus: boolean, minus: boolean): number {
  if (plus && !minus) {
    return 1;
  }
  if (minus && !plus) {
    return -1;
  }
  return 0;
}

/** How far past touching a body rounding onto a rim's point straight north, south, east or west of a cylinder stands, so rounding error can't leave it a sliver inside, stopping its next move. */
const RIM_CLEAR = 1e-6;

/** s, stopped at the rim of c, moved round it by the share of (dx, dz) along its tangent, at its distance from c's centre, and no farther than the rim's next point straight north, south, east or west of c; x and z each go as far as a step lets them, the one leaving c first. Also whether into a steep cell. */
function round(
  s: State,
  c: Cylinder,
  dx: number,
  dz: number,
  g: Geometry,
  p: Params,
): [State, boolean] {
  const nx = s.x - c.x;
  const nz = s.z - c.z;
  const r = Math.sqrt(nx * nx + nz * nz);
  if (r === 0) {
    return [s, false];
  }
  const tx = -nz / r;
  const tz = nx / r;
  const along = dx * tx + dz * tz;
  if (along === 0) {
    return [s, false]; // pressing straight at the centre
  }
  let ox = nx + along * tx;
  let oz = nz + along * tz;
  const k = r / Math.sqrt(ox * ox + oz * oz);
  ox = ox * k;
  oz = oz * k;
  // a step past the rim's point straight north, south, east or west of c stops on it, just clear: its legs, x then z or z then x, would cut into c
  const out = Math.max(r, c.radius + p.radius) + RIM_CLEAR;
  if ((nx < 0 && ox > 0) || (nx > 0 && ox < 0)) {
    ox = 0;
    oz = nz < 0 ? -out : out;
  } else if ((nz < 0 && oz > 0) || (nz > 0 && oz < 0)) {
    ox = nx < 0 ? -out : out;
    oz = 0;
  }
  const mx = c.x + ox - s.x;
  const mz = c.z + oz - s.z;
  const xFirst = Math.abs(ox) >= Math.abs(nx);
  let at = s;
  let steep = false;
  for (const alongZ of [!xFirst, xFirst]) {
    const d = alongZ ? mz : mx;
    if (d !== 0) {
      const [moved, into] = slide(at, d, alongZ, g, p);
      at = alongZ ? { ...at, z: at.z + moved } : { ...at, x: at.x + moved };
      steep = steep || into;
    }
  }
  return [at, steep];
}

/** How far of d a body moves along x, or z when alongZ, whether into a cell steep that way, the cylinder that cut it short, else -1, and whether a mob did: edges, solids and mobs stop it at contact, terrain it can't climb and deep water are walls. */
function slide(
  s: State,
  d: number,
  alongZ: boolean,
  g: Geometry,
  p: Params,
): [number, boolean, number, boolean] {
  const at = alongZ ? s.z : s.x;
  const across = alongZ ? s.x : s.z;
  const size = alongZ ? g.size_z : g.size_x;
  d = limit(d, -Infinity, p.radius - at);
  d = limit(d, size - p.radius - at, Infinity);
  // the swept body's bounds: a solid outside them can't cut the move
  const x0 = s.x - p.radius + (!alongZ && d < 0 ? d : 0);
  const x1 = s.x + p.radius + (!alongZ && d > 0 ? d : 0);
  const z0 = s.z - p.radius + (alongZ && d < 0 ? d : 0);
  const z1 = s.z + p.radius + (alongZ && d > 0 ? d : 0);
  for (const i of near(g, false, x0, z0, x1, z1)) {
    const b = g.boxes[i]!;
    if (holdsAbove(b, s.x, s.z, s.y + p.step)) {
      const span = boxSpan(b, s.x, s.z, alongZ, p.radius);
      if (span) {
        d = limit(d, span[0], span[1]);
      }
    }
  }
  let by = -1;
  let mob = false;
  for (const i of near(g, true, x0, z0, x1, z1)) {
    const c = g.cylinders[i]!;
    if (c.top > s.y + p.step) {
      const span = circleSpan(c.x, c.z, c.radius + p.radius, s.x, s.z, alongZ);
      if (span) {
        const cut = limit(d, span[0], span[1]);
        if (cut !== d) {
          d = cut;
          by = i;
        }
      }
    }
  }
  for (const b of g.blockers ?? []) {
    if (s.y < b.top && s.y + p.height > b.bottom) {
      const span = circleSpan(b.x, b.z, b.radius + p.radius, s.x, s.z, alongZ);
      if (span) {
        const cut = limit(d, span[0], span[1]);
        if (cut !== d) {
          d = cut;
          by = -1;
          mob = true;
        }
      }
    }
  }
  if (d === 0) {
    return [0, false, by, mob];
  }
  const x = alongZ ? across : at + d;
  const z = alongZ ? at + d : across;
  if (walled(g.terrain, x, z) && !walled(g.terrain, s.x, s.z)) {
    return [0, false, -1, mob]; // into deep water, a cave's rock or the ring, at any height; a body already in one walks out
  }
  if (
    barred(g.terrain, x, z) &&
    !barred(g.terrain, s.x, s.z) &&
    !(!s.on_ground && p.flight !== undefined && p.flight.beats > 0 && s.y >= top(g.terrain, x, z))
  ) {
    return [0, false, -1, mob]; // into a cliff's face, which only a body in the air that may fly passes, its feet at the cell's highest sample or over it
  }
  let isSteep = steep(g.terrain, x, z, alongZ);
  const h = height(g.terrain, x, z);
  for (const i of near(g, false, x, z, x, z)) {
    const b = g.boxes[i]!;
    if (b.roof && holds(b, x, z) && roofSlope(b) > p.max_slope) {
      // a roof steeper than a walk climbs: no walking up it, and no walking down it glued to it
      if (holds(b, s.x, s.z) && roofAt(b, x, z) > s.y) {
        return [0, false, -1, mob];
      }
      isSteep = true;
    }
  }
  if (s.on_ground) {
    if (isSteep && h > s.y) {
      return [0, false, -1, mob]; // uphill into a steep cell
    }
  } else if (isSteep && h > height(g.terrain, s.x, s.z)) {
    if (s.y < top(g.terrain, x, z)) {
      return [0, false, -1, mob]; // in the air, uphill, a steep cell is a cliff as high as its highest sample
    }
  } else if (h > s.y) {
    return [0, false, -1, mob];
  }
  return [d, isSteep, by, mob];
}

/** Cuts a move of d against the open span (lo, hi) of moves that overlap: it stops at the span's edge, and from inside only goes no deeper. */
function limit(d: number, lo: number, hi: number): number {
  if (lo >= 0) {
    return d > lo ? lo : d;
  }
  if (hi <= 0) {
    return d < hi ? hi : d;
  }
  return depth(d, lo, hi) > depth(0, lo, hi) ? 0 : d;
}

/** How far a move of d lies inside the span (lo, hi), negative outside. */
function depth(d: number, lo: number, hi: number): number {
  return d - lo < hi - d ? d - lo : hi - d;
}

/** The open span of moves along x, or z when alongZ, from (x, z) that bring it within reach of (cx, cz). */
function circleSpan(
  cx: number,
  cz: number,
  reach: number,
  x: number,
  z: number,
  alongZ: boolean,
): [number, number] | null {
  const along = alongZ ? z - cz : x - cx;
  const across = alongZ ? x - cx : z - cz;
  const room = reach * reach - across * across;
  if (room <= 0) {
    return null;
  }
  const half = Math.sqrt(room);
  return [-along - half, -along + half];
}

/** The open span of moves along x, or z when alongZ, from (x, z) that bring a circle of radius r into b: in b's frame, two slabs and four corner discs. */
function boxSpan(
  b: Box,
  x: number,
  z: number,
  alongZ: boolean,
  r: number,
): [number, number] | null {
  const dx = x - b.x;
  const dz = z - b.z;
  const u = dx * b.ux + dz * b.uz;
  const v = dz * b.ux - dx * b.uz;
  const du = alongZ ? b.uz : b.ux;
  const dv = alongZ ? b.ux : -b.uz;
  let lo = Infinity;
  let hi = -Infinity;
  const add = (span: [number, number] | null) => {
    if (span) {
      if (span[0] < lo) {
        lo = span[0];
      }
      if (span[1] > hi) {
        hi = span[1];
      }
    }
  };
  add(rectSpan(u, v, du, dv, b.half_w + r, b.half_d));
  add(rectSpan(u, v, du, dv, b.half_w, b.half_d + r));
  for (const [cu, cv] of [
    [b.half_w, b.half_d],
    [-b.half_w, b.half_d],
    [-b.half_w, -b.half_d],
    [b.half_w, -b.half_d],
  ] as const) {
    add(discSpan(u - cu, v - cv, du, dv, r));
  }
  return lo < hi ? [lo, hi] : null;
}

/** The open span of s for which (u, v) + s(du, dv) lies inside |u| < hu, |v| < hv. */
function rectSpan(
  u: number,
  v: number,
  du: number,
  dv: number,
  hu: number,
  hv: number,
): [number, number] | null {
  let lo = -Infinity;
  let hi = Infinity;
  for (const [at, rate, half] of [
    [u, du, hu],
    [v, dv, hv],
  ] as const) {
    if (rate === 0) {
      if (Math.abs(at) >= half) {
        return null;
      }
      continue;
    }
    let a = (-half - at) / rate;
    let b = (half - at) / rate;
    if (a > b) {
      [a, b] = [b, a];
    }
    if (a > lo) {
      lo = a;
    }
    if (b < hi) {
      hi = b;
    }
  }
  return lo < hi ? [lo, hi] : null;
}

/** The open span of s for which (pu, pv) + s(du, dv) lies within r of the origin; a line passing at exactly r misses. */
function discSpan(
  pu: number,
  pv: number,
  du: number,
  dv: number,
  r: number,
): [number, number] | null {
  const a = du * du + dv * dv;
  const cross = pu * dv - pv * du;
  const room = r * r * a - cross * cross;
  if (room <= 0) {
    return null;
  }
  const mid = -(pu * du + pv * dv) / a;
  const half = Math.sqrt(room) / a;
  return [mid - half, mid + half];
}

/** The ground under (x, z): the terrain, or the top of a solid holding the point that is no higher than below. */
export function ground(x: number, z: number, below: number, g: Geometry): number {
  let top = height(g.terrain, x, z);
  for (const i of near(g, false, x, z, x, z)) {
    const b = g.boxes[i]!;
    if (holds(b, x, z)) {
      const h = roofAt(b, x, z);
      if (h > top && h <= below) {
        top = h;
      }
    }
  }
  for (const i of near(g, true, x, z, x, z)) {
    const c = g.cylinders[i]!;
    if (c.top > top && c.top <= below) {
      const dx = x - c.x;
      const dz = z - c.z;
      if (dx * dx + dz * dz <= c.radius * c.radius) {
        top = c.top;
      }
    }
  }
  return top;
}
