import { readFileSync } from 'node:fs';

import { create } from '@bufbuild/protobuf';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { CharacterViewSchema, ResponseSchema, WelcomeSchema } from '@/protocol/messages';
import { character } from '@/state/character';
import { inventory } from '@/state/inventory';
import { market } from '@/state/market';
import { ui } from '@/state/ui';
import { wallet } from '@/state/wallet';
import type { SentRequest } from '@/testing/requests';
import { resetStores } from '@/testing/reset-stores';
import { user } from '@/testing/user';

import { MarketWindow, noFilters, searchOf } from './MarketWindow';

const listing = (
  id: string,
  template: string,
  quantity: number,
  price: bigint,
  state = 'open',
) => ({
  listingId: id,
  sellerId: 'other',
  template,
  quantity,
  price,
  state,
  fee: state === 'sold' ? 25n : 0n,
});
const forSale = [listing('l-1', 'red_potion', 10, 400n), listing('l-2', 'iron_sword', 1, 5000n)];
const sword = { itemId: 'i-sword', template: 'wooden_sword', tab: 'equip', slot: 0, quantity: 1 };
const potion = { itemId: 'i-potion', template: 'red_potion', tab: 'use', slot: 0, quantity: 5 };

interface Answers {
  readonly gate?: Promise<void>;
  readonly empty?: boolean;
  readonly fail?: boolean;
}

function setup(gold = 1000n, answers: Answers = {}) {
  const calls: SentRequest[] = [];
  const request = vi.fn(async (t: string, d: Record<string, unknown>) => {
    calls.push({ t, d });
    if (t === 'marketSearch' || t === 'marketMine') {
      await answers.gate;
      if (answers.fail) {
        throw new Error('offline');
      }
      if (answers.empty) {
        return create(ResponseSchema, {
          ok: true,
          market: { listings: [] },
          mine: { listings: [], waiting: [] },
        });
      }
    }
    return answered(t);
  });
  function answered(t: string) {
    if (t === 'marketSearch') {
      return Promise.resolve(create(ResponseSchema, { ok: true, market: { listings: forSale } }));
    }
    if (t === 'marketMine') {
      return Promise.resolve(
        create(ResponseSchema, {
          ok: true,
          mine: {
            listings: [
              listing('m-1', 'wooden_sword', 1, 300n),
              listing('m-2', 'slime_gel', 3, 90n, 'sold'),
            ],
            waiting: [{ itemId: 'w-1', template: 'leather_cap', quantity: 1 }],
          },
        }),
      );
    }
    return Promise.resolve(create(ResponseSchema, { ok: true }));
  }
  act(() => {
    const welcome = create(WelcomeSchema, {
      token: 't',
      gold,
      character: create(CharacterViewSchema, {
        id: 'c1',
        name: 'Ayla',
        class: 'warrior',
        level: 5,
      }),
      inventory: [sword, potion],
    });
    character.getState().applyWelcome(welcome);
    inventory.getState().applyWelcome(welcome);
    wallet.getState().applyWelcome(welcome);
    market.getState().open('willowbrook_broker');
    ui.getState().openWindow('market');
  });
  render(<MarketWindow socket={{ request } as never} onClose={vi.fn()} />);
  return { calls };
}

