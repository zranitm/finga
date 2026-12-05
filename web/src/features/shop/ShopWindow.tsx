// A shop (economy.md sections 3 and 9): what the shopkeeper sells at its prices, what it pays for the player's items, and what the player sold and may buy back until they log in again. The world checks the shopkeeper's reach and stock; the window greys out what the player can't afford or can't use.
import { useState } from 'react';

import { Button } from '@/components/Button';
import { Modal } from '@/components/Modal';
import { unmet } from '@/features/shared/compare';
import { Gold } from '@/features/shared/Gold';
import { itemName, starClass, starMarks, templateOf } from '@/features/shared/items';
import { ItemTile } from '@/features/shared/ItemTile';
import { useItemRequests } from '@/features/shared/useItemRequests';
import { WorldWindow } from '@/features/shared/WorldWindow';
import { economy } from '@/gamedata/economy';
import { useModalWindow } from '@/lib/useModalWindow';
import type { GameSocket } from '@/net/socket';
import { npcById } from '@/progression/quests';
import type { ItemView } from '@/protocol/messages';
import { character } from '@/state/character';
import { isTab, tabs, inventory } from '@/state/inventory';
import { shop } from '@/state/shop';
import { wallet } from '@/state/wallet';

export interface ShopWindowProps {
  readonly socket: Pick<GameSocket, 'request'>;
  readonly onClose: () => void;
}

type ShopTab = 'buy' | 'sell' | 'back';
const shopTabs: readonly { readonly id: ShopTab; readonly label: string }[] = [
  { id: 'buy', label: 'Buy' },
  { id: 'sell', label: 'Sell' },
  { id: 'back', label: 'Buy back' },
];

export const SHOP_X = 520; // right of the shopkeeper's dialog, which opens at 120
const MAX_BUY = 100; // a stack's size
const TILES_SHOWN = 8; // the sale's confirm draws this many tiles, then "+N more"

/** What the shop pays for the whole item: a share of its price, as the item module rounds it, at least 1 a unit. */
export function sellPrice(template: string, quantity: number): bigint {
  const price = BigInt(templateOf(template)?.price ?? 0);
  const each = price / BigInt(economy.shop_buy_divisor);
  return (each > 0n ? each : 1n) * BigInt(quantity);
}

