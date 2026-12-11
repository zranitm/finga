import { resetScope } from '@/state/store';

/** Back to the character list: what this character showed, its chat and Combat tab too, goes with it. */
export function leaveCharacter(): void {
  resetScope('character');
}

/** Logged out or ended: the character and the session go; the next account's settings are its own, and a failed read must not keep these. */
export function leaveWorld(): void {
  resetScope('session');
}
