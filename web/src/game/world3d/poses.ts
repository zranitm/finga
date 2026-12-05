// Which pose a body's state picks while it climbs, glides or dives (flight.md section 7, climbing.md section 7): pure, so the body and the tests read the same rule.
import type { Gait } from './body';

/** What a climbing body does on the surface: holds still, goes up, down or along it, or pulls itself over the top. */
export type ClimbMove = 'hang' | 'up' | 'down' | 'side' | 'pull';

/** A body in the air by its wings: whether they're open, whether it dives, and how fast it rises. */
export interface Air {
  readonly flying: boolean;
  readonly dive: boolean;
  readonly vy: number;
}

/** The part of a body's state the poses read; the player's own or a remote's, which carries less. */
export interface PoseState {
  readonly vx: number;
  readonly vy: number;
  readonly vz: number;
  readonly on_ground: boolean;
  readonly flying?: boolean;
  readonly plunging?: boolean;
  readonly climb?: { readonly kind?: number; readonly mantle?: number } | undefined;
}

/** Slower than this along an axis is standing still on it, m/s. */
export const MOVES = 0.1;
/** A fall this fast with no wings is a dive: a remote's plunge isn't on the wire, so its speed tells (the plunge is 25 m/s). */
export const DIVE_SPEED = 20;

/** The climb a state holds, or null: held (a surface, not only a push toward one), pulling up while its mantle counts down, else by the way it moves along the surface. */
export function climbMove(s: PoseState): ClimbMove | null {
  if (!s.climb?.kind) {
    return null;
  }
  if ((s.climb.mantle ?? 0) > 0) {
    return 'pull';
  }
  if (s.vy >= MOVES) {
    return 'up';
  }
  if (s.vy <= -MOVES) {
    return 'down';
  }
  return Math.hypot(s.vx, s.vz) >= MOVES ? 'side' : 'hang';
}

/** The air a state is in, or null on the ground, climbing or with neither wings nor a dive. */
export function airOf(s: PoseState): Air | null {
  if (s.on_ground || s.climb?.kind) {
    return null;
  }
  const flying = s.flying === true;
  const dive = !flying && (s.plunging === true || s.vy <= -DIVE_SPEED);
  return flying || dive ? { flying, dive, vy: s.vy } : null;
}

/** A strike this soon after a dive was last seen is that dive's: the world's action reaches the client a round trip after the landing. */
export const DIVE_GRACE_MS = 800;

/** Whether an attack the world announces at `now` is the strike of a dive last seen at `diveAt`. */
export const struckFromDive = (now: number, diveAt: number): boolean =>
  now - diveAt <= DIVE_GRACE_MS;

/** gait with the poses a state adds: its climb, or its air; the gait itself when it has neither. */
export function withPoses(gait: Gait, s: PoseState): Gait {
  const climb = climbMove(s);
  if (climb) {
    return { ...gait, climb };
  }
  const air = airOf(s);
  return air ? { ...gait, air } : gait;
}
