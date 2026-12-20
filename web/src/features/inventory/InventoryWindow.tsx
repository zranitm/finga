// Only InventoryChanged moves an item; a timed-out move retries with the same idempotency key.
import { useState } from 'react';
import type { DragEvent } from 'react';

import { Button } from '@/components/Button';
import { Modal } from '@/components/Modal';
import { carried, carry } from '@/features/shared/drag';
import { Gold } from '@/features/shared/Gold';
import { ItemDetails, useItemHover } from '@/features/shared/ItemHover';
import { itemName, starClass, starMarks, starsOf } from '@/features/shared/items';
import { ItemTile, ItemTileContent } from '@/features/shared/ItemTile';
import { useItemRequests } from '@/features/shared/useItemRequests';
import { WorldWindow } from '@/features/shared/WorldWindow';
import type { GameSocket } from '@/net/socket';
import { pieceOfItem, wearableBy } from '@/progression/pieces';
import type { Piece } from '@/progression/pieces';
import { healOf, missing, restores } from '@/progression/potions';
import { ERR, errorText } from '@/protocol/errors';
import type { ItemView } from '@/protocol/messages';
import { character } from '@/state/character';
import { combatLog } from '@/state/combat-log';
import { SLOTS_PER_TAB, inventory, isTab, tabs } from '@/state/inventory';
import type { Tab } from '@/state/inventory';
import { heldItemIds, trade } from '@/state/trade';
import { ui } from '@/state/ui';
import { wardrobe } from '@/state/wardrobe';

export interface InventoryWindowProps {
  readonly socket: Pick<GameSocket, 'request'>;
  readonly onClose: () => void;
}

const tabLabels: Readonly<Record<Tab, string>> = { equip: 'Equip', use: 'Use', etc: 'Etc' };

const DISCARD_MANY = 'discard-many'; // the one batch discard's pending request
const VALUABLE_STARS = 4; // a discard of an item this many stars or more names it in its confirm
const TILES_SHOWN = 8; // the batch confirm draws this many tiles, then "+N more"

/** The batch confirm's question: how many items; the tiles above it show which. */
function discardQuestion(items: readonly ItemView[]): string {
  return `Discard ${items.length} ${items.length === 1 ? 'item' : 'items'}?`;
}

/** The items of a discard worth a second look: four stars or more. */
const valuable = (items: readonly ItemView[]): ItemView[] =>
  items.filter((it) => starsOf(it.template) >= VALUABLE_STARS);

/** Names each valuable item a confirm is about, with its stars; nothing when it has none. */
function ValuableNames({ items }: { readonly items: readonly ItemView[] }) {
  const named = valuable(items);
  if (named.length === 0) return null;
  return (
    <ul className="confirm-valuable">
      {named.map((it) => (
        <li key={it.itemId} className={starClass(it.template)}>
          {starMarks(it.template)} {itemName(it.template, it.enhancement)}
        </li>
      ))}
    </ul>
  );
}

/** The single discard's question: the tile above shows which item, and ValuableNames adds a valuable one's name. */
const discardOne = (item: ItemView): string =>
  item.quantity > 1 ? `Discard these ${item.quantity}?` : 'Discard this item?';

/** The item a confirm is about: its tile alone, with its rarity border and quantity. */
function ConfirmItem({ item }: { readonly item: ItemView }) {
  return (
    <div className="confirm-item">
      <ItemTile
        template={item.template}
        quantity={item.quantity}
        tab={isTab(item.tab) ? item.tab : undefined}
      />
    </div>
  );
}

