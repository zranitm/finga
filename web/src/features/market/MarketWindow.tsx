// The marketplace (economy.md section 5): browse every open listing with filters, list an item of the inventory, see the player's own listings, and collect what waits. The world checks the broker's reach; the window greys out what the player can't afford.
import { useCallback, useEffect, useState } from 'react';

import { Button } from '@/components/Button';
import { Gold } from '@/features/shared/Gold';
import { ItemDetails, useItemHover } from '@/features/shared/ItemHover';
import { itemName, starClass, starMarks, templateOf } from '@/features/shared/items';
import { ItemTile } from '@/features/shared/ItemTile';
import { useItemRequests } from '@/features/shared/useItemRequests';
import { WorldWindow } from '@/features/shared/WorldWindow';
import { equipSlots } from '@/gamedata/equip-slots';
import { useModalWindow } from '@/lib/useModalWindow';
import type { GameSocket } from '@/net/socket';
import { npcById } from '@/progression/quests';
import type { CollectItem, ItemView, MarketListing } from '@/protocol/messages';
import { isTab, tabs, inventory } from '@/state/inventory';
import { market } from '@/state/market';
import { wallet } from '@/state/wallet';

export interface MarketWindowProps {
  readonly socket: Pick<GameSocket, 'request'>;
  readonly onClose: () => void;
}

type MarketTab = 'browse' | 'sell' | 'mine' | 'collect';
const marketTabs: readonly { readonly id: MarketTab; readonly label: string }[] = [
  { id: 'browse', label: 'Browse' },
  { id: 'sell', label: 'Sell' },
  { id: 'mine', label: 'My listings' },
  { id: 'collect', label: 'Collect' },
];

export const PAGE_SIZE = 50; // the server's page
export const MARKET_X = 520; // right of the broker's dialog, which opens at 120

const kinds: readonly { readonly id: string; readonly label: string }[] = [
  ...equipSlots.map((s) => ({ id: s.kind, label: s.name })),
  { id: 'potion', label: 'Potion' },
  { id: 'material', label: 'Material' },
  { id: 'piece', label: 'Outfit piece' },
];
const classChoices = ['warrior', 'thief', 'bowman', 'magician'];
const statChoices = [
  'str',
  'dex',
  'int',
  'agi',
  'vit',
  'physical_attack',
  'magic_attack',
  'physical_defense',
  'magic_defense',
  'max_hp',
  'accuracy',
  'evasion',
  'crit_rate',
  'crit_damage',
  'penetration',
  'hp_regen',
  'cooldown_speed',
  'move_speed',
];
const sorts = [
  { id: 'newest', label: 'Newest' },
  { id: 'price', label: 'Price' },
  { id: 'unit_price', label: 'Price each' },
];

export interface Filters {
  readonly name: string;
  readonly kind: string;
  readonly class: string;
  readonly minLevel: string;
  readonly maxLevel: string;
  readonly minStars: string;
  readonly maxStars: string;
  readonly minPrice: string;
  readonly maxPrice: string;
  readonly stat: string;
  readonly minStat: string;
  readonly minEnhancement: string;
  readonly sort: string;
}

export const noFilters: Filters = {
  name: '',
  kind: '',
  class: '',
  minLevel: '',
  maxLevel: '',
  minStars: '',
  maxStars: '',
  minPrice: '',
  maxPrice: '',
  stat: '',
  minStat: '',
  minEnhancement: '',
  sort: 'newest',
};

const whole = (s: string): number => Math.max(0, Math.floor(Number(s)) || 0);

/** The MarketSearch a filter form and a page make; an empty field leaves its filter out. */
export function searchOf(npcId: string, f: Filters, page: number) {
  return {
    npcId,
    kinds: f.kind ? [f.kind] : [],
    name: f.name.trim(),
    minLevel: whole(f.minLevel),
    maxLevel: whole(f.maxLevel),
    minStars: whole(f.minStars),
    maxStars: whole(f.maxStars),
    class: f.class,
    minPrice: BigInt(whole(f.minPrice)),
    maxPrice: BigInt(whole(f.maxPrice)),
    stat: f.stat,
    minStat: f.stat ? whole(f.minStat) : 0,
    minEnhancement: Math.min(whole(f.minEnhancement), 15),
    sort: f.sort,
    page,
  };
}

