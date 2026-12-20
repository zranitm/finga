package item

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/idempotency"
)

const (
	scopeTrade  = "item.trade"
	scopeTradeB = "item.trade-b"
)

// TradeItem is an inventory item one side gives, a quantity of it when it is a stack.
type TradeItem struct {
	ItemID   kernel.ItemID
	Quantity int
}

// TradeSide is what one player gives: items from their inventory and gold.
type TradeSide struct {
	Actor Actor
	Items []TradeItem
	Gold  int64
}

func (in TradeRequest) fingerprint() []byte {
	var values []string
	for _, side := range []TradeSide{in.A, in.B} {
		values = append(
			values,
			side.Actor.Character.String(),
			strconv.FormatInt(side.Gold, 10),
			strconv.Itoa(len(side.Items)),
		)
		for _, it := range side.Items {
			values = append(values, it.ItemID.String(), strconv.Itoa(it.Quantity))
		}
	}
	return idempotency.Fingerprint("item.trade/1", values...)
}

// check refuses a swap that is no trade of two players, or holds an item twice, more than slots items to a side, or gold below 0; a side that gives nothing is fine, as long as the other gives something.
func (in TradeRequest) check(slots int) error {
	if in.A.Actor.Character == in.B.Actor.Character {
		return kernel.ErrBadBatchSize
	}
	if len(in.A.Items)+len(in.B.Items) == 0 && in.A.Gold+in.B.Gold == 0 {
		return kernel.ErrBadBatchSize
	}
	seen := map[kernel.ItemID]bool{}
	for _, side := range []TradeSide{in.A, in.B} {
		if side.Gold < 0 {
			return kernel.ErrBadAmount
		}
		if len(side.Items) > slots {
			return kernel.ErrBadBatchSize
		}
		for _, it := range side.Items {
			if it.Quantity < 1 {
				return kernel.ErrBadQuantity
			}
			if seen[it.ItemID] {
				return kernel.ErrBadBatchSize
			}
			seen[it.ItemID] = true
		}
	}
	return nil
}

// Trade swaps what two players offered, each side's items and gold to the other, in one transaction under the trade's key: it all happens or nothing does, and a retry answers both sides again without moving anything. A side with no room for what comes in, an item that is worn or no longer there, or gold the wallet no longer holds refuses the whole trade.
func (m *Module) Trade(ctx context.Context, r TradeRequest) (Traded, error) {
	if err := checkKey(r.Key); err != nil {
		return Traded{}, err
	}
	a, b, err := m.tradeOnce(ctx, r)
	return Traded{A: a, B: b}, err
}

// tradeOnce is the swap, on a checked request. swaps what two players offered in one transaction: each side's items move to the other's inventory and their gold to the other's wallet, or nothing happens. Both inventories are locked in character order, so two trades or a trade and another call never wait on each other in a circle; an item that is worn, listed, sold or another's is not found for its side. Each side must have room for what comes in; a slot a whole item leaves is free for what takes its place, so a swap goes in the order the slots free up, and two full tabs that only swap are refused.
// The reply of side A is stored under A's account and B's under B's, so a retry of the same trade answers both without moving anything again.
func (m *Module) tradeOnce(ctx context.Context, in TradeRequest) (Changes, Changes, error) {
	if err := in.check(m.content.Economy().Trade.Slots); err != nil {
		return Changes{}, Changes{}, err
	}
	var resA, resB Changes
	err := m.store.InTx(ctx, func(tx Tx) error {
		var forB Changes
		var err error
		resA, err = tx.RunOnce(ctx, in.A.Actor.Account, scopeTrade, in.Key, in.fingerprint(), func() (Changes, error) {
			a, b, err := m.trade(ctx, tx, in)
			forB = b
			return a, err
		})
		if err != nil {
			return err
		}
		resB, err = tx.RunOnce(
			ctx,
			in.B.Actor.Account,
			scopeTradeB,
			in.Key,
			in.fingerprint(),
			func() (Changes, error) { return forB, nil },
		)
		return err
	})
	if err != nil {
		return Changes{}, Changes{}, err
	}
	return resA, resB, nil
}

