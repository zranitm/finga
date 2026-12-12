package item

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/idempotency"
	"finga/pkg/uuidv7"
)

const (
	scopeList      = "item.market-list"
	scopeUnlist    = "item.market-unlist"
	scopeMarketBuy = "item.market-buy"
	scopeCollect   = "item.market-collect"

	locationListed    = "listed"
	locationCollect   = "collect"
	locationInventory = "inventory"
)

// ListInput offers Quantity of an inventory item on the marketplace for Price, the whole listing's.
type ListInput struct {
	Key      string
	ItemID   kernel.ItemID
	Quantity int
	Price    int64
}

// UnlistInput takes a listing back before it sells.
type UnlistInput struct {
	Key     string
	Listing uuid.UUID
}

// MarketBuyInput buys a whole listing.
type MarketBuyInput struct {
	Key     string
	Listing uuid.UUID
}

// CollectInput moves what waits at Collect into the inventory, what fits.
type CollectInput struct{ Key string }

func (in ListInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint(
		"item.market-list/1",
		c.String(),
		in.ItemID.String(),
		strconv.Itoa(in.Quantity),
		strconv.FormatInt(in.Price, 10),
	)
}

func (in UnlistInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.market-unlist/1", c.String(), in.Listing.String())
}

func (in MarketBuyInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.market-buy/1", c.String(), in.Listing.String())
}

func (in CollectInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.market-collect/1", c.String())
}

// List takes an item, or part of a stack, out of the inventory and offers it for price, for the market's life: the character's open listings are at most the market's limit. A worn item is refused.
func (s *market) List(ctx context.Context, actor model.Actor, in ListInput) (Changes, error) {
	switch {
	case in.Price < 1 || in.Price > model.MaxListingPrice:
		return Changes{}, kernel.ErrBadAmount
	case in.Quantity < 1:
		return Changes{}, kernel.ErrBadQuantity
	}
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeList, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.list(ctx, uow, actor.Character, in)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *market) list(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID, in ListInput) (Changes, error) {
	if _, err := s.lockInventory(
		ctx,
		uow,
		owner,
	); err != nil { // the seller's inventory first: a shop sale or a second listing of this item waits for this one
		return Changes{}, err
	}
	it, err := uow.Items().
		LockOwned(ctx, in.ItemID, owner)
		// a worn item is ErrItemWorn; one listed, sold or at Collect is not found
	if err != nil {
		return Changes{}, err
	}
	if in.Quantity > it.Quantity {
		return Changes{}, kernel.ErrBadQuantity
	}
	tmpl, ok := s.content.Item(it.TemplateID)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	market := s.content.Economy().Market
	open, err := uow.Market().CountOpen(ctx, owner)
	if err != nil {
		return Changes{}, err
	}
	if open >= market.MaxListings {
		return Changes{}, kernel.ErrTooManyListings
	}
	now := time.Now()
	id := uuidv7.New()
	cause := model.Cause{Type: model.CauseMarket, ID: id}
	listed := it
	var res Changes
	if in.Quantity == it.Quantity {
		if err := uow.Market().SetListed(ctx, it.ID); err != nil {
			return Changes{}, err
		}
		res.Changed = append(res.Changed, model.Slot{Tab: it.Tab, Slot: it.Slot})
	} else { // part of a stack: the rest stays in its slot, and the part listed is an item of its own
		rest, err := splitStack(ctx, uow, it, in.Quantity, owner, cause, now)
		if err != nil {
			return Changes{}, err
		}
		listed = model.Item{ID: kernel.NewItemID(), TemplateID: it.TemplateID, Owner: owner, Quantity: in.Quantity}
		if err := uow.Market().InsertListed(ctx, listed); err != nil {
			return Changes{}, err
		}
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: listed.ID, Kind: model.EventCreated, QuantityDelta: in.Quantity, ToOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
		kept := it
		kept.Quantity = rest
		res.Changed = append(res.Changed, model.SlotOf(kept))
	}
	_, isPiece := s.content.PieceIn(it.TemplateID)
	l := model.Listing{
		ID:       id,
		Seller:   owner,
		Item:     listed.ID,
		Template: it.TemplateID,
		Quantity: in.Quantity,
		Price:    in.Price,
		Kind: model.KindOf(
			tmpl,
			isPiece,
		),
		Level:       tmpl.MinLevel,
		Stars:       tmpl.Stars,
		Class:       tmpl.Class,
		Name:        strings.ToLower(tmpl.Name),
		Enhancement: it.Enhancement,
		State:       model.ListingOpen,
		ListedAt:    now,
		Expires:     now.Add(market.Life),
	}
	if err := uow.Market().Insert(ctx, l); err != nil {
		return Changes{}, err
	}
	if err := uow.Events().
		Append(ctx, model.Event{ItemID: listed.ID, Kind: model.EventListed, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	return res, nil
}

// Unlist takes a listing back before it sells: the item returns to the seller's inventory, or to Collect when there's no room.
func (s *market) Unlist(ctx context.Context, actor model.Actor, in UnlistInput) (Changes, error) {
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeUnlist, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.unlist(ctx, uow, actor.Character, in.Listing)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *market) unlist(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID, id uuid.UUID) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	l, err := uow.Market().Lock(ctx, id)
	if err != nil {
		return Changes{}, err
	}
	if l.State != model.ListingOpen || l.Seller != owner {
		return Changes{}, kernel.ErrListingGone // another's listing is the same as none
	}
	if err := uow.Market().Close(ctx, l.ID, model.ListingCancelled); err != nil {
		return Changes{}, err
	}
	return s.giveBack(ctx, uow, inv, l, time.Now(), true)
}

// giveBack returns the item of a closed listing: to its seller's inventory when toBag and its tab has a free slot, else to Collect.
func (s *market) giveBack(
	ctx context.Context,
	uow UnitOfWork,
	inv []model.Item,
	l model.Listing,
	now time.Time,
	toBag bool,
) (Changes, error) {
	it, err := uow.Market().LockItem(ctx, l.Item, locationListed)
	if err != nil {
		return Changes{}, err
	}
	tmpl, ok := s.content.Item(it.TemplateID)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	var res Changes
	owner := l.Seller
	if slot, free := model.FreeSlot(inv, tmpl.Tab); free && toBag {
		if err := uow.Market().Hand(ctx, it.ID, owner, tmpl.Tab, slot); err != nil {
			return Changes{}, err
		}
		it.Tab, it.Slot = tmpl.Tab, slot
		res.Changed = append(res.Changed, model.SlotOf(it))
	} else if err := uow.Market().SetCollect(ctx, it.ID); err != nil {
		return Changes{}, err
	}
	err = uow.Events().
		Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventUnlisted, ToOwner: &owner, Cause: model.Cause{Type: model.CauseMarket, ID: l.ID}, OccurredAt: now})
	return res, err
}