export function InventoryWindow({ socket, onClose }: InventoryWindowProps) {
  const slots = inventory.use((s) => s.slots);
  const [tab, setTab] = useState<Tab>('equip');
  const [selected, setSelected] = useState<string | null>(null);
  const [dragging, setDragging] = useState<ItemView | null>(null);
  const [confirmDiscard, setConfirmDiscard] = useState<ItemView | null>(null);
  const [ticking, setTicking] = useState(false);
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set());
  const [confirmMany, setConfirmMany] = useState(false);
  const [confirmAdd, setConfirmAdd] = useState<{ item: ItemView; piece: Piece } | null>(null);
  const cls = character.use((s) => s.character?.class ?? '');
  const collected = wardrobe.use((s) => s.collected);
  const { pending, notice, setNotice, run, retry } = useItemRequests('inventory');
  const hover = useItemHover<{ tab: Tab; slot: number }>();
  const held = heldItemIds(
    trade.use((s) => s.trade),
    character.use((s) => s.character?.id),
  );

  const move = (item: ItemView, toTab: Tab, slot: number) => {
    if (toTab !== item.tab) {
      setNotice('Items stay in their tab.');
      return;
    }
    if (slot === item.slot || pending.has(item.itemId)) {
      return;
    }
    run(item.itemId, (key) =>
      socket.request('inventoryMove', {
        idempotencyKey: key,
        itemId: item.itemId,
        tab: toTab,
        slot,
      }),
    );
  };

  const discard = (item: ItemView) => {
    setConfirmDiscard(null);
    setSelected(null);
    run(item.itemId, (key) =>
      socket.request('inventoryDiscard', {
        idempotencyKey: key,
        itemId: item.itemId,
        quantity: item.quantity,
      }),
    );
  };

  const batch = pending.get(DISCARD_MANY);
  const tickedItems = slots[tab].filter((it): it is ItemView => !!it && ticked.has(it.itemId));
  const tickable = slots[tab].filter((it): it is ItemView => !!it && !pending.has(it.itemId));
  const allTicked = tickable.length > 0 && tickable.every((it) => ticked.has(it.itemId));

  const untick = () => {
    setTicked(new Set());
    setConfirmMany(false);
  };

  const leaveTicking = () => {
    setTicking(false);
    untick();
  };

  /** Ticks or unticks an item, unless it or a batch is on its way. */
  const toggle = (item: ItemView) => {
    if (batch || pending.has(item.itemId)) {
      return;
    }
    setConfirmMany(false);
    setTicked((prev) => {
      const next = new Set(prev);
      if (!next.delete(item.itemId)) {
        next.add(item.itemId);
      }
      return next;
    });
  };

  /** Ticks every item on the tab but those on their way, or, once all are, none. */
  const tickAll = () => {
    if (batch) {
      return;
    }
    setConfirmMany(false);
    setTicked(allTicked ? new Set() : new Set(tickable.map((it) => it.itemId)));
  };

  /** Discards the ticked items whole in one request, all of them or none; once done, select mode ends. */
  const discardMany = (items: readonly ItemView[]) => {
    setConfirmMany(false);
    const itemIds = items.map((it) => it.itemId);
    run(DISCARD_MANY, (key) =>
      socket.request('inventoryDiscardMany', { idempotencyKey: key, itemIds }).then(leaveTicking),
    );
  };

  /** Wears an Equip-tab item; the server picks its slot, swapping out what is there. */
  const equip = (item: ItemView) => {
    if (item.tab !== 'equip' || pending.has(item.itemId)) {
      return;
    }
    run(item.itemId, (key) =>
      socket.request('equip', { idempotencyKey: key, itemId: item.itemId }),
    );
  };

  /** Drinks a potion; one with nothing to restore is refused here as the world would refuse it. */
  const drink = (item: ItemView) => {
    const c = character.getState().character;
    if (!c || !healOf(item.template) || pending.has(item.itemId)) {
      return;
    }
    if (missing(c) === 0) {
      setNotice(errorText(ERR.HP_FULL));
      return;
    }
    const restored = restores(item.template, c);
    run(item.itemId, (key) =>
      socket
        .request('useItem', { idempotencyKey: key, itemId: item.itemId, template: item.template })
        .then(() => combatLog.getState().drank(item.template, restored)),
    );
  };

  /** Takes off what an equip slot holds, into slot when it is in the Equip tab, else the first free one. */
  const unequip = (equipSlot: string, slot: number | undefined) => {
    if (pending.has(equipSlot)) {
      return;
    }
    run(equipSlot, (key) =>
      socket.request('unequip', {
        idempotencyKey: key,
        equipSlot,
        ...(slot === undefined ? {} : { toSlot: slot }),
      }),
    );
  };

  const onDrop = (e: DragEvent, slot: number) => {
    e.preventDefault();
    if (dragging) {
      move(dragging, tab, slot);
      setDragging(null);
      return;
    }
    const d = carried(e);
    if (d?.from === 'worn') {
      unequip(d.equipSlot, tab === 'equip' ? slot : undefined);
    }
  };

  /** Adds the piece an item holds to the wardrobe, the item used up; PiecesAdded tells the wardrobe. */
  const addToWardrobe = (item: ItemView) => {
    setConfirmAdd(null);
    run(item.itemId, (key) =>
      socket.request('addToWardrobe', { idempotencyKey: key, itemId: item.itemId }),
    );
  };

  /** Opens the wardrobe with the piece tried on. */
  const preview = (piece: Piece) => {
    wardrobe.getState().preview(piece.id);
    ui.getState().openWindow('wardrobe');
  };

  const selectedItem = selected ? (slots[tab].find((it) => it?.itemId === selected) ?? null) : null;
  const selectedPiece = selectedItem ? pieceOfItem(selectedItem.template) : undefined;
  const selectedPending = selected ? pending.get(selected) : undefined;
  const shownPending = selectedPending ?? (ticking ? batch : undefined);

  return (
    <WorldWindow
      name="inventory"
      title="Inventory"
      onClose={onClose}
      initialX={610}
      initialY={80}
      footer={
        <>
          {(notice ?? shownPending?.error) && (
            <p className="error" role="alert">
              {notice ?? shownPending?.error}
            </p>
          )}
          <Gold className="inventory-gold" />
        </>
      }
    >
      <div className="inventory">
        <div className="inventory-head">
          <div className="inventory-tabs" role="tablist">
            {tabs.map((t) => (
              <button
                key={t}
                type="button"
                role="tab"
                aria-selected={t === tab}
                className={`btn btn-quiet${t === tab ? ' tab-active' : ''}`}
                onClick={() => {
                  setTab(t);
                  setSelected(null);
                  untick();
                }}
              >
                {tabLabels[t]}
              </button>
            ))}
          </div>
          {ticking ? (
            <Button variant="quiet" onClick={leaveTicking}>
              Cancel
            </Button>
          ) : (
            <Button
              variant="quiet"
              onClick={() => {
                setTicking(true);
                setSelected(null);
                setConfirmDiscard(null);
              }}
            >
              Select
            </Button>
          )}
        </div>
        <div className="inventory-grid" role="grid" aria-label={`${tabLabels[tab]} items`}>
          {Array.from({ length: SLOTS_PER_TAB }, (_, slot) => {
            const item = slots[tab][slot] ?? null;
            const isTicked = item !== null && ticked.has(item.itemId);
            const isPending = item
              ? pending.has(item.itemId) || (isTicked && batch !== undefined && !batch.retryable)
              : false;
            return (
              <button
                key={slot}
                type="button"
                role="gridcell"
                aria-label={
                  item
                    ? `${itemName(item.template, item.enhancement)} x${item.quantity}`
                    : `empty slot ${slot + 1}`
                }
                aria-busy={isPending}
                aria-selected={ticking && item ? isTicked : undefined}
                className={`slot${item ? ` slot-${item.tab} ${starClass(item.template)}` : ''}${isPending ? ' slot-pending' : ''}${
                  item?.itemId === selected ? ' slot-selected' : ''
                }${isTicked ? ' slot-ticked' : ''}${item && held.has(item.itemId) ? ' slot-held' : ''}`}
                draggable={item !== null && !isPending && !ticking}
                {...hover.bind({ tab, slot }, item, tab === 'equip')}
                onDragStart={(e) => {
                  hover.clear();
                  setDragging(item);
                  if (item) {
                    carry(e, { from: 'inventory', itemId: item.itemId });
                  }
                }}
                onDragEnd={() => setDragging(null)}
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => onDrop(e, slot)}
                onClick={() => {
                  if (!ticking) {
                    setSelected(item ? item.itemId : null);
                  } else if (item) {
                    toggle(item);
                  }
                }}
                onDoubleClick={() => {
                  if (ticking) {
                    return;
                  }
                  if (item?.tab === 'equip') {
                    equip(item);
                  } else if (item?.tab === 'use') {
                    drink(item);
                  }
                }}
              >
                {item && (
                  <>
                    {ticking && (
                      <span className="slot-tick" aria-hidden="true">
                        {isTicked ? '✓' : ''}
                      </span>
                    )}
                    <ItemTileContent template={item.template} quantity={item.quantity} />
                  </>
                )}
              </button>
            );
          })}
        </div>
        {selectedItem && (
          <div className="inventory-detail">
            <span>
              {itemName(selectedItem.template, selectedItem.enhancement)}
              {selectedItem.quantity > 1 ? ` x${selectedItem.quantity}` : ''}
            </span>
            {selectedPending?.retryable ? (
              <Button variant="quiet" onClick={() => retry(selectedItem.itemId)}>
                Retry
              </Button>
            ) : (
              <>
                {selectedPiece && (
                  <>
                    <Button
                      variant="quiet"
                      disabled={!wearableBy(selectedPiece, cls)}
                      onClick={() => preview(selectedPiece)}
                    >
                      Preview
                    </Button>
                    <Button
                      disabled={selectedPending !== undefined || !!collected?.has(selectedPiece.id)}
                      onClick={() => setConfirmAdd({ item: selectedItem, piece: selectedPiece })}
                    >
                      Add to wardrobe
                    </Button>
                    {collected?.has(selectedPiece.id) && (
                      <span className="muted">Already in your wardrobe</span>
                    )}
                    {!wearableBy(selectedPiece, cls) && (
                      <span className="muted">Your class can’t carry it</span>
                    )}
                  </>
                )}
                {healOf(selectedItem.template) && (
                  <Button
                    disabled={selectedPending !== undefined}
                    onClick={() => drink(selectedItem)}
                  >
                    Use
                  </Button>
                )}
                <Button
                  variant="danger"
                  disabled={selectedPending !== undefined}
                  onClick={() => setConfirmDiscard(selectedItem)}
                >
                  Discard
                </Button>
              </>
            )}
          </div>
        )}
        {ticking && (
          <div className="inventory-detail">
            <span>Click items to tick them.</span>
            <Button
              variant="quiet"
              disabled={tickable.length === 0 || batch !== undefined}
              onClick={tickAll}
            >
              {allTicked ? 'Clear' : 'Select all'}
            </Button>
            {batch?.retryable ? (
              <Button variant="quiet" onClick={() => retry(DISCARD_MANY)}>
                Retry
              </Button>
            ) : (
              <Button
                variant="danger"
                disabled={tickedItems.length === 0 || batch !== undefined}
                onClick={() => setConfirmMany(true)}
              >
                Discard {tickedItems.length} {tickedItems.length === 1 ? 'item' : 'items'}
              </Button>
            )}
          </div>
        )}
      </div>
      {confirmMany && tickedItems.length > 0 && (
        <Modal title="Discard items" onClose={() => setConfirmMany(false)}>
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
          <ValuableNames items={tickedItems} />
          <p>{discardQuestion(tickedItems)}</p>
          <div className="confirm-buttons">
            <Button variant="danger" onClick={() => discardMany(tickedItems)}>
              Yes, discard
            </Button>
            <Button variant="quiet" onClick={() => setConfirmMany(false)}>
              Keep
            </Button>
          </div>
        </Modal>
      )}
      {confirmAdd && (
        <Modal title="Add to wardrobe" onClose={() => setConfirmAdd(null)}>
          <ConfirmItem item={confirmAdd.item} />
          <p>Add {confirmAdd.piece.name} to your wardrobe? It can’t be traded after.</p>
          <div className="confirm-buttons">
            <Button onClick={() => addToWardrobe(confirmAdd.item)}>Yes, add</Button>
            <Button variant="quiet" onClick={() => setConfirmAdd(null)}>
              Keep
            </Button>
          </div>
        </Modal>
      )}
      {confirmDiscard && (
        <Modal title="Discard" onClose={() => setConfirmDiscard(null)}>
          <ConfirmItem item={confirmDiscard} />
          <ValuableNames items={[confirmDiscard]} />
          <p>{discardOne(confirmDiscard)}</p>
          <div className="confirm-buttons">
            <Button variant="danger" onClick={() => discard(confirmDiscard)}>
              Yes, discard
            </Button>
            <Button variant="quiet" onClick={() => setConfirmDiscard(null)}>
              Keep
            </Button>
          </div>
        </Modal>
      )}
      <ItemDetails
        hovered={hover.hovered}
        item={hover.hovered ? (slots[hover.hovered.key.tab][hover.hovered.key.slot] ?? null) : null}
      />
    </WorldWindow>
  );
}
