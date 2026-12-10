import { create } from '@bufbuild/protobuf';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { RequestError } from '@/net/socket';
import { ERR } from '@/protocol/errors';
import {
  CharacterViewSchema,
  ItemViewSchema,
  TradeEnd,
  TradeEndedSchema,
  TradeInvitedSchema,
  TradeRefusalReason,
  TradeRefusalSchema,
  TradeSideSchema,
  TradeStateSchema,
  WalletChangedSchema,
  WelcomeSchema,
} from '@/protocol/messages';
import { character } from '@/state/character';
import { inventory } from '@/state/inventory';
import { toasts } from '@/state/toasts';
import { trade } from '@/state/trade';
import { wallet } from '@/state/wallet';
import { resetStores } from '@/testing/reset-stores';
import { user } from '@/testing/user';

import { TradeInviteToast } from './TradeInviteToast';
import { TradeWindow } from './TradeWindow';

const sword = {
  itemId: 'i-sword',
  template: 'iron_sword',
  tab: 'equip',
  slot: 0,
  quantity: 1,
  enhancement: 3,
};
const potion = { itemId: 'i-potion', template: 'red_potion', tab: 'use', slot: 0, quantity: 10 };

const side = (characterId: string, name: string, extra: Record<string, unknown> = {}) =>
  create(TradeSideSchema, { characterId, name, items: [], gold: 0n, ...extra });
const state = (open: boolean, mine: object, theirs: object) =>
  create(TradeStateSchema, { tradeId: 't1', open, sides: [mine, theirs] as never });

function setup(view: ReturnType<typeof state>) {
  const calls: { t: string; d: Record<string, unknown> }[] = [];
  const request = vi.fn((t: string, d: Record<string, unknown>) => {
    calls.push({ t, d });
    return Promise.resolve({ ok: true });
  });
  const onClose = vi.fn();
  act(() => {
    const welcome = create(WelcomeSchema, {
      token: 't',
      character: create(CharacterViewSchema, {
        id: 'c1',
        name: 'Ayla',
        class: 'warrior',
        level: 5,
      }),
      inventory: [sword, potion],
      gold: 500n,
      goldRevision: 1n,
    });
    character.getState().applyWelcome(welcome);
    inventory.getState().applyWelcome(welcome);
    wallet.getState().applyWelcome(welcome);
    trade.getState().applyState(view);
  });
  render(<TradeWindow socket={{ request } as never} me="c1" onClose={onClose} />);
  return { calls, onClose };
}

const offered = (id: string, quantity: number, template = 'iron_sword') =>
  create(ItemViewSchema, { itemId: id, template, quantity, enhancement: id === 'i-sword' ? 3 : 0 });

