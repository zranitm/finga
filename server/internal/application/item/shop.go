package item

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/idempotency"
	"finga/pkg/uuidv7"
)

const (
	scopeShopBuy  = "item.shop-buy"
	scopeShopSell = "item.shop-sell"
	scopeBuyBack  = "item.buy-back"
)

// ShopBuyInput buys Quantity of a template from a shop at its price; the world checks that the shop the character stands at sells it.
type ShopBuyInput struct {
	Key        string
	TemplateID string
	Quantity   int
}

// ShopSellInput sells whole items or stacks to a shop, all of them or none.
type ShopSellInput struct {
	Key     string
	ItemIDs []kernel.ItemID
}

// BuyBackInput takes back an item sold, at the price the shop paid.
type BuyBackInput struct {
	Key  string
	Sale uuid.UUID
}

func (in ShopBuyInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.shop-buy/1", c.String(), in.TemplateID, strconv.Itoa(in.Quantity))
}

func (in ShopSellInput) fingerprint(c kernel.CharacterID) []byte {
	values := []string{c.String()}
	for _, id := range in.ItemIDs {
		values = append(values, id.String())
	}
	return idempotency.Fingerprint("item.shop-sell/1", values...)
}

func (in BuyBackInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.buy-back/1", c.String(), in.Sale.String())
}

// ShopBuy puts the items in the inventory and takes their price in gold, in one transaction: gear comes at the lowest of each roll, so a drop is never worse. A full tab or too little gold changes nothing.
func (s *shop) ShopBuy(ctx context.Context, actor model.Actor, in ShopBuyInput) (Changes, error) {
	tmpl, ok := s.content.Item(in.TemplateID)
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
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeShopBuy, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.add(
					ctx,
					uow,
					actor.Character,
					tmpl,
					in.Quantity,
					stats,
					model.Cause{Type: model.CauseShop, ID: keyID(in.Key)},
				) // the inventory's lock, then the wallet's
				if err != nil {
					return Changes{}, err
				}
				paid, err := s.debit(
					ctx,
					uow,
					actor.Character,
					GoldInput{Amount: cost, Cause: model.GoldShop, CauseID: keyID(in.Key)},
				)
				if err != nil {
					return Changes{}, err
				}
				res.Wallet = paid.Wallet
				return revised(ctx, uow, actor.Character, res, nil)
			})
		return err
	})
	return res, err
}