export function ShopWindow({ socket, onClose }: ShopWindowProps) {
  useModalWindow(onClose);
  const npcId = shop.use((s) => s.npcId);
  const stock = shop.use((s) => s.stock);
  const gold = wallet.use((s) => s.gold);
  const me = character.use((s) => s.character);
  const slots = inventory.use((s) => s.slots);
  const [tab, setTab] = useState<ShopTab>('buy');
  const [counts, setCounts] = useState<Readonly<Record<string, number>>>({});
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set());
  const [confirming, setConfirming] = useState(false);
  const { pending, notice, run } = useItemRequests('shop');
  if (!npcId || !stock) {
    return null;
  }

  /** The shop's answer again: a sale or a buy-back changes what may be bought back. */
  const reopen = async () => {
    try {
      const r = await socket.request('shopOpen', { npcId });
      if (r.shop) {
        shop.getState().refresh(r.shop);
      }
    } catch {
      // the list stays as it was until the next answer
    }
  };

  const sellable = tabs.flatMap((t) => slots[t]).filter((it): it is ItemView => it !== null);
  const tickedItems = sellable.filter((it) => ticked.has(it.itemId));
  const total = tickedItems.reduce((sum, it) => sum + sellPrice(it.template, it.quantity), 0n);
  const sell = (items: readonly ItemView[]) => {
    setConfirming(false);
    setTicked(new Set());
    const itemIds = items.map((it) => it.itemId);
    run(itemIds.join(','), async (key) => {
      await socket.request('shopSell', { idempotencyKey: key, npcId, itemIds });
      await reopen();
    });
  };

  return (
    <WorldWindow
      name="shop"
      title={npcById(npcId)?.name ?? 'Shop'}
      onClose={onClose}
      initialX={SHOP_X}
      initialY={120}
      footer={
        notice && (
          <p className="error" role="alert">
            {notice}
          </p>
        )
      }
    >
      <div className="shop">
        <div className="shop-head">
          <div className="inventory-tabs" role="tablist">
            {shopTabs.map((t) => (
              <button
                key={t.id}
                type="button"
                role="tab"
                aria-selected={t.id === tab}
                className={`btn btn-quiet${t.id === tab ? ' tab-active' : ''}`}
                onClick={() => setTab(t.id)}
              >
                {t.label}
              </button>
            ))}
          </div>
          <Gold className="shop-gold" />
        </div>
        {tab === 'buy' && (
          <ul className="shop-rows" aria-label="For sale">
            {stock.items.map((it) => {
              const t = templateOf(it.template);
              const equipment = t?.tab === 'equip';
              const count = equipment ? 1 : (counts[it.template] ?? 1);
              const cost = it.price * BigInt(count);
              const short = cost > gold; // more than the player has: the row greys and its price reads red, with no note, since the red says it
              const missing = t && me ? unmet(t, me) : null;
              const unusable =
                missing !== null && (missing.level || missing.class || missing.stats.length > 0);
              const why = missing?.level
                ? `Needs level ${t?.min_level ?? 0}`
                : missing?.class
                  ? 'Another class’s weapon'
                  : missing && missing.stats.length > 0
                    ? 'Your stats fall short'
                    : null;
              return (
                <li
                  key={it.template}
                  className={`shop-row${unusable || short ? ' shop-row-off' : ''}`}
                >
                  <ItemTile template={it.template} />
                  <span className={`shop-name ${starClass(it.template)}`}>
                    {itemName(it.template)} {starMarks(it.template)}
                    {why && <span className="muted"> {why}</span>}
                  </span>
                  {!equipment && (
                    <input
                      type="number"
                      className="shop-count"
                      aria-label={`How many ${itemName(it.template)}`}
                      min={1}
                      max={MAX_BUY}
                      value={count}
                      onChange={(e) =>
                        setCounts({
                          ...counts,
                          [it.template]: Math.min(
                            MAX_BUY,
                            Math.max(1, Math.floor(Number(e.target.value)) || 1),
                          ),
                        })
                      }
                    />
                  )}
                  <span className={`shop-price${short ? ' shop-price-short' : ''}`}>
                    {cost.toLocaleString('en-US')} gold
                  </span>
                  <Button
                    aria-label={`Buy ${itemName(it.template)}`}
                    disabled={short || pending.has(`buy:${it.template}`)}
                    onClick={() =>
                      run(`buy:${it.template}`, (key) =>
                        socket.request('shopBuy', {
                          idempotencyKey: key,
                          npcId,
                          template: it.template,
                          quantity: count,
                        }),
                      )
                    }
                  >
                    Buy
                  </Button>
                </li>
              );
            })}
          </ul>
        )}
        {tab === 'sell' && (
          <>
            <ul className="shop-rows" aria-label="Your items">
              {sellable.map((it) => (
                <li key={it.itemId} className="shop-row">
                  <input
                    type="checkbox"
                    aria-label={`Select ${itemName(it.template)}`}
                    checked={ticked.has(it.itemId)}
                    onChange={() => {
                      const next = new Set(ticked);
                      if (!next.delete(it.itemId)) {
                        next.add(it.itemId);
                      }
                      setTicked(next);
                    }}
                  />
                  <ItemTile
                    template={it.template}
                    quantity={it.quantity}
                    tab={isTab(it.tab) ? it.tab : undefined}
                  />
                  <span className={`shop-name ${starClass(it.template)}`}>
                    {itemName(it.template, it.enhancement)} {starMarks(it.template)}
                  </span>
                  <span className="shop-price">
                    {sellPrice(it.template, it.quantity).toLocaleString('en-US')} gold
                  </span>
                  <Button
                    variant="quiet"
                    aria-label={`Sell ${itemName(it.template)}`}
                    disabled={pending.has(it.itemId)}
                    onClick={() => sell([it])}
                  >
                    Sell
                  </Button>
                </li>
              ))}
              {sellable.length === 0 && <li className="muted">You carry nothing to sell.</li>}
            </ul>
            <div className="shop-foot">
              <Button
                variant="danger"
                disabled={tickedItems.length === 0}
                onClick={() => setConfirming(true)}
              >
                Sell {tickedItems.length} {tickedItems.length === 1 ? 'item' : 'items'}
              </Button>
            </div>
          </>
        )}
        {tab === 'back' && (
          <ul className="shop-rows" aria-label="Sold by you">
            {stock.buyBack.map((s) => (
              <li key={s.saleId} className="shop-row">
                <ItemTile template={s.template} quantity={s.quantity} />
                <span className={`shop-name ${starClass(s.template)}`}>
                  {itemName(s.template)} {starMarks(s.template)}
                </span>
                <span className="shop-price">{s.price.toLocaleString('en-US')} gold</span>
                <Button
                  aria-label={`Buy back ${itemName(s.template)}`}
                  disabled={s.price > gold || pending.has(`back:${s.saleId}`)}
                  onClick={() =>
                    run(`back:${s.saleId}`, async (key) => {
                      await socket.request('shopBuyBack', {
                        idempotencyKey: key,
                        npcId,
                        saleId: s.saleId,
                      });
                      await reopen();
                    })
                  }
                >
                  Buy back
                </Button>
              </li>
            ))}
            {stock.buyBack.length === 0 && (
              <li className="muted">
                Nothing sold yet; what you sell stays here until you log in again.
              </li>
            )}
          </ul>
        )}
      </div>
      {confirming && tickedItems.length > 0 && (
        <Modal title="Sell items" onClose={() => setConfirming(false)}>
          <div className="confirm-tiles">
            {tickedItems.slice(0, TILES_SHOWN).map((it) => (
              <ItemTile
                key={it.itemId}
                template={it.template}
                quantity={it.quantity}
                tab={isTab(it.tab) ? it.tab : undefined}
              />
            ))}
            {tickedItems.length > TILES_SHOWN && (
              <span className="muted">+{tickedItems.length - TILES_SHOWN} more</span>
            )}
          </div>
          <p>
            Sell {tickedItems.length} {tickedItems.length === 1 ? 'item' : 'items'} for{' '}
            {total.toLocaleString('en-US')} gold? You can buy them back until you log in again.
          </p>
          <div className="confirm-buttons">
            <Button onClick={() => sell(tickedItems)}>Yes, sell</Button>
            <Button variant="quiet" onClick={() => setConfirming(false)}>
              Keep
            </Button>
          </div>
        </Modal>
      )}
    </WorldWindow>
  );
}
