package item

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/idempotency"
	"finga/pkg/uuidv7"
)

const (
	scopeShopBuy  = "item.shop-buy"
	scopeShopSell = "item.shop-sell"
	scopeBuyBack  = "item.buy-back"
)

func (in ShopBuyRequest) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.shop-buy/1", c.String(), in.TemplateID, strconv.Itoa(in.Quantity))
}

func (in ShopSellRequest) fingerprint(c kernel.CharacterID) []byte {
	values := []string{c.String()}
	for _, id := range in.ItemIDs {
		values = append(values, id.String())
	}
	return idempotency.Fingerprint("item.shop-sell/1", values...)
}

func (in BuyBackRequest) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.buy-back/1", c.String(), in.Sale.String())
}

// ShopBuy buys quantity of a template from a shop at its price; the caller checked that the shop sells it.
func (m *Module) ShopBuy(ctx context.Context, actor Actor, in ShopBuyRequest) (Result, error) {
	if err := checkKey(in.Key); err != nil {
		return Result{}, err
	}
	tmpl, ok := m.content.Item(in.TemplateID)
	switch {
	case !ok:
		return Changes{}, kernel.ErrUnknownItem
	case in.Quantity < 1 || in.Quantity > tmpl.MaxStack:
		return Changes{}, kernel.ErrBadQuantity
	}
	var stats *progression.ItemStats
	if tmpl.Tab == gamedata.Equip {
		lowest := progression.Lowest(tmpl.Rolls)
		stats = &lowest
	}
	cost := tmpl.Price * int64(in.Quantity)
	var res Changes
	err := m.store.InTx(ctx, func(tx Tx) error {
		var err error
		res, err = tx.RunOnce(
			ctx,
			actor.Account,
			scopeShopBuy,
			in.Key,
			in.fingerprint(actor.Character),
			func() (Changes, error) {
				res, err := m.add(
					ctx,
					tx,
					actor.Character,
					tmpl,
					in.Quantity,
					stats,
					model.Cause{Type: model.CauseShop, ID: keyID(in.Key)},
				) // the inventory's lock, then the wallet's
				if err != nil {
					return Changes{}, err
				}
				paid, err := m.debit(
					ctx,
					tx,
					actor.Character,
					GoldRequest{Amount: cost, Cause: model.GoldShop, CauseID: keyID(in.Key)},
				)
				if err != nil {
					return Changes{}, err
				}
				res.Wallet = paid.Wallet
				return revised(ctx, tx, actor.Character, res, nil)
			},
		)
		return err
	})
	return m.settled(actor, res, err, causeShop)
}

// ShopSell sells whole items or stacks to a shop for a share of their price, all of them or none.
func (m *Module) ShopSell(ctx context.Context, actor Actor, in ShopSellRequest) (Result, error) {
	if err := checkKey(in.Key); err != nil {
		return Result{}, err
	}
	if len(in.ItemIDs) == 0 || len(in.ItemIDs) > model.SlotsPerTab {
		return Changes{}, kernel.ErrBadBatchSize
	}
	in.ItemIDs = slices.Clone(in.ItemIDs)
	slices.SortFunc(in.ItemIDs, func(a, b kernel.ItemID) int { return strings.Compare(a.String(), b.String()) })
	if len(slices.Compact(slices.Clone(in.ItemIDs))) != len(in.ItemIDs) {
		return Changes{}, kernel.ErrBadBatchSize
	}
	var res Changes
	err := m.store.InTx(ctx, func(tx Tx) error {
		var err error
		res, err = tx.RunOnce(
			ctx,
			actor.Account,
			scopeShopSell,
			in.Key,
			in.fingerprint(actor.Character),
			func() (Changes, error) {
				res, err := m.shopSell(ctx, tx, actor.Character, in)
				return revised(ctx, tx, actor.Character, res, err)
			},
		)
		return err
	})
	return m.settled(actor, res, err, causeShop)
}

func (m *Module) shopSell(
	ctx context.Context,
	tx Tx,
	owner kernel.CharacterID,
	in ShopSellRequest,
) (Changes, error) {
	if _, err := m.lockInventory(
		ctx,
		tx,
		owner,
	); err != nil { // the inventory's lock first, then the sales', then the wallet's, as a buy-back takes them
		return Changes{}, err
	}
	key, now := keyID(in.Key), time.Now()
	econ := m.content.Economy()
	var res Changes
	var total int64
	for _, id := range in.ItemIDs {
		it, err := tx.LockOwnedItem(ctx, id, owner) // a worn item is model.ErrItemWorn
		if err != nil {
			return Changes{}, err
		}
		tmpl, ok := m.content.Item(it.TemplateID)
		if !ok {
			return Changes{}, kernel.ErrUnknownItem
		}
		price := econ.SellPrice(tmpl) * int64(it.Quantity)
		cause := model.Cause{Type: model.CauseShop, ID: key}
		if err := tx.AppendEvent(
			ctx,
			model.Event{
				ItemID:        it.ID,
				Kind:          model.EventSold,
				QuantityDelta: -it.Quantity,
				FromOwner:     &owner,
				Cause:         cause,
				OccurredAt:    now,
			},
		); err != nil {
			return Changes{}, err
		}
		if err := tx.RecordSale(
			ctx,
			model.ShopSale{
				ID:       uuidv7.New(),
				Key:      key,
				Owner:    owner,
				Item:     it.ID,
				Template: it.TemplateID,
				Quantity: it.Quantity,
				Price:    price,
				SoldAt:   now,
			},
		); err != nil {
			return Changes{}, err
		}
		if err := tx.DestroyItem(ctx, it.ID); err != nil {
			return Changes{}, err
		}
		res.Changed = append(res.Changed, model.Slot{Tab: it.Tab, Slot: it.Slot})
		total += price
	}
	if err := tx.TrimSales(ctx, owner, econ.Buyback); err != nil {
		return Changes{}, err
	}
	paid, err := m.credit(ctx, tx, owner, GoldRequest{Amount: total, Cause: model.GoldShop, CauseID: key})
	if err != nil {
		return Changes{}, err
	}
	res.Wallet = paid.Wallet
	return res, nil
}

