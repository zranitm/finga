import { create } from '@bufbuild/protobuf';
import { beforeEach, describe, expect, it } from 'vitest';

import { ShopStockSchema } from '@/protocol/messages';

import { shop } from './shop';

describe('shop', () => {
  beforeEach(() => shop.reset());

  it('opens on a shopkeeper’s stock, takes a newer answer while open, and clears', () => {
    const first = create(ShopStockSchema, { items: [{ template: 'red_potion', price: 30n }] });
    shop.getState().refresh(first);
    expect(shop.getState().stock).toBeNull(); // no shop is open to take it
    shop.getState().open('willowbrook_shopkeeper', first);
    expect(shop.getState().npcId).toBe('willowbrook_shopkeeper');
    const next = create(ShopStockSchema, {
      buyBack: [{ saleId: 's-1', template: 'wooden_sword', quantity: 1, price: 56n }],
    });
    shop.getState().refresh(next);
    expect(shop.getState().stock).toBe(next);
    shop.getState().clear();
    expect([shop.getState().npcId, shop.getState().stock]).toEqual([null, null]);
  });
});
