package economy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	adapter "finga/internal/adapter/economy"
	"finga/internal/application/economy"
	"finga/internal/application/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// itemFake is the item module, recording each call as it came and answering with what a test sets.
type itemFake struct {
	actors []item.Actor

	moves       []item.MoveRequest
	discards    []item.DiscardRequest
	discardMany []item.DiscardManyRequest
	wardrobe    []item.WardrobeRequest
	shopBuys    []item.ShopBuyRequest
	shopSells   []item.ShopSellRequest
	buyBacks    []item.BuyBackRequest
	lists       []item.ListRequest
	unlists     []item.UnlistRequest
	marketBuys  []item.MarketBuyRequest
	collects    []item.CollectRequest
	searches    []item.SearchRequest
	owners      []kernel.CharacterID

	sales    []item.Sale
	listings []item.Listing
	waiting  []item.Item
	err      error
}

func (f *itemFake) did(a item.Actor) (item.Result, error) {
	f.actors = append(f.actors, a)
	return item.Result{}, f.err
}

func (f *itemFake) Move(_ context.Context, a item.Actor, r item.MoveRequest) (item.Result, error) {
	f.moves = append(f.moves, r)
	return f.did(a)
}

func (f *itemFake) Discard(_ context.Context, a item.Actor, r item.DiscardRequest) (item.Result, error) {
	f.discards = append(f.discards, r)
	return f.did(a)
}

func (f *itemFake) DiscardMany(_ context.Context, a item.Actor, r item.DiscardManyRequest) (item.Result, error) {
	f.discardMany = append(f.discardMany, r)
	return f.did(a)
}

func (f *itemFake) AddToWardrobe(_ context.Context, a item.Actor, r item.WardrobeRequest) (item.Result, error) {
	f.wardrobe = append(f.wardrobe, r)
	return f.did(a)
}

func (f *itemFake) ShopBuy(_ context.Context, a item.Actor, r item.ShopBuyRequest) (item.Result, error) {
	f.shopBuys = append(f.shopBuys, r)
	return f.did(a)
}

func (f *itemFake) ShopSell(_ context.Context, a item.Actor, r item.ShopSellRequest) (item.Result, error) {
	f.shopSells = append(f.shopSells, r)
	return f.did(a)
}

func (f *itemFake) BuyBack(_ context.Context, a item.Actor, r item.BuyBackRequest) (item.Result, error) {
	f.buyBacks = append(f.buyBacks, r)
	return f.did(a)
}

func (f *itemFake) Sales(_ context.Context, owner kernel.CharacterID) ([]item.Sale, error) {
	f.owners = append(f.owners, owner)
	return f.sales, f.err
}

func (f *itemFake) MarketList(_ context.Context, a item.Actor, r item.ListRequest) (item.Result, error) {
	f.lists = append(f.lists, r)
	return f.did(a)
}

func (f *itemFake) MarketUnlist(_ context.Context, a item.Actor, r item.UnlistRequest) (item.Result, error) {
	f.unlists = append(f.unlists, r)
	return f.did(a)
}

func (f *itemFake) MarketBuy(_ context.Context, a item.Actor, r item.MarketBuyRequest) (item.Result, error) {
	f.marketBuys = append(f.marketBuys, r)
	return f.did(a)
}

func (f *itemFake) MarketCollect(_ context.Context, a item.Actor, r item.CollectRequest) (item.Result, error) {
	f.collects = append(f.collects, r)
	return f.did(a)
}

func (f *itemFake) MarketSearch(_ context.Context, s item.SearchRequest) ([]item.Listing, error) {
	f.searches = append(f.searches, s)
	return f.listings, f.err
}

func (f *itemFake) MarketMine(_ context.Context, seller kernel.CharacterID) ([]item.Listing, error) {
	f.owners = append(f.owners, seller)
	return f.listings, f.err
}

func (f *itemFake) MarketWaiting(_ context.Context, owner kernel.CharacterID) ([]item.Item, error) {
	f.owners = append(f.owners, owner)
	return f.waiting, f.err
}

var who = economy.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID(), Conn: "c1"}