const gold = (n: bigint): string => `${n.toLocaleString('en-US')} gold`;
const each = (l: MarketListing): string =>
  l.quantity > 1 ? ` (${(l.price / BigInt(l.quantity)).toLocaleString('en-US')} each)` : '';

/** A listing as the item card reads an item: its template, count and roll. */
const viewOf = (l: MarketListing): ItemView =>
  ({
    itemId: l.listingId,
    template: l.template,
    quantity: l.quantity,
    stats: l.stats,
    enhancement: l.enhancement,
  }) as ItemView;

export function MarketWindow({ socket, onClose }: MarketWindowProps) {
  useModalWindow(onClose);
  const npcId = market.use((s) => s.npcId);
  const balance = wallet.use((s) => s.gold);
  const slots = inventory.use((s) => s.slots);
  const [tab, setTab] = useState<MarketTab>('browse');
  const [filters, setFilters] = useState<Filters>(noFilters);
  const [page, setPage] = useState(0);
  const [found, setFound] = useState<readonly MarketListing[] | null>(null);
  const [mine, setMine] = useState<readonly MarketListing[] | null>(null);
  const [waiting, setWaiting] = useState<readonly CollectItem[] | null>(null);
  const [chosen, setChosen] = useState<string | null>(null);
  const [count, setCount] = useState('1');
  const [price, setPrice] = useState('');
  const { pending, notice, run } = useItemRequests('market');
  const hover = useItemHover<string>();

  const search = useCallback(
    async (at: number, f: Filters) => {
      if (!npcId) {
        return;
      }
      try {
        const r = await socket.request('marketSearch', searchOf(npcId, f, at));
        setFound(r.market?.listings ?? []);
        setPage(at);
      } catch {
        // the page stays as it was until the next answer; a first look ends empty
        setFound((was) => was ?? []);
      }
    },
    [socket, npcId],
  );
  const loadMine = useCallback(async () => {
    if (!npcId) {
      return;
    }
    try {
      const r = await socket.request('marketMine', { npcId });
      setMine(r.mine?.listings ?? []);
      setWaiting(r.mine?.waiting ?? []);
    } catch {
      // the lists stay as they were until the next answer; a first look ends empty
      setMine((was) => was ?? []);
      setWaiting((was) => was ?? []);
    }
  }, [socket, npcId]);

  useEffect(() => {
    if (tab === 'browse') {
      void search(0, noFilters);
    } else {
      void loadMine();
    }
    // a tab's first look is its own; the filters apply on Search
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, npcId]);

  if (!npcId) {
    return null;
  }

  const set = (patch: Partial<Filters>) => setFilters({ ...filters, ...patch });
  const input = (label: string, key: keyof Filters, narrow = false) => (
    <label className="field market-field">
      {label}
      <input
        className={narrow ? 'market-narrow' : undefined}
        value={filters[key]}
        inputMode={narrow ? 'numeric' : undefined}
        onChange={(e) => set({ [key]: e.target.value })}
      />
    </label>
  );
  const select = (
    label: string,
    key: keyof Filters,
    options: readonly { readonly id: string; readonly label: string }[],
    any = 'Any',
  ) => (
    <label className="field market-field">
      {label}
      <select value={filters[key]} onChange={(e) => set({ [key]: e.target.value })}>
        {any && <option value="">{any}</option>}
        {options.map((o) => (
          <option key={o.id} value={o.id}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  );

  const sellable = tabs.flatMap((t) => slots[t]).filter((it): it is ItemView => it !== null);
  const item = sellable.find((it) => it.itemId === chosen) ?? null;
  const unit = Math.min(Math.max(whole(count), 1), item?.quantity ?? 1);
  const askPrice = whole(price);

  const buy = (l: MarketListing) =>
    run(`buy:${l.listingId}`, async (key) => {
      await socket.request('marketBuy', { idempotencyKey: key, npcId, listingId: l.listingId });
      await search(page, filters);
    });
  const list = () => {
    if (!item || askPrice < 1) {
      return;
    }
    run(`list:${item.itemId}`, async (key) => {
      await socket.request('marketList', {
        idempotencyKey: key,
        npcId,
        itemId: item.itemId,
        quantity: unit,
        price: BigInt(askPrice),
      });
      setChosen(null);
      setPrice('');
      setCount('1');
    });
  };
  const unlist = (l: MarketListing) =>
    run(`unlist:${l.listingId}`, async (key) => {
      await socket.request('marketUnlist', { idempotencyKey: key, npcId, listingId: l.listingId });
      await loadMine();
    });
  const collect = () =>
    run('collect', async (key) => {
      await socket.request('marketCollect', { idempotencyKey: key, npcId });
      await loadMine();
    });

  const listingRow = (l: MarketListing, action: React.ReactNode, note?: string) => (
    <li
      key={l.listingId}
      className="shop-row"
      {...hover.bind(l.listingId, viewOf(l), templateOf(l.template)?.tab === 'equip')}
    >
      <ItemTile template={l.template} quantity={l.quantity} />
      <span className={`shop-name ${starClass(l.template)}`}>
        {itemName(l.template, l.enhancement)} {starMarks(l.template)}
        {note && <span className="muted"> {note}</span>}
      </span>
      <span className="shop-price">
        {gold(l.price)}
        {each(l)}
      </span>
      {action}
    </li>
  );

  const hovered = [...(found ?? []), ...(mine ?? [])].find(
    (l) => l.listingId === hover.hovered?.key,
  );

  return (
    <WorldWindow
      name="market"
      title={npcById(npcId)?.name ?? 'Marketplace'}
      onClose={onClose}
      initialX={MARKET_X}
      initialY={120}
      footer={
        notice && (
          <p className="error" role="alert">
            {notice}
          </p>
        )
      }
    >
      <div className="shop market">
        <div className="shop-head">
          <div className="inventory-tabs" role="tablist">
            {marketTabs.map((t) => (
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
        {tab === 'browse' && (
          <>
            <form
              className="market-filters"
              aria-label="Filters"
              onSubmit={(e) => {
                e.preventDefault();
                void search(0, filters);
              }}
            >
              {input('Name', 'name')}
              {select('Kind', 'kind', kinds)}
              {select(
                'Class',
                'class',
                classChoices.map((c) => ({ id: c, label: c[0]?.toUpperCase() + c.slice(1) })),
              )}
              {input('Level from', 'minLevel', true)}
              {input('to', 'maxLevel', true)}
              {input('Stars from', 'minStars', true)}
              {input('to', 'maxStars', true)}
              {input('Price from', 'minPrice', true)}
              {input('to', 'maxPrice', true)}
              {select(
                'Stat',
                'stat',
                statChoices.map((s) => ({ id: s, label: s.replace('_', ' ') })),
              )}
              {input('at least', 'minStat', true)}
              {input('Enhanced to at least', 'minEnhancement', true)}
              {select('Sort', 'sort', sorts, '')}
              <Button type="submit">Search</Button>
            </form>
            <ul className="shop-rows" aria-label="Listings">
              {found?.map((l) =>
                listingRow(
                  l,
                  <Button
                    aria-label={`Buy ${itemName(l.template, l.enhancement)}`}
                    disabled={l.price > balance || pending.has(`buy:${l.listingId}`)}
                    onClick={() => buy(l)}
                  >
                    Buy
                  </Button>,
                ),
              )}
              {found === null && <li className="muted">Loading…</li>}
              {found?.length === 0 && <li className="muted">Nothing matches.</li>}
            </ul>
            <div className="market-pages">
              <Button
                variant="quiet"
                disabled={page === 0}
                onClick={() => void search(page - 1, filters)}
              >
                Previous
              </Button>
              <span className="muted">Page {page + 1}</span>
              <Button
                variant="quiet"
                disabled={(found?.length ?? 0) < PAGE_SIZE}
                onClick={() => void search(page + 1, filters)}
              >
                Next
              </Button>
            </div>
          </>
        )}
        {tab === 'sell' && (
          <>
            <ul className="shop-rows" aria-label="Your items">
              {sellable.map((it) => (
                <li key={it.itemId} className="shop-row">
                  <ItemTile
                    template={it.template}
                    quantity={it.quantity}
                    tab={isTab(it.tab) ? it.tab : undefined}
                  />
                  <span className={`shop-name ${starClass(it.template)}`}>
                    {itemName(it.template)} {starMarks(it.template)}
                  </span>
                  <Button
                    variant="quiet"
                    aria-label={`Choose ${itemName(it.template)}`}
                    aria-pressed={it.itemId === chosen}
                    onClick={() => {
                      setChosen(it.itemId);
                      setCount(String(it.quantity));
                    }}
                  >
                    Choose
                  </Button>
                </li>
              ))}
              {sellable.length === 0 && <li className="muted">You carry nothing to list.</li>}
            </ul>
            {item && (
              <div className="market-offer">
                <span className={starClass(item.template)}>{itemName(item.template)}</span>
                {item.quantity > 1 && (
                  <label className="field market-field">
                    How many
                    <input
                      className="market-narrow"
                      inputMode="numeric"
                      value={count}
                      onChange={(e) => setCount(e.target.value)}
                    />
                  </label>
                )}
                <label className="field market-field">
                  For the whole listing
                  <input
                    className="market-narrow"
                    inputMode="numeric"
                    value={price}
                    onChange={(e) => setPrice(e.target.value)}
                  />
                </label>
                <Button
                  disabled={askPrice < 1 || pending.has(`list:${item.itemId}`)}
                  onClick={list}
                >
                  List {unit > 1 ? `${unit} ` : ''}for {askPrice.toLocaleString('en-US')} gold
                </Button>
                <p className="muted">A fee is taken from the price when it sells.</p>
              </div>
            )}
          </>
        )}
        {tab === 'mine' && (
          <ul className="shop-rows" aria-label="Your listings">
            {mine?.map((l) =>
              listingRow(
                l,
                l.state === 'open' ? (
                  <Button
                    variant="quiet"
                    aria-label={`Take back ${itemName(l.template)}`}
                    disabled={pending.has(`unlist:${l.listingId}`)}
                    onClick={() => unlist(l)}
                  >
                    Take back
                  </Button>
                ) : null,
                l.state === 'sold' ? `Sold, fee ${gold(l.fee)}` : undefined,
              ),
            )}
            {mine === null && <li className="muted">Loading…</li>}
            {mine?.length === 0 && <li className="muted">You have no listings.</li>}
          </ul>
        )}
        {tab === 'collect' && (
          <>
            <ul className="shop-rows" aria-label="Waiting">
              {waiting?.map((c) => (
                <li key={c.itemId} className="shop-row">
                  <ItemTile template={c.template} quantity={c.quantity} />
                  <span className={`shop-name ${starClass(c.template)}`}>
                    {itemName(c.template)} {starMarks(c.template)}
                  </span>
                </li>
              ))}
              {waiting === null && <li className="muted">Loading…</li>}
              {waiting?.length === 0 && <li className="muted">Nothing is waiting for you.</li>}
            </ul>
            <div className="shop-foot">
              <Button disabled={!waiting?.length || pending.has('collect')} onClick={collect}>
                Collect
              </Button>
            </div>
          </>
        )}
      </div>
      <ItemDetails hovered={hover.hovered} item={hovered ? viewOf(hovered) : null} />
    </WorldWindow>
  );
}