describe('TradeWindow', () => {
  beforeEach(() => resetStores());

  it('shows an invite waiting for its answer, and cancelling it tells the world', async () => {
    const { calls } = setup(state(false, side('c1', 'Ayla'), side('c2', 'Bruno')));
    expect(screen.getByText('Waiting for Bruno to answer…')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(calls).toEqual([{ t: 'tradeCancel', d: { tradeId: 't1' } }]);
  });

  it('shows both sides, with a weapon’s level, the other’s gold and who has locked', () => {
    setup(
      state(
        true,
        side('c1', 'Ayla', { items: [offered('i-sword', 1)], locked: true }),
        side('c2', 'Bruno', {
          items: [offered('i-bruno', 4, 'red_potion')],
          gold: 250n,
          confirmed: true,
        }),
      ),
    );
    const mine = within(screen.getByRole('region', { name: 'Your offer' }));
    expect(mine.getByText(/\+3 Iron Sword/)).toBeInTheDocument();
    expect(mine.getByText('You locked your side.')).toBeInTheDocument();
    const theirs = within(screen.getByRole('region', { name: "Bruno's offer" }));
    expect(theirs.getByText(/Red Potion/)).toBeInTheDocument();
    expect(theirs.getByText('Gold 250')).toBeInTheDocument();
    expect(theirs.getByText('Bruno confirmed.')).toBeInTheDocument();
  });

  it('offering a bag item sends the whole offer again with it, and its gold changes on blur', async () => {
    const { calls } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno')));
    await user.click(screen.getByText(/Your bags/));
    await user.click(screen.getByRole('button', { name: 'Offer Red Potion' }));
    expect(calls.at(-1)).toEqual({
      t: 'tradeOffer',
      d: { tradeId: 't1', items: [{ itemId: 'i-potion', quantity: 10 }], gold: 0n },
    });
    const gold = screen.getByLabelText('Gold you give');
    await user.clear(gold);
    await user.type(gold, '75');
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 75n } });
  });

  it('the gold box holds what the wallet holds: typing past it shows the balance, and it is what is offered', async () => {
    const { calls } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno')));
    const gold = screen.getByLabelText('Gold you give');
    expect(gold).toHaveAttribute('max', '500');
    await user.clear(gold);
    await user.type(gold, '9999');
    expect(gold).toHaveValue(500);
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 500n } });
    await user.clear(gold);
    await user.type(gold, '500');
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 500n } });
  });

  it('gold spent while the box is being typed in is still held to the wallet when it commits', async () => {
    const { calls } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno')));
    const gold = screen.getByLabelText('Gold you give');
    await user.clear(gold);
    await user.type(gold, '400');
    act(() =>
      wallet
        .getState()
        .applyWalletChanged(
          create(WalletChangedSchema, { gold: 100n, delta: -400n, cause: 'shop', revision: 2n }),
        ),
    );
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 100n } });
  });

  it('a refused swap names whose problem it was, in the words of whoever reads it', () => {
    const refused = (characterId: string, reason: TradeRefusalReason) =>
      create(TradeStateSchema, {
        tradeId: 't1',
        open: true,
        sides: [side('c1', 'Ayla'), side('c2', 'Bruno')] as never,
        refused: create(TradeRefusalSchema, { characterId, reason }),
      });
    setup(refused('c1', TradeRefusalReason.EQUIP_TAB_FULL));
    expect(screen.getByRole('alert')).toHaveTextContent('Your Equip tab is full.');
    for (const [reason, mine, theirs] of [
      [TradeRefusalReason.EQUIP_TAB_FULL, 'Your Equip tab is full.', 'Bruno’s Equip tab is full.'],
      [TradeRefusalReason.USE_TAB_FULL, 'Your Use tab is full.', 'Bruno’s Use tab is full.'],
      [TradeRefusalReason.ETC_TAB_FULL, 'Your Etc tab is full.', 'Bruno’s Etc tab is full.'],
      [
        TradeRefusalReason.NOT_ENOUGH_GOLD,
        'You don’t have that much gold.',
        'Bruno doesn’t have that much gold.',
      ],
    ] as const) {
      act(() => trade.getState().applyState(refused('c1', reason)));
      expect(screen.getByRole('alert')).toHaveTextContent(mine);
      act(() => trade.getState().applyState(refused('c2', reason)));
      expect(screen.getByRole('alert')).toHaveTextContent(theirs);
    }
    act(() =>
      trade.getState().applyState(
        create(TradeStateSchema, {
          tradeId: 't1',
          open: true,
          sides: [side('c1', 'Ayla'), side('c2', 'Bruno')] as never,
        }),
      ),
    );
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('a gold box set to an enormous number shows and gives all the wallet holds, and a hugely negative one gives nothing', () => {
    const { calls } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno')));
    const gold = screen.getByLabelText('Gold you give');
    fireEvent.change(gold, { target: { value: '1e308' } }); // past 1e308 a number input holds no value at all, so none reaches BigInt as Infinity
    expect(gold).toHaveValue(500);
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 500n } });
    act(() =>
      trade
        .getState()
        .applyState(state(true, side('c1', 'Ayla', { gold: 500n }), side('c2', 'Bruno'))),
    );
    fireEvent.change(gold, { target: { value: '-1e308' } });
    fireEvent.blur(gold);
    expect(calls.at(-1)).toEqual({ t: 'tradeOffer', d: { tradeId: 't1', items: [], gold: 0n } });
  });

  it('a stack’s count is held to what the bags have, and taking an item back sends the rest', async () => {
    const { calls } = setup(
      state(
        true,
        side('c1', 'Ayla', {
          items: [offered('i-potion', 4, 'red_potion'), offered('i-sword', 1)],
        }),
        side('c2', 'Bruno'),
      ),
    );
    const count = screen.getByLabelText('How many Red Potion');
    await user.clear(count);
    await user.type(count, '99');
    expect(calls.at(-1)!.d.items).toEqual([
      { itemId: 'i-potion', quantity: 10 },
      { itemId: 'i-sword', quantity: 1 },
    ]);
    await user.click(screen.getByRole('button', { name: 'Take back Iron Sword' }));
    expect(calls.at(-1)!.d.items).toEqual([{ itemId: 'i-potion', quantity: 4 }]); // as the world last said it
  });

  it('Confirm waits for both locks, then sends; Lock sends once and then is spent', async () => {
    const { calls } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno', { locked: true })));
    const confirm = screen.getByRole('button', { name: 'Confirm' });
    expect(confirm).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Lock' }));
    expect(calls.at(-1)).toEqual({ t: 'tradeLock', d: { tradeId: 't1' } });
    act(() =>
      trade
        .getState()
        .applyState(
          state(true, side('c1', 'Ayla', { locked: true }), side('c2', 'Bruno', { locked: true })),
        ),
    );
    expect(screen.getByRole('button', { name: 'Lock' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(calls.at(-1)).toEqual({ t: 'tradeConfirm', d: { tradeId: 't1' } });
  });

  it('a full offer can’t take another item', async () => {
    const items = Array.from({ length: 8 }, (_, k) => offered(`x${k}`, 1));
    setup(state(true, side('c1', 'Ayla', { items }), side('c2', 'Bruno')));
    await user.click(screen.getByText(/Your bags/));
    expect(screen.getByRole('button', { name: 'Offer Red Potion' })).toBeDisabled();
  });

  it('Esc and the close button cancel the trade', async () => {
    const { calls, onClose } = setup(state(true, side('c1', 'Ayla'), side('c2', 'Bruno')));
    await user.keyboard('{Escape}');
    expect(calls.at(-1)).toEqual({ t: 'tradeCancel', d: { tradeId: 't1' } });
    expect(onClose).toHaveBeenCalled();
  });

  it('shows what the server refused', async () => {
    const calls: unknown[] = [];
    const request = vi.fn((t: string) => {
      calls.push(t);
      return Promise.reject(new Error('Both of you lock your side before either confirms.'));
    });
    act(() => {
      character.getState().applyWelcome(
        create(WelcomeSchema, {
          token: 't',
          character: create(CharacterViewSchema, { id: 'c1' }),
        }),
      );
      trade
        .getState()
        .applyState(
          state(true, side('c1', 'Ayla', { locked: true }), side('c2', 'Bruno', { locked: true })),
        );
    });
    render(<TradeWindow socket={{ request } as never} me="c1" onClose={vi.fn()} />);
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Both of you lock your side');
  });
});

describe('TradeInviteToast', () => {
  beforeEach(() => {
    resetStores();
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => vi.useRealTimers());

  it('a refused accept shows the refusal; a refused decline says nothing', async () => {
    const request = vi.fn(() =>
      Promise.reject(new RequestError(ERR.TRADE_BUSY, 'One of you is already in a trade.')),
    );
    act(() =>
      trade
        .getState()
        .applyInvited(create(TradeInvitedSchema, { tradeId: 't1', fromName: 'Bruno' })),
    );
    render(<TradeInviteToast socket={{ request } as never} />);
    await user.click(screen.getByRole('button', { name: 'Decline' }));
    expect(toasts.getState().toasts).toEqual([]);
    act(() =>
      trade
        .getState()
        .applyInvited(create(TradeInvitedSchema, { tradeId: 't2', fromName: 'Bruno' })),
    );
    await user.click(screen.getByRole('button', { name: 'Accept' }));
    await waitFor(() =>
      expect(toasts.getState().toasts.map((x) => x.text)).toEqual([
        'One of you is already in a trade.',
      ]),
    );
  });

  it('offers the invite with its seconds, and accepts or declines it', async () => {
    const request = vi.fn(() => Promise.resolve({ ok: true }));
    act(() =>
      trade
        .getState()
        .applyInvited(create(TradeInvitedSchema, { tradeId: 't1', fromName: 'Bruno' })),
    );
    render(<TradeInviteToast socket={{ request } as never} />);
    expect(screen.getByText(/invites you to trade \(30s\)/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Accept' }));
    expect(request).toHaveBeenCalledWith('tradeRespond', { tradeId: 't1', accept: true });
    await user.click(screen.getByRole('button', { name: 'Decline' }));
    expect(request).toHaveBeenLastCalledWith('tradeRespond', { tradeId: 't1', accept: false });
    expect(trade.getState().invite).toBeNull();
  });

  it('hides at zero but keeps the invite, so the world’s end still finds it and says it ran out', () => {
    const request = vi.fn(() => Promise.resolve({ ok: true }));
    act(() =>
      trade
        .getState()
        .applyInvited(create(TradeInvitedSchema, { tradeId: 't2', fromName: 'Bruno' })),
    );
    render(<TradeInviteToast socket={{ request } as never} />);
    act(() => void vi.advanceTimersByTime(31_000));
    expect(screen.queryByText(/invites you to trade/)).not.toBeInTheDocument();
    expect(trade.getState().invite?.tradeId).toBe('t2');
    let said: string | null = null;
    act(() => {
      said = trade
        .getState()
        .applyEnded(create(TradeEndedSchema, { tradeId: 't2', reason: TradeEnd.EXPIRED }));
    });
    expect(said).toBe('The trade invite ran out.');
    expect(trade.getState().invite).toBeNull();
  });

  it('an ended trade takes the invite down', () => {
    act(() =>
      trade
        .getState()
        .applyInvited(create(TradeInvitedSchema, { tradeId: 't1', fromName: 'Bruno' })),
    );
    act(
      () =>
        void trade
          .getState()
          .applyEnded(create(TradeEndedSchema, { tradeId: 't1', reason: TradeEnd.CANCELLED })),
    );
    expect(trade.getState().invite).toBeNull();
  });
});
