package economy

import (
	"context"
	"fmt"

	"finga/internal/application/economy"
	"finga/internal/application/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/transient"
)

// ItemModule is the item module as the economy adapts it.
type ItemModule interface {
	Move(ctx context.Context, actor item.Actor, r item.MoveRequest) (item.Result, error)
	Discard(ctx context.Context, actor item.Actor, r item.DiscardRequest) (item.Result, error)
	DiscardMany(ctx context.Context, actor item.Actor, r item.DiscardManyRequest) (item.Result, error)
	AddToWardrobe(ctx context.Context, actor item.Actor, r item.WardrobeRequest) (item.Result, error)
	ShopBuy(ctx context.Context, actor item.Actor, r item.ShopBuyRequest) (item.Result, error)
	ShopSell(ctx context.Context, actor item.Actor, r item.ShopSellRequest) (item.Result, error)
	BuyBack(ctx context.Context, actor item.Actor, r item.BuyBackRequest) (item.Result, error)
	Sales(ctx context.Context, owner kernel.CharacterID) ([]item.Sale, error)
	MarketList(ctx context.Context, actor item.Actor, r item.ListRequest) (item.Result, error)
	MarketUnlist(ctx context.Context, actor item.Actor, r item.UnlistRequest) (item.Result, error)
	MarketBuy(ctx context.Context, actor item.Actor, r item.MarketBuyRequest) (item.Result, error)
	MarketCollect(ctx context.Context, actor item.Actor, r item.CollectRequest) (item.Result, error)
	MarketSearch(ctx context.Context, s item.SearchRequest) ([]item.Listing, error)
	MarketMine(ctx context.Context, seller kernel.CharacterID) ([]item.Listing, error)
	MarketWaiting(ctx context.Context, owner kernel.CharacterID) ([]item.Item, error)
}

// Items is the item module as the economy module's port.
type Items struct{ m ItemModule }

// NewItems adapts m.
func NewItems(m ItemModule) Items { return Items{m: m} }

func actorOf(a economy.Actor) item.Actor {
	return item.Actor{Account: a.Account, Character: a.Character}
}

// Move puts an item in a slot.
func (i Items) Move(ctx context.Context, a economy.Actor, r economy.MoveRequest) error {
	_, err := i.m.Move(ctx, actorOf(a), item.MoveRequest{Key: r.Key, ItemID: r.ItemID, Tab: r.Tab, Slot: r.Slot})
	return err
}

// Discard destroys an item or part of a stack.
func (i Items) Discard(ctx context.Context, a economy.Actor, r economy.DiscardRequest) error {
	_, err := i.m.Discard(ctx, actorOf(a), item.DiscardRequest{Key: r.Key, ItemID: r.ItemID, Quantity: r.Quantity})
	return err
}

// DiscardMany destroys items, all or none.
func (i Items) DiscardMany(ctx context.Context, a economy.Actor, r economy.DiscardManyRequest) error {
	_, err := i.m.DiscardMany(ctx, actorOf(a), item.DiscardManyRequest{Key: r.Key, ItemIDs: r.ItemIDs})
	return err
}

// AddToWardrobe turns an item into its wardrobe piece.
func (i Items) AddToWardrobe(ctx context.Context, a economy.Actor, r economy.WardrobeRequest) error {
	_, err := i.m.AddToWardrobe(ctx, actorOf(a), item.WardrobeRequest{Key: r.Key, ItemID: r.ItemID})
	return err
}

// The shop and market calls read a failure as the kernel's own: a rule is final, anything else may pass on a retry.

// Sales is what the character may buy back, newest first.
func (i Items) Sales(ctx context.Context, a economy.Actor) ([]economy.ShopSale, error) {
	found, err := i.m.Sales(ctx, a.Character)
	if err != nil {
		return nil, ruleOr(err)
	}
	out := make([]economy.ShopSale, 0, len(found))
	for _, s := range found {
		out = append(
			out,
			economy.ShopSale{
				ID:       s.ID,
				Template: s.Template,
				Quantity: s.Quantity,
				Price:    s.Price,
				Stats:    cloned(s.Stats),
			},
		)
	}
	return out, nil
}

// Buy buys a count of a template from a shop.
func (i Items) Buy(ctx context.Context, a economy.Actor, r economy.ShopBuyRequest) error {
	_, err := i.m.ShopBuy(
		ctx,
		actorOf(a),
		item.ShopBuyRequest{Key: r.Key, TemplateID: r.Template, Quantity: r.Quantity},
	)
	return ruleOrNil(err)
}

// Sell sells whole items to a shop.
func (i Items) Sell(ctx context.Context, a economy.Actor, r economy.ShopSellRequest) error {
	_, err := i.m.ShopSell(ctx, actorOf(a), item.ShopSellRequest{Key: r.Key, ItemIDs: r.ItemIDs})
	return ruleOrNil(err)
}

