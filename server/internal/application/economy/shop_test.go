package economy_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/economy"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// content is the game data: a shopkeeper who sells a potion and a sword, a broker, and an NPC who keeps neither.
type content struct{}

func (content) NPC(id string) (gamedata.NPC, bool) {
	switch id {
	case "keeper":
		return gamedata.NPC{
			ID:   id,
			Shop: &gamedata.Shop{Potions: []string{"red_potion"}, Gear: []string{"wooden_sword"}},
		}, true
	case "broker":
		return gamedata.NPC{ID: id, Broker: true}, true
	case "guide":
		return gamedata.NPC{ID: id}, true
	}
	return gamedata.NPC{}, false
}

func (content) Item(id string) (gamedata.Item, bool) {
	prices := map[string]int64{"red_potion": 10, "wooden_sword": 56, "dragonfang": 9000}
	p, ok := prices[id]
	return gamedata.Item{Price: p}, ok
}

// A shop command and a market command at the counter that serves it, each by its facade call.
var counters = map[string]struct {
	npc  string
	role economy.Role
	ask  func(m *economy.Module, npc string) error
}{
	"shop open": {"keeper", economy.Shopkeeper, func(m *economy.Module, npc string) error {
		_, err := m.ShopOpen(context.Background(), who, npc)
		return err
	}},
	"shop buy": {"keeper", economy.Shopkeeper, func(m *economy.Module, npc string) error {
		return m.ShopBuy(
			context.Background(),
			who,
			npc,
			economy.ShopBuyRequest{Key: "k", Template: "red_potion", Quantity: 1},
		)
	}},
	"shop sell": {"keeper", economy.Shopkeeper, func(m *economy.Module, npc string) error {
		return m.ShopSell(
			context.Background(),
			who,
			npc,
			economy.ShopSellRequest{Key: "k", ItemIDs: []kernel.ItemID{kernel.NewItemID()}},
		)
	}},
	"shop buy back": {"keeper", economy.Shopkeeper, func(m *economy.Module, npc string) error {
		return m.ShopBuyBack(context.Background(), who, npc, economy.BuyBackRequest{Key: "k", Sale: uuidv7.New()})
	}},
	"market search": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		_, err := m.MarketSearch(context.Background(), who, npc, economy.MarketSearch{Name: "sword"})
		return err
	}},
	"market mine": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		_, err := m.MarketMine(context.Background(), who, npc)
		return err
	}},
	"market list": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		return m.MarketList(
			context.Background(),
			who,
			npc,
			economy.ListRequest{Key: "k", ItemID: kernel.NewItemID(), Quantity: 1, Price: 10},
		)
	}},
	"market unlist": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		return m.MarketUnlist(context.Background(), who, npc, economy.UnlistRequest{Key: "k", Listing: uuidv7.New()})
	}},
	"market buy": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		return m.MarketBuy(context.Background(), who, npc, economy.MarketBuyRequest{Key: "k", Listing: uuidv7.New()})
	}},
	"market collect": {"broker", economy.Broker, func(m *economy.Module, npc string) error {
		return m.MarketCollect(context.Background(), who, npc, economy.CollectRequest{Key: "k"})
	}},
}

func TestAShopOpensWithItsStockAtItsPricesAndTheSalesToBuyBack(t *testing.T) {
	sale := economy.ShopSale{ID: uuidv7.New(), Template: "wooden_sword", Quantity: 1, Price: 56}
	w, it := &fakeWorld{}, &items{sales: []economy.ShopSale{sale}}
	opened, err := newModule(w, it).ShopOpen(t.Context(), who, "keeper")
	if err != nil {
		t.Fatal(err)
	}
	want := []economy.ShopItem{{Template: "red_potion", Price: 10}, {Template: "wooden_sword", Price: 56}}
	if !slices.Equal(opened.Shop.Items, want) || opened.Shop.Sells("dragonfang") {
		t.Fatalf("stock %+v, want %+v, potions first", opened.Shop, want)
	}
	if len(opened.Sales) != 1 || opened.Sales[0].ID != sale.ID {
		t.Fatalf("sales %+v", opened.Sales)
	}
}

