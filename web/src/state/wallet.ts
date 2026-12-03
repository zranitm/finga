// The character's gold: the Welcome's balance, then each WalletChanged's, which says the balance after. Each carries the balance's revision, which only grows on the server, so a change that arrives late, by another map's lane or behind a newer one, never shows older gold.
import type { Data } from '@/protocol/messages';

import { defineStore } from './store';

export interface WalletState {
  readonly gold: bigint;
  /** The revision of that balance: the newest the client has heard; 0 before any. */
  readonly revision: bigint;
  applyWelcome(d: Data<'welcome'>): void;
  applyWalletChanged(d: Data<'walletChanged'>): void;
  clear(): void;
}

export const wallet = defineStore<WalletState>((set, get) => ({
  gold: 0n,
  revision: 0n,
  applyWelcome: (d) => {
    set({ gold: d.gold, revision: d.goldRevision });
  },
  applyWalletChanged: (d) => {
    // A change stored before revisions has none (0) and applies as it comes; a numbered one older than what is shown is a late arrival.
    if (d.revision !== 0n && d.revision < get().revision) {
      return;
    }
    set({ gold: d.gold, revision: d.revision === 0n ? get().revision : d.revision });
  },
  clear: () => {
    set({ gold: 0n, revision: 0n });
  },
}));

/** Gold as the HUD writes it: whole coins with thousands separated. */
export function goldText(gold: bigint): string {
  return gold.toLocaleString('en-US');
}
