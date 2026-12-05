import { create } from '@bufbuild/protobuf';
import { beforeEach, describe, expect, it } from 'vitest';

import {
  ItemViewSchema,
  TradeEnd,
  TradeEndedSchema,
  TradeInvitedSchema,
  TradeSideSchema,
  TradeStateSchema,
} from '@/protocol/messages';

import { heldItemIds, trade } from './trade';

const state = (tradeId: string, items: string[] = []) =>
  create(TradeStateSchema, {
    tradeId,
    open: true,
    sides: [
      create(TradeSideSchema, {
        characterId: 'ann',
        items: items.map((itemId) => create(ItemViewSchema, { itemId, template: 'iron_sword' })),
      }),
      create(TradeSideSchema, { characterId: 'bob' }),
    ],
  });

describe('the trade store', () => {
  beforeEach(() => trade.getState().clear());

  it('keeps an invite until the trade it opens is told, and the trade until it ends', () => {
    trade.getState().applyInvited(create(TradeInvitedSchema, { tradeId: 't1', fromName: 'Bob' }));
    expect(trade.getState().invite?.fromName).toBe('Bob');
    trade.getState().applyState(state('t1'));
    expect(trade.getState().invite).toBeNull();
    expect(trade.getState().trade?.tradeId).toBe('t1');
    const why = trade
      .getState()
      .applyEnded(create(TradeEndedSchema, { tradeId: 't1', reason: TradeEnd.COMBAT }));
    expect(why).toBe('The trade ended: combat.');
    expect(trade.getState().trade).toBeNull();
  });

  it('ignores the end of a trade it never showed', () => {
    trade.getState().applyState(state('t1'));
    expect(
      trade
        .getState()
        .applyEnded(create(TradeEndedSchema, { tradeId: 'other', reason: TradeEnd.DONE })),
    ).toBeNull();
    expect(trade.getState().trade?.tradeId).toBe('t1');
  });

  it('drops an invite that ended unanswered', () => {
    trade.getState().applyInvited(create(TradeInvitedSchema, { tradeId: 't2', fromName: 'Bob' }));
    expect(
      trade
        .getState()
        .applyEnded(create(TradeEndedSchema, { tradeId: 't2', reason: TradeEnd.EXPIRED })),
    ).toBe('The trade invite ran out.');
    expect(trade.getState().invite).toBeNull();
  });

  it('holds the player’s own offered items, and none when out of a trade', () => {
    expect([...heldItemIds(state('t', ['a', 'b']), 'ann')]).toEqual(['a', 'b']);
    expect([...heldItemIds(state('t', ['a']), 'bob')]).toEqual([]);
    expect(heldItemIds(null, 'ann').size).toBe(0);
  });
});
