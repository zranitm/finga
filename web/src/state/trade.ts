// The player's trade (economy.md section 4): an invite waiting for their answer, and the trade as the world last told it, to both sides at every change.
import type { Data } from '@/protocol/messages';
import { TradeEnd } from '@/protocol/messages';

import { defineStore } from './store';

export interface TradeInvite {
  readonly tradeId: string;
  readonly fromName: string;
  /** When it arrived, in the page's clock; the countdown runs from it. */
  readonly at: number;
}

export type TradeView = Data<'tradeState'>;

export interface TradeState {
  readonly invite: TradeInvite | null;
  /** The trade the player is in, invited or open; null with none. */
  readonly trade: TradeView | null;
  applyInvited(d: Data<'tradeInvited'>): void;
  applyState(d: Data<'tradeState'>): void;
  /** The trade is over; returns why, in words, for the toast, or null when it wasn't the one shown. */
  applyEnded(d: Data<'tradeEnded'>): string | null;
  dismissInvite(): void;
  clear(): void;
}

const endings: Readonly<Partial<Record<TradeEnd, string>>> = {
  [TradeEnd.DONE]: 'Trade complete.',
  [TradeEnd.CANCELLED]: 'The trade was cancelled.',
  [TradeEnd.EXPIRED]: 'The trade invite ran out.',
  [TradeEnd.COMBAT]: 'The trade ended: combat.',
  [TradeEnd.DIED]: 'The trade ended: a player died.',
  [TradeEnd.LEFT]: 'The trade ended: a player left.',
  [TradeEnd.APART]: 'The trade ended: you moved too far apart.',
};

export const trade = defineStore<TradeState>((set, get) => ({
  invite: null,
  trade: null,
  applyInvited: ({ tradeId, fromName }) => {
    set({ invite: { tradeId, fromName, at: Date.now() } });
  },
  applyState: (d) => {
    const invite = get().invite;
    set({ trade: d, invite: invite?.tradeId === d.tradeId ? null : invite });
  },
  applyEnded: ({ tradeId, reason }) => {
    const { invite, trade: shown } = get();
    if (invite?.tradeId !== tradeId && shown?.tradeId !== tradeId) {
      return null;
    }
    set({
      invite: invite?.tradeId === tradeId ? null : invite,
      trade: shown?.tradeId === tradeId ? null : shown,
    });
    return endings[reason] ?? 'The trade ended.';
  },
  dismissInvite: () => {
    set({ invite: null });
  },
  clear: () => {
    set({ invite: null, trade: null });
  },
}));

/** The items the player has put up, which stay where they are but can't be used, moved, sold or listed until the trade ends. */
export function heldItemIds(t: TradeView | null, me: string | undefined): ReadonlySet<string> {
  const mine = t?.sides.find((s) => s.characterId === me);
  return new Set(mine?.items.map((it) => it.itemId));
}
