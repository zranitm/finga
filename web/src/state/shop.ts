// The shop the player has open: its shopkeeper and what the world last said it sells and what may be bought back.
import type { ShopStock } from '@/protocol/messages';

import { defineStore } from './store';

export interface ShopState {
  /** The shopkeeper whose shop is open; null with none. */
  readonly npcId: string | null;
  readonly stock: ShopStock | null;
  /** Opens a shopkeeper's shop on what its ShopOpen answered. */
  open(npcId: string, stock: ShopStock): void;
  /** Takes a newer answer for the shop that is open, as after a sale, which changes the buy-back list. */
  refresh(stock: ShopStock): void;
  clear(): void;
}

export const shop = defineStore<ShopState>((set, get) => ({
  npcId: null,
  stock: null,
  open: (npcId, stock) => {
    set({ npcId, stock });
  },
  refresh: (stock) => {
    if (get().npcId !== null) {
      set({ stock });
    }
  },
  clear: () => {
    set({ npcId: null, stock: null });
  },
}));