describe('MarketWindow', () => {
  beforeEach(() => resetStores());

  it('browses on opening, greys Buy for a price over the gold, and buys a listing by its id', async () => {
    const { calls } = setup(1000n);
    await screen.findByRole('button', { name: 'Buy Red Potion' });
    expect(calls[0]).toMatchObject({
      t: 'marketSearch',
      d: { npcId: 'willowbrook_broker', page: 0 },
    });
    expect(screen.getByRole('button', { name: 'Buy Iron Sword' })).toBeDisabled(); // 5,000 over 1,000
    expect(screen.getByText(/40 each/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Buy Red Potion' }));
    await waitFor(() => expect(calls.some((c) => c.t === 'marketBuy')).toBe(true));
    expect(calls.find((c) => c.t === 'marketBuy')?.d).toMatchObject({
      npcId: 'willowbrook_broker',
      listingId: 'l-1',
    });
    await waitFor(() => expect(calls.filter((c) => c.t === 'marketSearch')).toHaveLength(2)); // the page again
  });

  it('turns the filter form into a MarketSearch, leaving an empty field out', async () => {
    const { calls } = setup();
    await screen.findByRole('button', { name: 'Buy Red Potion' });
    await user.type(
      within(screen.getByRole('form', { name: 'Filters' })).getByLabelText('Name'),
      ' sword ',
    );
    fireEvent.change(screen.getByLabelText('Sort'), { target: { value: 'price' } });
    await user.click(screen.getByRole('button', { name: 'Search' }));
    await waitFor(() => expect(calls.filter((c) => c.t === 'marketSearch')).toHaveLength(2));
    expect(calls.at(-1)?.d).toMatchObject({
      name: 'sword',
      sort: 'price',
      kinds: [],
      minPrice: 0n,
      page: 0,
    });
    expect(
      searchOf('b', { ...noFilters, kind: 'hat', minStat: '7', stat: 'str', maxPrice: '99' }, 2),
    ).toMatchObject({
      kinds: ['hat'],
      stat: 'str',
      minStat: 7,
      maxPrice: 99n,
      page: 2,
    });
    expect(searchOf('b', { ...noFilters, minStat: '7' }, 0).minStat).toBe(0); // a threshold with no stat is no filter
    expect(searchOf('b', { ...noFilters, minEnhancement: '9' }, 0).minEnhancement).toBe(9);
    expect(searchOf('b', { ...noFilters, minEnhancement: '40' }, 0).minEnhancement).toBe(15); // +15 is the highest level
    expect(searchOf('b', noFilters, 0).minEnhancement).toBe(0); // an empty field leaves it out
  });

  it('lists a chosen item for a price, the count held to what is carried', async () => {
    const { calls } = setup();
    await user.click(screen.getByRole('tab', { name: 'Sell' }));
    await user.click(screen.getByRole('button', { name: 'Choose Red Potion' }));
    await user.clear(screen.getByLabelText('How many'));
    await user.type(screen.getByLabelText('How many'), '99');
    await user.type(screen.getByLabelText('For the whole listing'), '250');
    await user.click(screen.getByRole('button', { name: /^List 5 for 250 gold/ }));
    await waitFor(() => expect(calls.some((c) => c.t === 'marketList')).toBe(true));
    expect(calls.find((c) => c.t === 'marketList')?.d).toMatchObject({
      itemId: 'i-potion',
      quantity: 5,
      price: 250n,
    });
  });

  it('shows the player’s listings with Take back on the open ones, and what waits at Collect', async () => {
    const { calls } = setup();
    await user.click(screen.getByRole('tab', { name: 'My listings' }));
    await screen.findByRole('button', { name: 'Take back Wooden Sword' });
    expect(screen.queryByRole('button', { name: 'Take back Slime Gel' })).toBeNull();
    expect(screen.getByText(/Sold, fee 25 gold/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Take back Wooden Sword' }));
    await waitFor(() =>
      expect(calls.find((c) => c.t === 'marketUnlist')?.d).toMatchObject({ listingId: 'm-1' }),
    );
    await user.click(screen.getByRole('tab', { name: 'Collect' }));
    expect(await screen.findByText('Leather Cap', { exact: false })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Collect' }));
    await waitFor(() => expect(calls.some((c) => c.t === 'marketCollect')).toBe(true));
  });

  describe.each([
    ['Browse', 'browse', 'Nothing matches.'],
    ['My listings', 'mine', 'You have no listings.'],
    ['Collect', 'collect', 'Nothing is waiting for you.'],
  ])('the %s tab', (name, _id, nothing) => {
    const open = async () => {
      if (name !== 'Browse') {
        await user.click(screen.getByRole('tab', { name }));
      }
    };

    it('says Loading… until the first answer, then the nothing line for an empty one', async () => {
      const answers: (() => void)[] = [];
      const gate = new Promise<void>((resolve) => answers.push(resolve));
      setup(1000n, { gate, empty: true });
      await open();
      expect(screen.getByText('Loading…')).toBeInTheDocument();
      expect(screen.queryByText(nothing)).toBeNull();
      if (name === 'Collect') {
        expect(screen.getByRole('button', { name: 'Collect' })).toBeDisabled();
      }
      await act(async () => {
        answers.forEach((answer) => answer());
        await gate;
      });
      expect(await screen.findByText(nothing)).toBeInTheDocument();
      expect(screen.queryByText('Loading…')).toBeNull();
    });

    it('ends the loading line when the first request fails', async () => {
      setup(1000n, { fail: true });
      await open();
      expect(await screen.findByText(nothing)).toBeInTheDocument();
      expect(screen.queryByText('Loading…')).toBeNull();
    });
  });

  it('styles its fields and the shop’s count box dark, like the game’s other inputs', () => {
    const css = readFileSync('src/styles/global.css', 'utf8');
    const rule = css.slice(css.indexOf('.market-field input'));
    expect(rule.slice(0, rule.indexOf('}'))).toMatch(/\.shop-count/);
    expect(rule.slice(0, rule.indexOf('}'))).toMatch(/background:\s*#0a0c16/);
  });
});
