// A trade (economy.md section 4): each side puts up items and gold, both lock, then both confirm; any change unlocks both, so a player confirms only what they see. The world checks reach, combat and the swap; this window sends what the player does and shows what the world says.
import { useState } from 'react';

import { Button } from '@/components/Button';
import { ItemDetails, useItemHover } from '@/features/shared/ItemHover';
import { itemName, starClass, starMarks } from '@/features/shared/items';
import { ItemTile } from '@/features/shared/ItemTile';
import { problemOf } from '@/features/shared/problem';
import { WorldWindow } from '@/features/shared/WorldWindow';
import { economy } from '@/gamedata/economy';
import { useModalWindow } from '@/lib/useModalWindow';
import type { GameSocket } from '@/net/socket';
import type { ItemView } from '@/protocol/messages';
import { inventory, isTab, tabs } from '@/state/inventory';
import { trade } from '@/state/trade';
import { wallet } from '@/state/wallet';

export interface TradeWindowProps {
  readonly socket: Pick<GameSocket, 'request'>;
  readonly me: string;
  readonly onClose: () => void;
}

const TRADE_X = 420;

/** What a player typed in the gold box, held to what they have: the box shows the most they can give as they type past it. */
function cappedGold(typed: string, balance: bigint): string {
  const n = Math.floor(Number(typed));
  return Number.isFinite(n) && n > 0 && BigInt(n) > balance ? balance.toString() : typed;
}