// Every command reaches the item module with every field, the account and character as its actor.
func TestEachCommandReachesTheItemModuleAsSent(t *testing.T) {
	ctx := t.Context()
	f := &itemFake{}
	items := adapter.NewItems(f)
	id, sale, listing := kernel.NewItemID(), uuidv7.New(), uuidv7.New()
	ids := []kernel.ItemID{id, kernel.NewItemID()}
	for _, err := range []error{
		items.Move(ctx, who, economy.MoveRequest{Key: "k-1", ItemID: id, Tab: "use", Slot: 3}),
		items.Discard(ctx, who, economy.DiscardRequest{Key: "k-2", ItemID: id, Quantity: 4}),
		items.DiscardMany(ctx, who, economy.DiscardManyRequest{Key: "k-3", ItemIDs: ids}),
		items.AddToWardrobe(ctx, who, economy.WardrobeRequest{Key: "k-4", ItemID: id}),
		items.Buy(ctx, who, economy.ShopBuyRequest{Key: "k-5", Template: "red_potion", Quantity: 3}),
		items.Sell(ctx, who, economy.ShopSellRequest{Key: "k-6", ItemIDs: ids}),
		items.BuyBack(ctx, who, economy.BuyBackRequest{Key: "k-7", Sale: sale}),
		items.List(ctx, who, economy.ListRequest{Key: "k-8", ItemID: id, Quantity: 2, Price: 90}),
		items.Unlist(ctx, who, economy.UnlistRequest{Key: "k-9", Listing: listing}),
		items.MarketBuy(ctx, who, economy.MarketBuyRequest{Key: "k-10", Listing: listing}),
		items.Collect(ctx, who, economy.CollectRequest{Key: "k-11"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range f.actors {
		if a != (item.Actor{Account: who.Account, Character: who.Character}) {
			t.Fatalf("a call for %+v", a)
		}
	}
	if f.moves[0] != (item.MoveRequest{Key: "k-1", ItemID: id, Tab: "use", Slot: 3}) ||
		f.discards[0] != (item.DiscardRequest{Key: "k-2", ItemID: id, Quantity: 4}) ||
		f.discardMany[0].Key != "k-3" || len(f.discardMany[0].ItemIDs) != 2 || f.discardMany[0].ItemIDs[1] != ids[1] ||
		f.wardrobe[0] != (item.WardrobeRequest{Key: "k-4", ItemID: id}) ||
		f.shopBuys[0] != (item.ShopBuyRequest{Key: "k-5", TemplateID: "red_potion", Quantity: 3}) ||
		f.shopSells[0].Key != "k-6" || len(f.shopSells[0].ItemIDs) != 2 || f.shopSells[0].ItemIDs[0] != id ||
		f.buyBacks[0] != (item.BuyBackRequest{Key: "k-7", Sale: sale}) ||
		f.lists[0] != (item.ListRequest{Key: "k-8", ItemID: id, Quantity: 2, Price: 90}) ||
		f.unlists[0] != (item.UnlistRequest{Key: "k-9", Listing: listing}) ||
		f.marketBuys[0] != (item.MarketBuyRequest{Key: "k-10", Listing: listing}) ||
		f.collects[0] != (item.CollectRequest{Key: "k-11"}) {
		t.Fatalf("sent %+v", f)
	}
}

// A browse and a seller's own list keep every field, the roll too, and copy it.
func TestABrowseAndASellersOwnListKeepTheirFields(t *testing.T) {
	roll := &progression.ItemStats{PhysicalAttack: 12}
	listing, seller := uuidv7.New(), kernel.NewCharacterID()
	soon := time.Now().Add(time.Hour)
	f := &itemFake{
		listings: []item.Listing{{
			ID: listing, Seller: seller, Template: "iron_sword", Quantity: 1, Price: 100, Stats: roll,
			Enhancement: 2, State: "open", ListedAt: soon, Expires: soon, Fee: 5,
		}},
		waiting: []item.Item{
			{ID: kernel.NewItemID(), TemplateID: "slime_gel", Quantity: 3, Stats: roll, Enhancement: 1},
		},
		sales: []item.Sale{{ID: uuidv7.New(), Template: "wooden_sword", Quantity: 1, Price: 56, Stats: roll}},
	}
	items := adapter.NewItems(f)
	found, err := items.Search(
		t.Context(),
		economy.MarketSearch{
			Kinds:          []string{"weapon"},
			Name:           "sword",
			MinLevel:       3,
			MinEnhancement: 1,
			Sort:           "price",
			Page:           2,
		},
	)
	l := economy.Listing{}
	if len(found) == 1 {
		l = found[0]
	}
	if err != nil || l.ID != listing || l.Seller != seller || l.Template != "iron_sword" || l.Price != 100 ||
		l.Enhancement != 2 || l.State != "open" || !l.ListedAt.Equal(soon) || l.Fee != 5 ||
		l.Stats == roll || *l.Stats != *roll {
		t.Fatalf("search %+v, %v", found, err)
	}
	if s := f.searches[0]; s.Name != "sword" || s.Page != 2 || s.Kinds[0] != "weapon" || s.MinEnhancement != 1 ||
		s.Sort != "price" || s.MinLevel != 3 {
		t.Fatalf("sent %+v", s)
	}
	mine, err := items.Mine(t.Context(), seller)
	w := economy.WaitingItem{}
	if len(mine.Waiting) == 1 {
		w = mine.Waiting[0]
	}
	if err != nil || len(mine.Listings) != 1 || w.Template != "slime_gel" || w.Quantity != 3 || w.Enhancement != 1 ||
		w.Stats == roll || *w.Stats != *roll {
		t.Fatalf("mine %+v, %v", mine, err)
	}
	sales, err := items.Sales(t.Context(), who)
	if err != nil || len(sales) != 1 || sales[0].Price != 56 || sales[0].Stats == roll || *sales[0].Stats != *roll {
		t.Fatalf("sales %+v, %v", sales, err)
	}
}

// A refusal by a rule stays one; a shop or market failure that is no rule may pass on a retry.
func TestAShopFailureKeepsARuleAndOtherwiseIsTransient(t *testing.T) {
	ctx := t.Context()
	f := &itemFake{err: kernel.ErrListingGone}
	items := adapter.NewItems(f)
	if err := items.MarketBuy(ctx, who, economy.MarketBuyRequest{}); !errors.Is(err, kernel.ErrListingGone) {
		t.Fatalf("a refusal: %v", err)
	}
	f.err = errors.New("connection refused")
	for name, err := range map[string]error{
		"buy":     items.Buy(ctx, who, economy.ShopBuyRequest{}),
		"sell":    items.Sell(ctx, who, economy.ShopSellRequest{}),
		"list":    items.List(ctx, who, economy.ListRequest{}),
		"collect": items.Collect(ctx, who, economy.CollectRequest{}),
	} {
		if !errors.Is(err, transient.ErrUnavailable) || kernel.IsRule(err) {
			t.Fatalf("%s: %v, want a transient failure", name, err)
		}
	}
	if _, err := items.Sales(ctx, who); !errors.Is(err, transient.ErrUnavailable) {
		t.Fatalf("sales: %v", err)
	}
	if _, err := items.Search(ctx, economy.MarketSearch{}); !errors.Is(err, transient.ErrUnavailable) {
		t.Fatalf("search: %v", err)
	}
}
