import { readFileSync } from 'node:fs';

import { create } from '@bufbuild/protobuf';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { anyModal } from '@/lib/modals';
import {
  CharacterViewSchema,
  ResponseSchema,
  ShopStockSchema,
  WelcomeSchema,
} from '@/protocol/messages';
import { character } from '@/state/character';
import { inventory } from '@/state/inventory';
import { shop } from '@/state/shop';
import { ui } from '@/state/ui';
import { wallet } from '@/state/wallet';
import { withoutKeys } from '@/testing/requests';
import type { SentRequest } from '@/testing/requests';
import { resetStores } from '@/testing/reset-stores';
import { user } from '@/testing/user';

import { ShopWindow, sellPrice } from './ShopWindow';

const stock = create(ShopStockSchema, {
  items: [
    { template: 'red_potion', price: 30n },
    { template: 'wooden_sword', price: 225n },
    { template: 'iron_sword', price: 300n },
    { template: 'short_bow', price: 225n },
  ],
  buyBack: [{ saleId: 's-1', template: 'leather_cap', quantity: 1, price: 37n }],
});
const sword = { itemId: 'i-sword', template: 'wooden_sword', tab: 'equip', slot: 0, quantity: 1 };
const cap = { itemId: 'i-cap', template: 'leather_cap', tab: 'equip', slot: 1, quantity: 1 };
const potion = { itemId: 'i-potion', template: 'red_potion', tab: 'use', slot: 0, quantity: 5 };
const ok = create(ResponseSchema, { ok: true });

function setup(gold = 1000n, level = 1) {
  const calls: SentRequest[] = [];
  const request = vi.fn((t: string, d: Record<string, unknown>) => {
    calls.push({ t, d });
    return Promise.resolve(
      t === 'shopOpen' ? create(ResponseSchema, { ok: true, shop: stock }) : ok,
    );
  });
  const onClose = vi.fn();
  act(() => {
    const welcome = create(WelcomeSchema, {
      token: 't',
      gold,
      character: create(CharacterViewSchema, { id: 'c1', name: 'Ayla', class: 'warrior', level }),
      inventory: [sword, cap, potion],
    });
    character.getState().applyWelcome(welcome);
    inventory.getState().applyWelcome(welcome);
    wallet.getState().applyWelcome(welcome);
    shop.getState().open('willowbrook_shopkeeper', stock);
    ui.getState().openWindow('shop');
  });
  render(<ShopWindow socket={{ request } as never} onClose={onClose} />);
  return { calls, onClose };
}

const buy = (name: string) => screen.getByRole('button', { name: `Buy ${name}` });