// MarketBuy buys a whole listing, in one transaction: the row is locked, so two buyers take turns and the second finds it gone. The buyer pays the price; the seller is credited it, offline or not, less the fee, which is destroyed.
func (s *market) MarketBuy(ctx context.Context, actor model.Actor, in MarketBuyInput) (Changes, error) {
	var res Changes
	var sold *model.SoldNotice // what the seller is told comes from the run itself, never the stored reply, so a replayed buy tells no one twice
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		sold = nil
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeMarketBuy, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.marketBuy(ctx, uow, actor.Character, in.Listing)
				sold = res.Sold
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	res.Sold = sold
	return res, err
}

func (s *market) marketBuy(
	ctx context.Context,
	uow UnitOfWork,
	buyer kernel.CharacterID,
	id uuid.UUID,
) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, buyer)
	if err != nil {
		return Changes{}, err
	}
	l, err := uow.Market().Lock(ctx, id)
	if err != nil {
		return Changes{}, err
	}
	now := time.Now()
	switch {
	case l.State != model.ListingOpen || !l.Expires.After(now):
		return Changes{}, kernel.ErrListingGone
	case l.Seller == buyer:
		return Changes{}, kernel.ErrOwnListing
	}
	it, err := uow.Market().LockItem(ctx, l.Item, locationListed)
	if err != nil {
		return Changes{}, err
	}
	tmpl, ok := s.content.Item(it.TemplateID)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	slot, free := model.FreeSlot(inv, tmpl.Tab)
	if !free {
		return Changes{}, model.TabFull(tmpl.Tab) // refused before any gold moves
	}
	fee := s.content.Economy().Market.Fee(l.Price)
	pay := func() (Changes, error) {
		return s.debit(ctx, uow, buyer, GoldInput{Amount: l.Price, Cause: model.GoldMarket, CauseID: l.ID})
	}
	var sellerBalance, sellerRevision int64
	earn := func() error {
		got, err := s.credit(ctx, uow, l.Seller, GoldInput{Amount: l.Price, Cause: model.GoldMarket, CauseID: l.ID})
		if err != nil {
			return err
		}
		sellerBalance, sellerRevision = got.Wallet.Balance, got.Wallet.Revision
		if fee == 0 {
			return nil
		}
		got, err = s.debit(ctx, uow, l.Seller, GoldInput{Amount: fee, Cause: model.GoldFee, CauseID: l.ID})
		if err != nil {
			return err
		}
		sellerBalance, sellerRevision = got.Wallet.Balance, got.Wallet.Revision
		return nil
	}
	var paid Changes
	if l.Seller.String() < buyer.String() { // the two wallets in id order, so buyers and sellers who trade with each other don't deadlock
		if err := earn(); err != nil {
			return Changes{}, err
		}
		if paid, err = pay(); err != nil {
			return Changes{}, err
		}
	} else {
		if paid, err = pay(); err != nil {
			return Changes{}, err
		}
		if err := earn(); err != nil {
			return Changes{}, err
		}
	}
	if err := uow.Market().Hand(ctx, it.ID, buyer, tmpl.Tab, slot); err != nil {
		return Changes{}, err
	}
	if err := uow.Market().Sell(ctx, l.ID, buyer, now, fee); err != nil {
		return Changes{}, err
	}
	cause := model.Cause{Type: model.CauseMarket, ID: l.ID}
	seller := l.Seller
	if err := uow.Events().
		Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventSold, FromOwner: &seller, ToOwner: &buyer, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	sold := it
	sold.Owner = seller // the notice is the seller's
	if err := uow.Notices().
		Send(ctx, model.Notice{Kind: model.NoticeMarketSold, Item: sold, Quantity: l.Quantity, Cause: cause, Price: l.Price, Fee: fee, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	it.Owner, it.Tab, it.Slot = buyer, tmpl.Tab, slot
	return Changes{
		Changed: []model.Slot{model.SlotOf(it)},
		Wallet:  paid.Wallet,
		Sold: &model.SoldNotice{
			Seller:   seller,
			Listing:  l.ID,
			Template: l.Template,
			Quantity: l.Quantity,
			Price:    l.Price,
			Fee:      fee,
			Balance:  sellerBalance,
			Revision: sellerRevision,
		},
	}, nil
}

// CollectItems moves what waits at Collect into the inventory, each item in the first free slot of its tab; what doesn't fit stays.
func (s *market) CollectItems(ctx context.Context, actor model.Actor, in CollectInput) (Changes, error) {
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeCollect, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.collect(ctx, uow, actor.Character)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *market) collect(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	waiting, err := uow.Market().LockCollect(ctx, owner)
	if err != nil {
		return Changes{}, err
	}
	var res Changes
	now := time.Now()
	for _, it := range waiting {
		tmpl, ok := s.content.Item(it.TemplateID)
		if !ok {
			s.log.WarnContext(
				ctx,
				"an item waiting at Collect has a template the game no longer has; it stays",
				"item_id",
				it.ID,
				"template",
				it.TemplateID,
			)
			continue
		}
		slot, free := model.FreeSlot(inv, tmpl.Tab)
		if !free {
			continue
		}
		if err := uow.Market().Hand(ctx, it.ID, owner, tmpl.Tab, slot); err != nil {
			return Changes{}, err
		}
		it.Tab, it.Slot = tmpl.Tab, slot
		inv = append(inv, it) // its slot is taken for the next
		res.Changed = append(res.Changed, model.SlotOf(it))
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventMoved, ToOwner: &owner, Cause: model.Cause{Type: model.CauseMarket}, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
	}
	return res, nil
}

// ExpireDue ends the listings past their life, at most limit: each item goes to Collect, whatever room the seller's bags have (economy.md section 5), and one a buyer got first is left alone. It counts those it expired; one that fails is logged and left for the next sweep, so it stalls none of the others.
func (s *market) ExpireDue(ctx context.Context, now time.Time, limit int) (int, error) {
	due, err := s.store.ExpiredListings(ctx, now, limit)
	if err != nil {
		return 0, err
	}
	expired := 0
	for _, d := range due {
		done := false
		err := s.store.InTx(ctx, func(uow UnitOfWork) error {
			inv, err := s.lockInventory(
				ctx,
				uow,
				d.Seller,
			) // the seller's inventory, then the listing, as an unlist and a buy take them
			if err != nil {
				return err
			}
			l, err := uow.Market().Lock(ctx, d.ID)
			if err != nil || l.State != model.ListingOpen || l.Expires.After(now) {
				return err // sold or cancelled while this waited: nothing to do
			}
			if err := uow.Market().Close(ctx, l.ID, model.ListingExpired); err != nil {
				return err
			}
			res, err := s.giveBack(ctx, uow, inv, l, now, false)
			if err != nil {
				return err
			}
			if _, err := revised(ctx, uow, d.Seller, res, nil); err != nil {
				return err
			}
			done = true
			return nil
		})
		if ctx.Err() != nil {
			return expired, ctx.Err()
		}
		if err != nil {
			s.log.ErrorContext(
				ctx,
				"a listing past its life could not be expired; the others go on",
				"listing_id",
				d.ID,
				"seller",
				d.Seller,
				"error",
				err,
			)
			continue
		}
		if done {
			expired++
		}
	}
	return expired, nil
}

// browsable is what a browse may name: the kinds a listing is kept under and the longest name it can have, so one frame cannot carry thousands of kinds or a name no listing holds into the query.
type browsable struct {
	kinds   map[model.Kind]bool
	maxName int
}

func (s *market) browsable() browsable {
	b := browsable{kinds: map[model.Kind]bool{model.KindPotion: true, model.KindMaterial: true, model.KindPiece: true}}
	for _, it := range s.content.Items() {
		if it.Tab == gamedata.Equip {
			b.kinds[model.Kind(it.Slot)] = true
		}
		b.maxName = max(b.maxName, len(it.Name))
	}
	return b
}

// Listings is a browse of the marketplace, a page of the market's size. The kinds asked are each once, and one the game has none of, or a name longer than any item's, finds nothing without reaching the database.
func (s *market) Listings(ctx context.Context, search model.Search) ([]model.Listing, error) {
	b := s.browse()
	if len(search.Name) > b.maxName {
		return []model.Listing{}, nil
	}
	search.Kinds = slices.Clone(search.Kinds)
	slices.Sort(search.Kinds)
	search.Kinds = slices.Compact(search.Kinds)
	for _, k := range search.Kinds {
		if !b.kinds[k] {
			return []model.Listing{}, nil
		}
	}
	search.PageSize = s.content.Economy().Market.Page
	search.Page = max(search.Page, 0)
	if search.Page > math.MaxInt32/search.PageSize {
		return []model.Listing{}, nil // no such page: its offset would overflow the query's
	}
	return s.store.Listings(ctx, search)
}

// MyListings is the seller's open and sold listings.
func (s *market) MyListings(ctx context.Context, seller kernel.CharacterID) ([]model.Listing, error) {
	return s.store.MyListings(ctx, seller, s.content.Economy().Market.Page)
}

// Waiting is what waits at Collect for the character.
func (s *market) Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error) {
	return s.store.Waiting(ctx, owner)
}

// market is the marketplace: listing, unlisting, buying, collecting, expiring and browsing.
type market struct {
	*ledger
	*stock
	store   marketStore
	content Content
	log     *slog.Logger
	browse  func() browsable // what a browse may name, from the game data
}

// marketStore is what the marketplace asks of persistence outside a unit of work.
type marketStore interface {
	InTx(ctx context.Context, fn func(uow UnitOfWork) error) error
	// Listings is a browse of the marketplace: the open listings that pass its filters, with each item's roll.
	Listings(ctx context.Context, s model.Search) ([]model.Listing, error)
	// MyListings is the seller's open and sold listings, newest first, at most max.
	MyListings(ctx context.Context, seller kernel.CharacterID, max int) ([]model.Listing, error)
	// Waiting is what waits at Collect for the owner, oldest first, each with its roll.
	Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
	// ExpiredListings are the open listings past their expiry at now, oldest first, with their sellers.
	ExpiredListings(ctx context.Context, now time.Time, limit int) ([]ExpiredListing, error)
}