// swap is one side of a trade as it is worked out.
type swap struct {
	side TradeSide
	inv  []model.Item // as the rows stand now: the items it holds, whole items having left it as they are handed
	res  Changes
}

func (m *Module) trade(ctx context.Context, tx Tx, in TradeRequest) (Changes, Changes, error) {
	sides := [2]*swap{{side: in.A}, {side: in.B}}
	order := []*swap{sides[0], sides[1]}
	slices.SortFunc(order, func(x, y *swap) int {
		return strings.Compare(x.side.Actor.Character.String(), y.side.Actor.Character.String())
	})
	for _, w := range order { // the inventories in character order; a shop sale or a listing of one of these items waits for this trade
		inv, err := m.lockInventory(ctx, tx, w.side.Actor.Character)
		if err != nil {
			return Changes{}, Changes{}, err
		}
		w.inv = inv
	}
	id, now := keyID(in.Key), time.Now()
	cause := model.Cause{Type: model.CauseTrade, ID: id}
	var pending []transfer
	for k, w := range sides {
		for _, offered := range w.side.Items {
			it, err := tx.LockOwnedItem(ctx, offered.ItemID, w.side.Actor.Character)
			// a worn item is ErrItemWorn; one listed, sold or another's is not found
			if err != nil {
				return Changes{}, Changes{}, err
			}
			if offered.Quantity > it.Quantity {
				return Changes{}, Changes{}, kernel.ErrBadQuantity
			}
			t := transfer{from: w, to: sides[1-k], item: it}
			if offered.Quantity < it.Quantity { // the part of a stack is an item of its own; the rest stays in its slot
				if t.item, err = m.splitOff(ctx, tx, w, it, offered.Quantity, cause, now); err != nil {
					return Changes{}, Changes{}, err
				}
				t.part = true
			}
			pending = append(pending, t)
		}
	}
	// A slot a whole item leaves is free for the other side's item to take, so a swap goes in the order the slots free up; when neither can go first, both tabs are full.
	for len(pending) > 0 {
		var stuck []transfer
		var full error
		for _, t := range pending {
			err := m.arrive(ctx, tx, t, cause, now)
			if err != nil {
				if !isFull(err) {
					return Changes{}, Changes{}, err
				}
				full = &kernel.Lacks{Character: t.to.side.Actor.Character, Err: err}
				stuck = append(stuck, t)
			}
		}
		if len(stuck) == len(pending) {
			return Changes{}, Changes{}, full
		}
		pending = stuck
	}
	if err := m.moveGold(ctx, tx, sides, order, id); err != nil {
		return Changes{}, Changes{}, err
	}
	for _, w := range sides {
		var err error
		if w.res, err = revised(ctx, tx, w.side.Actor.Character, w.res, nil); err != nil {
			return Changes{}, Changes{}, err
		}
	}
	return sides[0].res, sides[1].res, nil
}

// transfer is one item on its way from one side to the other: a whole item, or the part of a stack split off.
type transfer struct {
	from, to *swap
	item     model.Item
	part     bool
}

func isFull(err error) bool {
	return errors.Is(err, kernel.ErrEquipTabFull) || errors.Is(err, kernel.ErrUseTabFull) ||
		errors.Is(err, kernel.ErrEtcTabFull)
}

// splitOff takes quantity of a stack into an item of its own, which has no slot yet; the rest stays where it was.
func (m *Module) splitOff(
	ctx context.Context,
	tx Tx,
	w *swap,
	it model.Item,
	quantity int,
	cause model.Cause,
	now time.Time,
) (model.Item, error) {
	owner := w.side.Actor.Character
	rest, err := splitStack(ctx, tx, it, quantity, owner, cause, now)
	if err != nil {
		return model.Item{}, err
	}
	for k := range w.inv {
		if w.inv[k].ID == it.ID {
			w.inv[k].Quantity = rest
			w.res.Changed = append(w.res.Changed, model.SlotOf(w.inv[k]))
		}
	}
	return model.Item{ID: kernel.NewItemID(), TemplateID: it.TemplateID, Quantity: quantity}, nil
}