describe('ShopWindow', () => {
  beforeEach(() => resetStores());

  it('lists what the shopkeeper sells at its prices beside the gold, and greys what the player can’t afford or can’t use', () => {
    setup(100n);
    expect(screen.getByLabelText('Gold: 100')).toBeInTheDocument();
    const rows = within(screen.getByRole('list', { name: 'For sale' })).getAllByRole('listitem');
    expect(rows).toHaveLength(4);
    expect(rows[0]).toHaveTextContent('Red Potion');
    expect(rows[0]).toHaveTextContent('30 gold');
    expect(buy('Red Potion')).toBeEnabled();
    expect(buy('Wooden Sword')).toBeDisabled(); // 225 against 100 gold
    expect(rows[2]).toHaveClass('shop-row-off'); // an iron sword needs level 8
    expect(rows[2]).toHaveTextContent('Needs level 8');
    expect(rows[3]).toHaveClass('shop-row-off'); // another class's weapon
    expect(rows[3]).toHaveTextContent('Another class’s weapon');
    expect(rows[0]).not.toHaveClass('shop-row-off');
    expect(rows[1]).toHaveClass('shop-row-off'); // a wooden sword at 225, over the 100 gold, though the Warrior may wear it
    expect(rows[1]).not.toHaveTextContent(/Needs|Another|stats/); // no note: the price says it
    const price = (row: HTMLElement) => within(row).getByText(/ gold$/);
    expect(price(rows[1]!)).toHaveClass('shop-price-short'); // in the warning red
    expect(price(rows[0]!)).not.toHaveClass('shop-price-short');
    expect(rows[2]).toHaveTextContent('Needs level 8'); // a class, level or stat note stays on a row that is also unaffordable
  });

  it('paints a price over the gold in the warning red', () => {
    const css = readFileSync('src/styles/global.css', 'utf8');
    expect(css).toMatch(/\.shop-price-short \{\s*color: var\(--danger\);/);
  });

  it('a buy sends the count, the price follows it, and what the wallet can’t pay for is refused here', async () => {
    const { calls } = setup(100n);
    const count = screen.getByLabelText('How many Red Potion');
    fireEvent.change(count, { target: { value: '3' } });
    expect(screen.getByText('90 gold')).toBeInTheDocument();
    await user.click(buy('Red Potion'));
    expect(String(calls[0]!.d.idempotencyKey)).toMatch(/^k-/);
    expect(withoutKeys(calls)).toEqual([
      { t: 'shopBuy', d: { npcId: 'willowbrook_shopkeeper', template: 'red_potion', quantity: 3 } },
    ]);
    fireEvent.change(count, { target: { value: '4' } });
    expect(buy('Red Potion')).toBeDisabled(); // 120 against 100
  });

  it('Sell lists the player’s items at what the shop pays, sells one at once and asks before many, in a window of its own', async () => {
    const { calls } = setup();
    await user.click(screen.getByRole('tab', { name: 'Sell' }));
    expect(sellPrice('wooden_sword', 1)).toBe(56n);
    expect(sellPrice('red_potion', 5)).toBe(35n); // a quarter of 30 rounds down to 7 each
    const rows = within(screen.getByRole('list', { name: 'Your items' })).getAllByRole('listitem');
    expect(rows).toHaveLength(3);
    await user.click(screen.getByRole('button', { name: 'Sell Red Potion' }));
    expect(withoutKeys(calls.filter((c) => c.t === 'shopSell'))[0]).toEqual({
      t: 'shopSell',
      d: { npcId: 'willowbrook_shopkeeper', itemIds: ['i-potion'] },
    });
    await user.click(screen.getByRole('checkbox', { name: 'Select Wooden Sword' }));
    await user.click(screen.getByRole('checkbox', { name: 'Select Leather Cap' }));
    await user.click(screen.getByRole('button', { name: 'Sell 2 items' }));
    const ask = screen.getByRole('dialog', { name: 'Sell items' });
    expect(ask.querySelectorAll('.item-tile')).toHaveLength(2);
    expect(ask).toHaveTextContent('Sell 2 items for 93 gold?');
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog', { name: 'Sell items' })).toBeNull();
    expect(calls.filter((c) => c.t === 'shopSell')).toHaveLength(1); // Esc kept them
    await user.click(screen.getByRole('button', { name: 'Sell 2 items' }));
    await user.click(screen.getByRole('button', { name: 'Yes, sell' }));
    expect(withoutKeys(calls.filter((c) => c.t === 'shopSell'))[1]).toEqual({
      t: 'shopSell',
      d: { npcId: 'willowbrook_shopkeeper', itemIds: ['i-sword', 'i-cap'] },
    });
  });

  it('Buy back lists what was sold at what the shop paid, and asks for the sale', async () => {
    const { calls } = setup(30n);
    await user.click(screen.getByRole('tab', { name: 'Buy back' }));
    const row = within(screen.getByRole('list', { name: 'Sold by you' })).getByRole('listitem');
    expect(row).toHaveTextContent('Leather Cap');
    expect(row).toHaveTextContent('37 gold');
    expect(screen.getByRole('button', { name: 'Buy back Leather Cap' })).toBeDisabled(); // 37 against 30
    act(() => wallet.api.setState({ gold: 40n }));
    await user.click(screen.getByRole('button', { name: 'Buy back Leather Cap' }));
    expect(withoutKeys(calls.filter((c) => c.t === 'shopBuyBack'))[0]).toEqual({
      t: 'shopBuyBack',
      d: { npcId: 'willowbrook_shopkeeper', saleId: 's-1' },
    });
    expect(calls.at(-1)?.t).toBe('shopOpen'); // the list is asked for again
  });

  it('takes no game keys while it is open, and Escape closes it', async () => {
    const { onClose } = setup();
    expect(anyModal()).toBe(true);
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