// ShopSell destroys the items, each a sale to buy back, and pays a share of their price in one credit, in one transaction. A worn, someone else's or missing item refuses the lot.
func (s *shop) ShopSell(ctx context.Context, actor model.Actor, in ShopSellInput) (Changes, error) {
	if len(in.ItemIDs) == 0 || len(in.ItemIDs) > model.SlotsPerTab {
		return Changes{}, kernel.ErrBadBatchSize
	}
	in.ItemIDs = slices.Clone(in.ItemIDs)
	slices.SortFunc(in.ItemIDs, func(a, b kernel.ItemID) int { return strings.Compare(a.String(), b.String()) })
	if len(slices.Compact(slices.Clone(in.ItemIDs))) != len(in.ItemIDs) {
		return Changes{}, kernel.ErrBadBatchSize
	}
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeShopSell, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.shopSell(ctx, uow, actor.Character, in)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *shop) shopSell(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	in ShopSellInput,
) (Changes, error) {
	if _, err := s.lockInventory(
		ctx,
		uow,
		owner,
	); err != nil { // the inventory's lock first, then the sales', then the wallet's, as a buy-back takes them
		return Changes{}, err
	}
	key, now := keyID(in.Key), time.Now()
	econ := s.content.Economy()
	var res Changes
	var total int64
	for _, id := range in.ItemIDs {
		it, err := uow.Items().LockOwned(ctx, id, owner) // a worn item is model.ErrItemWorn
		if err != nil {
			return Changes{}, err
		}
		tmpl, ok := s.content.Item(it.TemplateID)
		if !ok {
			return Changes{}, kernel.ErrUnknownItem
		}
		price := econ.SellPrice(tmpl) * int64(it.Quantity)
		cause := model.Cause{Type: model.CauseShop, ID: key}
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventSold, QuantityDelta: -it.Quantity, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
		if err := uow.Notices().
			Send(ctx, model.Notice{Kind: model.NoticeSold, Item: it, Quantity: -it.Quantity, Cause: cause, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
		if err := uow.Sales().
			Record(ctx, model.ShopSale{ID: uuidv7.New(), Key: key, Owner: owner, Item: it.ID, Template: it.TemplateID, Quantity: it.Quantity, Price: price, SoldAt: now}); err != nil {
			return Changes{}, err
		}
		if err := uow.Items().Destroy(ctx, it.ID); err != nil {
			return Changes{}, err
		}
		res.Changed = append(res.Changed, model.Slot{Tab: it.Tab, Slot: it.Slot})
		total += price
	}
	if err := uow.Sales().Trim(ctx, owner, econ.Buyback); err != nil {
		return Changes{}, err
	}
	paid, err := s.credit(ctx, uow, owner, GoldInput{Amount: total, Cause: model.GoldShop, CauseID: key})
	if err != nil {
		return Changes{}, err
	}
	res.Wallet = paid.Wallet
	return res, nil
}

// BuyBack gives the item of an open sale back, as it was (a piece of equipment is the very item, its roll and level kept), for the price the shop paid, in one transaction. A sale bought back, cleared or another's is model.ErrNotFound.
func (s *shop) BuyBack(ctx context.Context, actor model.Actor, in BuyBackInput) (Changes, error) {
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeBuyBack, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.buyBack(ctx, uow, actor.Character, in.Sale)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *shop) buyBack(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	sale uuid.UUID,
) (Changes, error) {
	if _, err := s.lockInventory(ctx, uow, owner); err != nil {
		return Changes{}, err
	}
	sold, err := uow.Sales().LockOpen(ctx, sale, owner)
	if err != nil {
		return Changes{}, err
	}
	tmpl, ok := s.content.Item(sold.Template)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	cause := model.Cause{Type: model.CauseShop, ID: sold.ID}
	var res Changes
	if tmpl.MaxStack > 1 {
		res, err = s.add(ctx, uow, owner, tmpl, sold.Quantity, nil, cause)
	} else {
		res, err = s.restore(ctx, uow, owner, tmpl, sold, cause)
	}
	if err != nil {
		return Changes{}, err
	}
	paid, err := s.debit(ctx, uow, owner, GoldInput{Amount: sold.Price, Cause: model.GoldShop, CauseID: sold.ID})
	if err != nil {
		return Changes{}, err
	}
	res.Wallet = paid.Wallet
	if err := uow.Sales().Close(ctx, sold.ID, model.SaleBoughtBack); err != nil {
		return Changes{}, err
	}
	return res, nil
}

// restore gives back the very item that was sold, a piece of equipment that is not stacked: its roll and its level are the row's own, destroyed not deleted, so it is what it was.
func (s *shop) restore(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	tmpl gamedata.Item,
	sold model.ShopSale,
	cause model.Cause,
) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	slot, ok := model.FreeSlot(inv, tmpl.Tab)
	if !ok {
		return Changes{}, model.TabFull(tmpl.Tab)
	}
	if err := uow.Items().Restore(ctx, sold.Item, tmpl.Tab, slot, sold.Quantity); err != nil {
		return Changes{}, err
	}
	stats, err := uow.Items().RollOf(ctx, sold.Item)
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
	if err := uow.Events().
		Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventCreated, QuantityDelta: it.Quantity, ToOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	if err := uow.Notices().
		Send(ctx, model.Notice{Kind: model.NoticeGranted, Item: it, Quantity: it.Quantity, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	return Changes{Changed: []model.Slot{model.SlotOf(it)}}, nil
}

// OpenSales is what the character may buy back, newest first.
func (s *shop) OpenSales(ctx context.Context, owner kernel.CharacterID) ([]model.ShopSale, error) {
	return s.store.OpenSales(ctx, owner, s.content.Economy().Buyback)
}

// ClearBuyBack empties the character's buy-back list, as at log-out and login.
func (s *shop) ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error {
	return s.store.Sales().ClearAll(ctx, owner)
}

// shop is the vendors' counter: buying, selling and buying back.
type shop struct {
	*ledger
	*stock
	store   shopStore
	content Content
}

// shopStore is what the shop asks of persistence outside a unit of work.
type shopStore interface {
	InTx(ctx context.Context, fn func(uow UnitOfWork) error) error
	// Sales is the sales repository bound to the pool, stamped at this call.
	Sales() SaleClearer
	// OpenSales is the character's open sales, newest first, at most max, each with the roll of the item sold.
	OpenSales(ctx context.Context, owner kernel.CharacterID, max int) ([]model.ShopSale, error)
}