export function TradeWindow({ socket, me, onClose }: TradeWindowProps) {
  const current = trade.use((s) => s.trade);
  const slots = inventory.use((s) => s.slots);
  const balance = wallet.use((s) => s.gold);
  const hover = useItemHover<string>();
  const [problem, setProblem] = useState<string | null>(null);
  const [gold, setGold] = useState<string | null>(null);
  /** Closing the window, or Esc, ends the trade: the world is told, and the answer's TradeEnded does the rest. */
  const leave = () => {
    const open = trade.getState().trade;
    if (open) {
      void socket.request('tradeCancel', { tradeId: open.tradeId }).catch(() => {
        // it may already have ended
      });
    }
    onClose();
  };
  useModalWindow(leave);
  if (!current) {
    return null;
  }
  const mine = current.sides.find((s) => s.characterId === me);
  const theirs = current.sides.find((s) => s.characterId !== me);
  if (!mine || !theirs) {
    return null;
  }
  const tradeId = current.tradeId;
  const bagged = tabs.flatMap((t) => slots[t]).filter((it): it is ItemView => it !== null);
  const offered = new Set(mine.items.map((it) => it.itemId));
  const stockOf = (id: string) => bagged.find((it) => it.itemId === id)?.quantity ?? 0;

  const run = async (send: () => Promise<unknown>) => {
    setProblem(null);
    try {
      await send();
    } catch (err) {
      setProblem(problemOf(err));
    }
  };
  /** The whole offer again with a change: the world replaces the side. */
  const offer = (items: readonly { itemId: string; quantity: number }[], goldNow: bigint) =>
    run(() =>
      socket.request('tradeOffer', {
        tradeId,
        items: items.map((it) => ({ itemId: it.itemId, quantity: it.quantity })),
        gold: goldNow,
      }),
    );
  const items = mine.items.map((it) => ({ itemId: it.itemId, quantity: it.quantity }));
  const add = (it: ItemView) =>
    offer([...items, { itemId: it.itemId, quantity: it.quantity }], mine.gold);
  const remove = (id: string) =>
    offer(
      items.filter((it) => it.itemId !== id),
      mine.gold,
    );
  const count = (id: string, quantity: number) => {
    const q = Math.min(stockOf(id) || quantity, Math.max(1, Math.floor(quantity) || 1));
    return offer(
      items.map((it) => (it.itemId === id ? { itemId: id, quantity: q } : it)),
      mine.gold,
    );
  };
  const commitGold = () => {
    if (gold === null) {
      return;
    }
    const asked = BigInt(Math.max(0, Math.floor(Number(gold)) || 0));
    const n = asked > balance ? balance : asked;
    setGold(null);
    if (n !== mine.gold) {
      void offer(items, n);
    }
  };

  const hovered =
    [...mine.items, ...theirs.items].find((it) => it.itemId === hover.hovered?.key) ?? null;
  const both = mine.locked && theirs.locked;
  const full = mine.items.length >= economy.trade_slots;

  if (!current.open) {
    return (
      <WorldWindow name="trade" title="Trade" onClose={leave} initialX={TRADE_X} initialY={120}>
        <div className="trade">
          <p>Waiting for {theirs.name} to answer…</p>
          <Button
            variant="quiet"
            onClick={() => void run(() => socket.request('tradeCancel', { tradeId }))}
          >
            Cancel
          </Button>
        </div>
      </WorldWindow>
    );
  }

  return (
    <WorldWindow
      name="trade"
      title={`Trade with ${theirs.name}`}
      onClose={leave}
      initialX={TRADE_X}
      initialY={120}
    >
      <div className="trade">
        <div className="trade-sides">
          <section className="trade-side" aria-label="Your offer">
            <h3>You offer</h3>
            <ul className="trade-items">
              {mine.items.map((it) => (
                <li key={it.itemId} className="trade-item" {...hover.bind(it.itemId, it, false)}>
                  <ItemTile
                    template={it.template}
                    quantity={it.quantity}
                    tab={isTab(it.tab) ? it.tab : undefined}
                  />
                  <span className={starClass(it.template)}>
                    {itemName(it.template, it.enhancement)} {starMarks(it.template)}
                  </span>
                  {stockOf(it.itemId) > 1 && (
                    <input
                      type="number"
                      className="trade-count"
                      aria-label={`How many ${itemName(it.template)}`}
                      min={1}
                      max={stockOf(it.itemId)}
                      value={it.quantity}
                      onChange={(e) => void count(it.itemId, Number(e.target.value))}
                    />
                  )}
                  <Button
                    variant="quiet"
                    aria-label={`Take back ${itemName(it.template)}`}
                    onClick={() => void remove(it.itemId)}
                  >
                    ×
                  </Button>
                </li>
              ))}
              {mine.items.length === 0 && <li className="muted">No items yet.</li>}
            </ul>
            <label className="trade-gold">
              Gold
              <input
                type="number"
                min={0}
                max={balance.toString()}
                aria-label="Gold you give"
                value={gold ?? mine.gold.toString()}
                onChange={(e) => setGold(cappedGold(e.target.value, balance))}
                onBlur={commitGold}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    commitGold();
                  }
                }}
              />
            </label>
            <p className="muted">
              {mine.confirmed
                ? 'You confirmed.'
                : mine.locked
                  ? 'You locked your side.'
                  : 'Not locked yet.'}
            </p>
          </section>
          <section className="trade-side" aria-label={`${theirs.name}'s offer`}>
            <h3>{theirs.name} offers</h3>
            <ul className="trade-items">
              {theirs.items.map((it) => (
                <li key={it.itemId} className="trade-item" {...hover.bind(it.itemId, it, false)}>
                  <ItemTile
                    template={it.template}
                    quantity={it.quantity}
                    tab={isTab(it.tab) ? it.tab : undefined}
                  />
                  <span className={starClass(it.template)}>
                    {itemName(it.template, it.enhancement)} {starMarks(it.template)}
                  </span>
                </li>
              ))}
              {theirs.items.length === 0 && <li className="muted">No items yet.</li>}
            </ul>
            <p className="trade-gold">Gold {theirs.gold.toString()}</p>
            <p className="muted">
              {theirs.confirmed
                ? `${theirs.name} confirmed.`
                : theirs.locked
                  ? `${theirs.name} locked their side.`
                  : 'Not locked yet.'}
            </p>
          </section>
        </div>
        <details className="trade-bag">
          <summary>Your bags ({full ? 'offer is full' : 'pick items to offer'})</summary>
          <ul className="trade-items" aria-label="Your bags">
            {bagged
              .filter((it) => !offered.has(it.itemId))
              .map((it) => (
                <li key={it.itemId} className="trade-item" {...hover.bind(it.itemId, it, false)}>
                  <ItemTile
                    template={it.template}
                    quantity={it.quantity}
                    tab={isTab(it.tab) ? it.tab : undefined}
                  />
                  <span className={starClass(it.template)}>
                    {itemName(it.template, it.enhancement)} {starMarks(it.template)}
                  </span>
                  <Button
                    variant="quiet"
                    aria-label={`Offer ${itemName(it.template)}`}
                    disabled={full}
                    onClick={() => void add(it)}
                  >
                    Offer
                  </Button>
                </li>
              ))}
          </ul>
        </details>
        <div className="row">
          <Button
            variant="quiet"
            disabled={mine.locked}
            onClick={() => void run(() => socket.request('tradeLock', { tradeId }))}
          >
            Lock
          </Button>
          <Button
            disabled={!both || mine.confirmed}
            onClick={() => void run(() => socket.request('tradeConfirm', { tradeId }))}
          >
            Confirm
          </Button>
          <Button
            variant="danger"
            onClick={() => void run(() => socket.request('tradeCancel', { tradeId }))}
          >
            Cancel
          </Button>
        </div>
        {problem && (
          <p className="error" role="alert">
            {problem}
          </p>
        )}
      </div>
      <ItemDetails hovered={hover.hovered} item={hovered} />
    </WorldWindow>
  );
}