// The world is asked first, each time, for the right counter and the connection's character; one that says no ends the command before the item module hears of it.
func TestACommandAtACounterIsRefusedWhenTheWorldSaysTheCharacterIsNotThere(t *testing.T) {
	for name, c := range counters {
		t.Run(name, func(t *testing.T) {
			for _, refusal := range []error{kernel.ErrNpcOutOfReach, kernel.ErrCharacterDead, transient.ErrUnavailable} {
				w, it := &fakeWorld{near: refusal}, &items{}
				if err := c.ask(newModule(w, it), c.npc); !errors.Is(err, refusal) {
					t.Fatalf("err = %v, want %v", err, refusal)
				}
				if len(it.calls) != 0 {
					t.Fatalf("the item module was asked: %v", it.calls)
				}
				if len(w.nears) != 1 || w.nears[0] != (nearCall{who: who, npc: c.npc, role: c.role}) {
					t.Fatalf("the world was asked %+v, want %s as %d for %+v", w.nears, c.npc, c.role, who)
				}
			}
		})
	}
}

// The shop sells what the NPC lists, which the item module trusts: any other item is unknown, and the item module is not asked.
func TestABuyOfWhatTheShopDoesNotSellIsRefusedBeforeTheItemModuleHearsOfIt(t *testing.T) {
	for _, template := range []string{"dragonfang", "no_such_item"} {
		it := &items{}
		err := newModule(
			&fakeWorld{},
			it,
		).ShopBuy(t.Context(), who, "keeper", economy.ShopBuyRequest{Key: "k", Template: template, Quantity: 1})
		if !errors.Is(err, kernel.ErrUnknownItem) || len(it.calls) != 0 {
			t.Fatalf("%s: err = %v, calls %v", template, err, it.calls)
		}
	}
	it := &items{}
	err := newModule(
		&fakeWorld{},
		it,
	).ShopBuy(t.Context(), who, "guide", economy.ShopBuyRequest{Key: "k", Template: "red_potion", Quantity: 1})
	if !errors.Is(err, kernel.ErrUnknownItem) || len(it.calls) != 0 {
		t.Fatalf("a buy at an NPC that keeps no shop: err = %v, calls %v", err, it.calls)
	}
}

// What a trade holds can be neither sold to a shop nor listed.
func TestAnItemOfferedInATradeIsNeitherSoldNorListed(t *testing.T) {
	offered, free := kernel.NewItemID(), kernel.NewItemID()
	w := &fakeWorld{held: map[kernel.ItemID]bool{offered: true}}
	it := &items{}
	m := newModule(w, it)
	sell := m.ShopSell(
		t.Context(),
		who,
		"keeper",
		economy.ShopSellRequest{Key: "k", ItemIDs: []kernel.ItemID{free, offered}},
	)
	list := m.MarketList(
		t.Context(),
		who,
		"broker",
		economy.ListRequest{Key: "k", ItemID: offered, Quantity: 1, Price: 5},
	)
	if !errors.Is(sell, kernel.ErrItemHeld) || !errors.Is(list, kernel.ErrItemHeld) || len(it.calls) != 0 {
		t.Fatalf("sell: %v, list: %v, calls %v", sell, list, it.calls)
	}
	if err := m.ShopSell(
		t.Context(),
		who,
		"keeper",
		economy.ShopSellRequest{Key: "k", ItemIDs: []kernel.ItemID{free}},
	); err != nil {
		t.Fatalf("a free item: %v", err)
	}
}

