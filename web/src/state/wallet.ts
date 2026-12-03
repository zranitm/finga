// The character's gold: the Welcome's balance, then each WalletChanged's, which says the balance after.
import type { Data } from '@/protocol/messages';

import { defineStore } from './store';

export interface WalletState {
  readonly gold: bigint;
  applyWelcome(d: Data<'welcome'>): void;
  applyWalletChanged(d: Data<'walletChanged'>): void;
  clear(): void;
}

export const wallet = defineStore<WalletState>((set) => ({
  gold: 0n,
  applyWelcome: (d) => {
    set({ gold: d.gold });
  },
  applyWalletChanged: (d) => {
    set({ gold: d.gold });
  },
  clear: () => {
    set({ gold: 0n });
  },
}));

/** Gold as the HUD writes it: whole coins with thousands separated. */
export function goldText(gold: bigint): string {
  return gold.toLocaleString('en-US');
}
