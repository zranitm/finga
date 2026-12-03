// The marketplace the player has open: the broker whose window it is; the listings themselves are fetched by the window.
import { defineStore } from './store';

export interface MarketState {
  /** The broker whose marketplace is open; null with none. */
  readonly npcId: string | null;
  open(npcId: string): void;
  clear(): void;
}

export const market = defineStore<MarketState>((set) => ({
  npcId: null,
  open: (npcId) => {
    set({ npcId });
  },
  clear: () => {
    set({ npcId: null });
  },
}));
