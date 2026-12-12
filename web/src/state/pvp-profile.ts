// The character's PvP standings (pvp.md section 10) as the server last told them: each rated mode's rating, rank, placement, record and place.
import type { PvpStanding } from '@/protocol/rest';

import { defineStore } from './store';

export interface PvpProfileState {
  /** Null till the first read. */
  readonly standings: readonly PvpStanding[] | null;
  /** Counts the asks for a fresh read, which the profile's watcher answers. */
  readonly asked: number;
  apply(standings: readonly PvpStanding[]): void;
  ask(): void;
}

export const pvpProfile = defineStore<PvpProfileState>(
  (set, get) => ({
    standings: null,
    asked: 0,
    apply: (standings) => {
      set({ standings });
    },
    ask: () => {
      set({ asked: get().asked + 1 });
    },
  }),
  { scope: 'character' },
);

/** The character's standing in mode, if read. */
export function standingIn(
  standings: readonly PvpStanding[] | null,
  mode: string,
): PvpStanding | undefined {
  return standings?.find((s) => s.mode === mode);
}