// arrive puts a transfer's item in the first free slot of its tab in the receiver's inventory, as it stands now, and logs the trade: a whole item's row changes hands, the part of a stack is a new row; the tab having no room is its tab's full error, and nothing is written.
func (m *Module) arrive(ctx context.Context, tx Tx, t transfer, cause model.Cause, now time.Time) error {
	tmpl, ok := m.content.Item(t.item.TemplateID)
	if !ok {
		return kernel.ErrUnknownItem
	}
	slot, free := model.FreeSlot(t.to.inv, tmpl.Tab)
	if !free {
		return model.TabFull(tmpl.Tab)
	}
	from, to := t.from.side.Actor.Character, t.to.side.Actor.Character
	given := t.item
	if t.part {
		given.Owner, given.Tab, given.Slot = to, tmpl.Tab, slot
		if err := tx.InsertItem(ctx, given); err != nil {
			return err
		}
		if err := tx.AppendEvent(
			ctx,
			model.Event{
				ItemID:        given.ID,
				Kind:          model.EventCreated,
				QuantityDelta: given.Quantity,
				FromOwner:     &from,
				ToOwner:       &to,
				Cause:         cause,
				OccurredAt:    now,
			},
		); err != nil {
			return err
		}
	} else {
		if err := tx.HandItem(ctx, given.ID, to, tmpl.Tab, slot); err != nil {
			return err
		}
		t.from.res.Changed = append(t.from.res.Changed, model.Slot{Tab: given.Tab, Slot: given.Slot})
		t.from.inv = slices.DeleteFunc(t.from.inv, func(x model.Item) bool { return x.ID == given.ID })
	}
	if err := tx.AppendEvent(
		ctx,
		model.Event{
			ItemID:     given.ID,
			Kind:       model.EventTraded,
			FromOwner:  &from,
			ToOwner:    &to,
			Cause:      cause,
			OccurredAt: now,
		},
	); err != nil {
		return err
	}
	given.Owner, given.Tab, given.Slot = to, tmpl.Tab, slot
	t.to.inv = append(t.to.inv, given)
	t.to.res.Changed = append(t.to.res.Changed, model.SlotOf(given))
	return nil
}

// moveGold debits each giving side, then credits the other, each in character order, so the gold a side offered must be in its wallet before any it is given counts; it leaves each side's Wallet as its net change.
func (m *Module) moveGold(ctx context.Context, tx Tx, sides [2]*swap, order []*swap, id uuid.UUID) error {
	net := map[kernel.CharacterID]*model.Wallet{}
	move := func(w *swap, amount int64, credit bool) error {
		if amount == 0 {
			return nil
		}
		owner := w.side.Actor.Character
		in := GoldRequest{Amount: amount, Cause: model.GoldTrade, CauseID: id}
		var got Changes
		var err error
		if credit {
			got, err = m.credit(ctx, tx, owner, in)
		} else {
			got, err = m.debit(ctx, tx, owner, in)
		}
		if err != nil {
			if !credit && errors.Is(err, kernel.ErrNotEnoughGold) {
				return &kernel.Lacks{Character: owner, Err: err}
			}
			return err
		}
		if net[owner] == nil {
			net[owner] = &model.Wallet{}
		}
		n := net[owner]
		n.Balance, n.Revision = got.Wallet.Balance, got.Wallet.Revision
		n.Delta += got.Wallet.Delta
		return nil
	}
	for _, w := range order {
		if err := move(w, w.side.Gold, false); err != nil {
			return err
		}
	}
	for _, w := range order {
		if err := move(w, sides[0].side.Gold+sides[1].side.Gold-w.side.Gold, true); err != nil {
			return err
		}
	}
	for _, w := range sides {
		w.res.Wallet = net[w.side.Actor.Character]
	}
	return nil
}

// TradeRequest is the swap of a direct trade, under the trade's key.
type TradeRequest struct {
	Key  string
	A, B TradeSide
}

// Traded is what a trade changed for each side.
type Traded struct {
	A, B Result
}