// BuyBack takes back an item sold, for the price the shop paid.
func (m *Module) BuyBack(ctx context.Context, actor Actor, in BuyBackRequest) (Result, error) {
	if err := checkKey(in.Key); err != nil {
		return Result{}, err
	}
	var res Changes
	err := m.store.InTx(ctx, func(tx Tx) error {
		var err error
		res, err = tx.RunOnce(
			ctx,
			actor.Account,
			scopeBuyBack,
			in.Key,
			in.fingerprint(actor.Character),
			func() (Changes, error) {
				res, err := m.buyBack(ctx, tx, actor.Character, in.Sale)
				return revised(ctx, tx, actor.Character, res, err)
			},
		)
		return err
	})
	return m.settled(actor, res, err, causeShop)
}

func (m *Module) buyBack(
	ctx context.Context,
	tx Tx,
	owner kernel.CharacterID,
	sale uuid.UUID,
) (Changes, error) {
	if _, err := m.lockInventory(ctx, tx, owner); err != nil {
		return Changes{}, err
	}
	sold, err := tx.LockOpenSale(ctx, sale, owner)
	if err != nil {
		return Changes{}, err
	}
	tmpl, ok := m.content.Item(sold.Template)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	cause := model.Cause{Type: model.CauseShop, ID: sold.ID}
	var res Changes
	if tmpl.MaxStack > 1 {
		res, err = m.add(ctx, tx, owner, tmpl, sold.Quantity, nil, cause)
	} else {
		res, err = m.restore(ctx, tx, owner, tmpl, sold, cause)
	}
	if err != nil {
		return Changes{}, err
	}
	paid, err := m.debit(ctx, tx, owner, GoldRequest{Amount: sold.Price, Cause: model.GoldShop, CauseID: sold.ID})
	if err != nil {
		return Changes{}, err
	}
	res.Wallet = paid.Wallet
	if err := tx.CloseSale(ctx, sold.ID, model.SaleBoughtBack); err != nil {
		return Changes{}, err
	}
	return res, nil
}

// restore gives back the very item that was sold, a piece of equipment that is not stacked: its roll and its level are the row's own, destroyed not deleted, so it is what it was.
func (m *Module) restore(
	ctx context.Context,
	tx Tx,
	owner kernel.CharacterID,
	tmpl gamedata.Item,
	sold model.ShopSale,
	cause model.Cause,
) (Changes, error) {
	inv, err := m.lockInventory(ctx, tx, owner)
	if err != nil {
		return Changes{}, err
	}
	slot, ok := model.FreeSlot(inv, tmpl.Tab)
	if !ok {
		return Changes{}, model.TabFull(tmpl.Tab)
	}
	if err := tx.RestoreItem(ctx, sold.Item, tmpl.Tab, slot, sold.Quantity); err != nil {
		return Changes{}, err
	}
	stats, err := tx.ItemRoll(ctx, sold.Item)
	if err != nil {
		return Changes{}, err
	}
	it := model.Item{
		ID:         sold.Item,
		TemplateID: tmpl.ID,
		Owner:      owner,
		Tab:        tmpl.Tab,
		Slot:       slot,
		Quantity:   sold.Quantity,
		Stats:      stats,
	}
	now := time.Now()
	if err := tx.AppendEvent(
		ctx,
		model.Event{
			ItemID:        it.ID,
			Kind:          model.EventCreated,
			QuantityDelta: it.Quantity,
			ToOwner:       &owner,
			Cause:         cause,
			OccurredAt:    now,
		},
	); err != nil {
		return Changes{}, err
	}
	return Changes{Changed: []model.Slot{model.SlotOf(it)}}, nil
}

// Sales lists what the character may buy back, newest first.
func (m *Module) Sales(ctx context.Context, owner kernel.CharacterID) ([]Sale, error) {
	found, err := m.store.OpenSales(ctx, owner, m.content.Economy().Buyback)
	out := make([]Sale, 0, len(found))
	for _, s := range found {
		out = append(out, Sale{ID: s.ID, Template: s.Template, Quantity: s.Quantity, Price: s.Price, Stats: s.Stats})
	}
	return out, err
}

// ClearBuyBack empties the character's buy-back list, as at log-out and login.
func (m *Module) ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error {
	return m.store.ClearSales(ctx, owner)
}