// BuyBack takes back an item sold.
func (i Items) BuyBack(ctx context.Context, a economy.Actor, r economy.BuyBackRequest) error {
	_, err := i.m.BuyBack(ctx, actorOf(a), item.BuyBackRequest{Key: r.Key, Sale: r.Sale})
	return ruleOrNil(err)
}

// List offers an inventory item on the marketplace.
func (i Items) List(ctx context.Context, a economy.Actor, r economy.ListRequest) error {
	_, err := i.m.MarketList(
		ctx,
		actorOf(a),
		item.ListRequest{Key: r.Key, ItemID: r.ItemID, Quantity: r.Quantity, Price: r.Price},
	)
	return ruleOrNil(err)
}

// Unlist takes a listing back.
func (i Items) Unlist(ctx context.Context, a economy.Actor, r economy.UnlistRequest) error {
	_, err := i.m.MarketUnlist(ctx, actorOf(a), item.UnlistRequest{Key: r.Key, Listing: r.Listing})
	return ruleOrNil(err)
}

// MarketBuy buys a whole listing.
func (i Items) MarketBuy(ctx context.Context, a economy.Actor, r economy.MarketBuyRequest) error {
	_, err := i.m.MarketBuy(ctx, actorOf(a), item.MarketBuyRequest{Key: r.Key, Listing: r.Listing})
	return ruleOrNil(err)
}

// Collect moves what waits at Collect into the inventory.
func (i Items) Collect(ctx context.Context, a economy.Actor, r economy.CollectRequest) error {
	_, err := i.m.MarketCollect(ctx, actorOf(a), item.CollectRequest{Key: r.Key})
	return ruleOrNil(err)
}

// Search is a page of the marketplace's listings.
func (i Items) Search(ctx context.Context, s economy.MarketSearch) ([]economy.Listing, error) {
	found, err := i.m.MarketSearch(
		ctx,
		item.SearchRequest{
			Kinds:          s.Kinds,
			Name:           s.Name,
			MinLevel:       s.MinLevel,
			MaxLevel:       s.MaxLevel,
			MinStars:       s.MinStars,
			MaxStars:       s.MaxStars,
			Class:          s.Class,
			MinPrice:       s.MinPrice,
			MaxPrice:       s.MaxPrice,
			Stat:           s.Stat,
			MinStat:        s.MinStat,
			MinEnhancement: s.MinEnhancement,
			Sort:           s.Sort,
			Page:           s.Page,
		},
	)
	if err != nil {
		return nil, ruleOr(err)
	}
	return listingsOf(found), nil
}

// Mine is the character's own listings and what waits at their Collect.
func (i Items) Mine(ctx context.Context, seller kernel.CharacterID) (economy.MarketMine, error) {
	found, err := i.m.MarketMine(ctx, seller)
	if err != nil {
		return economy.MarketMine{}, ruleOr(err)
	}
	waiting, err := i.m.MarketWaiting(ctx, seller)
	if err != nil {
		return economy.MarketMine{}, ruleOr(err)
	}
	out := economy.MarketMine{Listings: listingsOf(found)}
	for _, it := range waiting {
		out.Waiting = append(
			out.Waiting,
			economy.WaitingItem{
				Item:        it.ID,
				Template:    it.TemplateID,
				Quantity:    it.Quantity,
				Stats:       cloned(it.Stats),
				Enhancement: it.Enhancement,
			},
		)
	}
	return out, nil
}

func listingsOf(found []item.Listing) []economy.Listing {
	out := make([]economy.Listing, 0, len(found))
	for _, l := range found {
		out = append(
			out,
			economy.Listing{
				ID:          l.ID,
				Seller:      l.Seller,
				Template:    l.Template,
				Quantity:    l.Quantity,
				Price:       l.Price,
				Stats:       cloned(l.Stats),
				Enhancement: l.Enhancement,
				State:       l.State,
				ListedAt:    l.ListedAt,
				Expires:     l.Expires,
				SoldAt:      l.SoldAt,
				Fee:         l.Fee,
			},
		)
	}
	return out
}

// cloned is a copy of a roll, so neither module sees the other change it.
func cloned(s *progression.ItemStats) *progression.ItemStats {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

// ruleOr keeps a refusal by a rule; anything else may pass on a retry.
func ruleOr(err error) error {
	if kernel.IsRule(err) {
		return err
	}
	return fmt.Errorf("%w: %w", transient.ErrUnavailable, err)
}

// ruleOrNil is ruleOr for a call that has no failure to read.
func ruleOrNil(err error) error {
	if err == nil {
		return nil
	}
	return ruleOr(err)
}