// Each call reaches the item module as sent, for the actor, under its key.
func TestEachCallGoesToTheItemModuleAsSent(t *testing.T) {
	ctx := t.Context()
	it := &items{}
	m := newModule(&fakeWorld{}, it)
	ids := []kernel.ItemID{kernel.NewItemID(), kernel.NewItemID()}
	sale, listing, item := uuidv7.New(), uuidv7.New(), kernel.NewItemID()
	for _, err := range []error{
		m.ShopBuy(ctx, who, "keeper", economy.ShopBuyRequest{Key: "k-1", Template: "red_potion", Quantity: 3}),
		m.ShopSell(ctx, who, "keeper", economy.ShopSellRequest{Key: "k-2", ItemIDs: ids}),
		m.ShopBuyBack(ctx, who, "keeper", economy.BuyBackRequest{Key: "k-3", Sale: sale}),
		m.MarketList(ctx, who, "broker", economy.ListRequest{Key: "k-4", ItemID: item, Quantity: 2, Price: 400}),
		m.MarketUnlist(ctx, who, "broker", economy.UnlistRequest{Key: "k-5", Listing: listing}),
		m.MarketBuy(ctx, who, "broker", economy.MarketBuyRequest{Key: "k-6", Listing: listing}),
		m.MarketCollect(ctx, who, "broker", economy.CollectRequest{Key: "k-7"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{
		"buy",
		"sell",
		"buy back",
		"list",
		"unlist",
		"market buy",
		"collect",
	}; !slices.Equal(
		it.calls,
		want,
	) {
		t.Fatalf("calls %v, want %v", it.calls, want)
	}
	for _, a := range it.who {
		if a != who {
			t.Fatalf("a call for %+v, want %+v", a, who)
		}
	}
	if it.buys[0] != (economy.ShopBuyRequest{Key: "k-1", Template: "red_potion", Quantity: 3}) ||
		it.sells[0].Key != "k-2" || !slices.Equal(it.sells[0].ItemIDs, ids) ||
		it.backs[0] != (economy.BuyBackRequest{Key: "k-3", Sale: sale}) ||
		it.lists[0] != (economy.ListRequest{Key: "k-4", ItemID: item, Quantity: 2, Price: 400}) ||
		it.unlists[0] != (economy.UnlistRequest{Key: "k-5", Listing: listing}) ||
		it.bought[0] != (economy.MarketBuyRequest{Key: "k-6", Listing: listing}) {
		t.Fatalf("requests %+v %+v %+v %+v %+v %+v", it.buys, it.sells, it.backs, it.lists, it.unlists, it.bought)
	}
}

// A refusal by the item module, short of gold or room, reaches the player as it is.
func TestARefusalByTheItemModuleIsAnsweredAsItIs(t *testing.T) {
	for name, c := range counters {
		if name == "shop open" || name == "market search" || name == "market mine" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			if err := c.ask(
				newModule(&fakeWorld{}, &items{err: kernel.ErrNotEnoughGold}),
				c.npc,
			); !errors.Is(
				err,
				kernel.ErrNotEnoughGold,
			) {
				t.Fatalf("err = %v, want ErrNotEnoughGold", err)
			}
		})
	}
}

// A browse and a seller's own list are answered by the item module, for a broker within reach.
func TestABrokerAnswersABrowseAndTheSellersOwnList(t *testing.T) {
	listing := economy.Listing{ID: uuidv7.New(), Template: "iron_sword", Quantity: 1, Price: 400, State: "open"}
	mine := economy.MarketMine{
		Listings: []economy.Listing{listing},
		Waiting:  []economy.WaitingItem{{Item: kernel.NewItemID(), Template: "slime_gel", Quantity: 3}},
	}
	m := newModule(&fakeWorld{}, &items{found: []economy.Listing{listing}, mine: mine})
	found, err := m.MarketSearch(t.Context(), who, "broker", economy.MarketSearch{Name: "sword"})
	if err != nil || len(found) != 1 || found[0].ID != listing.ID {
		t.Fatalf("the browse %+v, %v", found, err)
	}
	got, err := m.MarketMine(t.Context(), who, "broker")
	if err != nil || len(got.Listings) != 1 || len(got.Waiting) != 1 || got.Waiting[0].Template != "slime_gel" {
		t.Fatalf("the seller's own %+v, %v", got, err)
	}
}

func TestAShopOrMarketCallTheItemModuleDoesNotAnswerInTimeIsUnavailable(t *testing.T) {
	for name, c := range counters {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if err := c.ask(newModule(&fakeWorld{}, &items{delay: 3 * time.Second}), c.npc); err != nil {
					t.Fatalf("an answer in 3 s: %v", err)
				}
				if err := c.ask(
					newModule(&fakeWorld{}, &items{delay: 4 * time.Second}),
					c.npc,
				); !errors.Is(
					err,
					transient.ErrUnavailable,
				) {
					t.Fatalf("an answer in 4 s: err = %v, want it unavailable", err)
				}
			})
		})
	}
}
