package instance_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// fakeShopping is the item module's shop calls, recording each as it came and answering with what a test sets.
type fakeShopping struct {
	mu       sync.Mutex
	calls    []model.ShopCall
	kinds    []string
	result   model.ShopResult
	sales    []model.ShopSale
	listings []model.Listing
	mine     model.MarketMine
	err      error
	gate     chan struct{} // when set, a call waits for it to close
}

func (f *fakeShopping) record(ctx context.Context, kind string, c model.ShopCall) (model.ShopResult, error) {
	f.mu.Lock()
	f.calls, f.kinds = append(f.calls, c), append(f.kinds, kind)
	f.mu.Unlock()
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return model.ShopResult{}, ctx.Err()
		}
	}
	return f.result, f.err
}

func (f *fakeShopping) Buy(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "buy", c)
}

func (f *fakeShopping) Sell(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "sell", c)
}

func (f *fakeShopping) BuyBack(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "buyback", c)
}

func (f *fakeShopping) Sales(context.Context, kernel.CharacterID) ([]model.ShopSale, error) {
	return f.sales, f.err
}

func (f *fakeShopping) List(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "list", c)
}

func (f *fakeShopping) Unlist(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "unlist", c)
}

func (f *fakeShopping) MarketBuy(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "marketbuy", c)
}

func (f *fakeShopping) Collect(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	return f.record(ctx, "collect", c)
}

func (f *fakeShopping) Search(context.Context, model.MarketSearch) ([]model.Listing, error) {
	return f.listings, f.err
}

func (f *fakeShopping) Mine(context.Context, kernel.CharacterID) (model.MarketMine, error) {
	return f.mine, f.err
}

func (f *fakeShopping) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// shopRun is a town with the Willowbrook shopkeeper, and a player beside it.
func shopRun(t *testing.T, shops *fakeShopping) (*instance.Instance, func(), model.Player, *worldtest.Sink) {
	t.Helper()
	data := worldtest.LoadData(t)
	inst, stop := worldtest.RunMap(
		t,
		data,
		worldtest.Town(data),
		nil,
		worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
	)
	p := besideNPC(t, data, "Ayla", "willowbrook_shopkeeper")
	p.Level, p.Connection = 2, "c1"
	return inst, stop, p, join(t, inst, p)
}

func asyncErr(f func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	return done
}

func TestAShopOpensWithItsStockAtItsPricesAndTheSalesToBuyBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sale := model.ShopSale{ID: uuidv7.New(), Template: "wooden_sword", Quantity: 1, Price: 56}
		shops := &fakeShopping{sales: []model.ShopSale{sale}}
		inst, stop, p, _ := shopRun(t, shops)
		defer stop()
		data := worldtest.LoadData(t)
		keeper, _ := data.NPC("willowbrook_shopkeeper")
		done := make(chan model.ShopOpened, 1)
		go func() {
			opened, err := inst.ShopOpen(context.Background(), p.ID, "c1", "willowbrook_shopkeeper")
			if err != nil {
				t.Error(err)
			}
			done <- opened
		}()
		tick(3)
		opened := <-done
		if len(opened.Shop.Items) != len(keeper.Shop.Potions)+len(keeper.Shop.Gear) ||
			!opened.Shop.Sells("red_potion") ||
			opened.Shop.Sells("orange_potion") ||
			opened.Shop.Sells("dragonfang") {
			t.Fatalf("stock %+v", opened.Shop)
		}
		if potion, _ := data.Item(
			"red_potion",
		); opened.Shop.Items[0] != (model.ShopItem{Template: "red_potion", Price: potion.Price}) {
			t.Fatalf("the first item %+v, want the red potion at its price", opened.Shop.Items[0])
		}
		if len(opened.Sales) != 1 || opened.Sales[0].ID != sale.ID {
			t.Fatalf("sales %+v", opened.Sales)
		}
	})
}

func TestABuyIsMadeOnceTheShopCheckedAndTheItemModuleAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shops := &fakeShopping{gate: make(chan struct{}), result: model.ShopResult{
			Items: model.Inventory{
				Revision: 9,
				Slots: []model.Slot{
					{
						Tab:  gamedata.Use,
						Slot: 0,
						Item: &model.SlotItem{ID: kernel.NewItemID(), Template: "red_potion", Quantity: 3},
					},
				},
			},
			Wallet: &model.Wallet{Balance: 410, Delta: -90, Revision: 41},
		}}
		inst, stop, p, s := shopRun(t, shops)
		defer stop()
		done := asyncErr(func() error {
			return inst.ShopBuy(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-1", "red_potion", 3)
		})
		tick(3)
		if n := len(eventsOf[model.WalletChanged](s)); n != 0 {
			t.Fatalf("%d wallet changes before the item module answered", n)
		}
		close(shops.gate)
		tick(2)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if c := shops.calls[0]; c.Character != p.ID || c.Account != p.Account || c.Key != "k-1" ||
			c.Template != "red_potion" ||
			c.Quantity != 3 {
			t.Fatalf("call %+v", c)
		}
		inv, wallet := eventsOf[model.InventoryChanged](s), eventsOf[model.WalletChanged](s)
		if len(inv) != 1 || inv[0].Revision != 9 || inv[0].Slots[0].Item.Quantity != 3 {
			t.Fatalf("inventory changes %+v", inv)
		}
		if len(wallet) != 1 || wallet[0].Balance != 410 || wallet[0].Delta != -90 || wallet[0].Cause != "shop" ||
			wallet[0].Revision != 41 {
			t.Fatalf("wallet changes %+v", wallet)
		}
	})
}

func TestASaleAndABuyBackGoToTheItemModuleAsSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shops := &fakeShopping{result: model.ShopResult{Wallet: &model.Wallet{Balance: 56, Delta: 56}}}
		inst, stop, p, s := shopRun(t, shops)
		defer stop()
		items := []kernel.ItemID{kernel.NewItemID(), kernel.NewItemID()}
		sale := uuidv7.New()
		for _, f := range []func() error{
			func() error {
				return inst.ShopSell(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-1", items)
			},
			func() error {
				return inst.ShopBuyBack(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-2", sale)
			},
		} {
			done := asyncErr(f)
			tick(3)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		if shops.kinds[0] != "sell" || len(shops.calls[0].Items) != 2 || shops.calls[0].Items[1] != items[1] ||
			shops.kinds[1] != "buyback" ||
			shops.calls[1].Sale != sale ||
			shops.calls[1].Key != "k-2" {
			t.Fatalf("calls %v %+v", shops.kinds, shops.calls)
		}
		if n := len(eventsOf[model.WalletChanged](s)); n != 2 {
			t.Fatalf("%d wallet changes, want 2", n)
		}
	})
}

// The world checks the shop each time: the item module trusts it for the stock, and for the player's place.
func TestAShopCallIsRefusedBeforeTheItemModuleHearsOfIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shops := &fakeShopping{}
		inst, stop, p, _ := shopRun(t, shops)
		defer stop()
		buy := func(conn, npc, template string) error {
			done := asyncErr(func() error {
				return inst.ShopBuy(context.Background(), p.ID, conn, npc, "k-1", template, 1)
			})
			tick(3)
			return <-done
		}
		for _, c := range []struct {
			name, conn, npc, template string
			want                      error
		}{
			{"an item the shopkeeper doesn't sell", "c1", "willowbrook_shopkeeper", "dragonfang", kernel.ErrUnknownItem},
			{"a potion only another region's shop sells", "c1", "willowbrook_shopkeeper", "white_potion", kernel.ErrUnknownItem},
			{"an NPC out of reach", "c1", "town_guide", "red_potion", kernel.ErrNpcOutOfReach},
			{"an NPC on another map", "c1", "palmwater_shopkeeper", "red_potion", kernel.ErrNpcOutOfReach},
			{"no such NPC", "c1", "nobody", "red_potion", kernel.ErrNpcOutOfReach},
			{"a connection that doesn't hold the character", "c2", "willowbrook_shopkeeper", "red_potion", transient.ErrUnavailable},
		} {
			if err := buy(c.conn, c.npc, c.template); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		worldtest.Walk(inst, p.ID, 0, sim.Input{Right: true}, 10) // 2.5 m aside: out of reach
		if err := buy("c1", "willowbrook_shopkeeper", "red_potion"); !errors.Is(err, kernel.ErrNpcOutOfReach) {
			t.Fatalf("out of reach: %v", err)
		}
		if n := shops.count(); n != 0 {
			t.Fatalf("the item module heard of %d calls, want none", n)
		}
	})
}

func TestAnNPCWithinReachThatKeepsNoShopSellsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		shops := &fakeShopping{}
		inst, stop := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			nil,
			worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
		)
		defer stop()
		p := besideNPC(t, data, "Ayla", "town_guide")
		p.Level, p.Connection = 2, "c1"
		join(t, inst, p)
		done := asyncErr(func() error {
			return inst.ShopBuy(context.Background(), p.ID, "c1", "town_guide", "k-1", "red_potion", 1)
		})
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrNpcOutOfReach) || shops.count() != 0 {
			t.Fatalf("the guide's shop: %v, %d calls", err, shops.count())
		}
	})
}

// A refusal by the item module, short of gold or room, reaches the player and changes nothing they hear of.
func TestAShopCallTheItemModuleRefusesTellsThePlayerNothingMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shops := &fakeShopping{err: kernel.ErrNotEnoughGold}
		inst, stop, p, s := shopRun(t, shops)
		defer stop()
		done := asyncErr(func() error {
			return inst.ShopBuy(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-1", "red_potion", 1)
		})
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrNotEnoughGold) {
			t.Fatalf("err = %v, want ErrNotEnoughGold", err)
		}
		if n := len(eventsOf[model.WalletChanged](s)) + len(eventsOf[model.InventoryChanged](s)); n != 0 {
			t.Fatalf("%d changes told after a refusal", n)
		}
	})
}

func TestAShopCallWhileDeadIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(
			t,
			data,
			arena(t, time.Hour),
			nil,
			worldtest.Options{Transfer: &transferRecorder{}, ItemCalls: runningPool(t)},
		)
		defer stop()
		tick(1)
		p := warriorAt(nextToSlime)
		p.HP, p.Connection = 1, "c1"
		untilDead(t, join(t, inst, p), p.ID)
		tick(1)
		done := asyncErr(func() error {
			return inst.ShopBuy(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-1", "red_potion", 1)
		})
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrCharacterDead) {
			t.Fatalf("err = %v, want ErrCharacterDead", err)
		}
	})
}

// notified records the sales the world told sellers of.
type notified struct {
	mu   sync.Mutex
	sold []model.SoldNotice
}

func (n *notified) Sold(s model.SoldNotice) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sold = append(n.sold, s)
}

// brokerRun is a town with the Willowbrook broker, and a player beside it.
func brokerRun(
	t *testing.T,
	shops *fakeShopping,
	told *notified,
) (*instance.Instance, func(), model.Player, *worldtest.Sink) {
	t.Helper()
	data := worldtest.LoadData(t)
	opts := worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour}
	if told != nil {
		opts.Notify = told
	}
	inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, opts)
	p := besideNPC(t, data, "Ayla", "willowbrook_broker")
	p.Level, p.Connection = 2, "c1"
	return inst, stop, p, join(t, inst, p)
}

// A buy from a broker pays on the tick once the item module answered, tells the player the slots and the gold under the cause market, and tells the world of the sale, so the seller hears wherever they are.
func TestAMarketBuyIsAppliedAndItsSellerIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seller := kernel.NewCharacterID()
		sold := model.SoldNotice{Seller: seller, Template: "iron_sword", Quantity: 1, Price: 400, Fee: 20, Balance: 380}
		shops := &fakeShopping{result: model.ShopResult{
			Items: model.Inventory{
				Revision: 9,
				Slots: []model.Slot{
					{
						Tab:  gamedata.Equip,
						Slot: 0,
						Item: &model.SlotItem{ID: kernel.NewItemID(), Template: "iron_sword", Quantity: 1},
					},
				},
			},
			Wallet: &model.Wallet{Balance: 600, Delta: -400, Revision: 52},
			Sold:   &sold,
		}}
		told := &notified{}
		inst, stop, p, s := brokerRun(t, shops, told)
		defer stop()
		listing := uuidv7.New()
		done := asyncErr(func() error {
			return inst.MarketBuy(context.Background(), p.ID, "c1", "willowbrook_broker", "k-1", listing)
		})
		tick(3)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if c := shops.calls[0]; shops.kinds[0] != "marketbuy" || c.Listing != listing || c.Key != "k-1" ||
			c.Character != p.ID {
			t.Fatalf("the item module got %v %+v", shops.kinds, c)
		}
		wallet := eventsOf[model.WalletChanged](s)
		if inv := eventsOf[model.InventoryChanged](
			s,
		); len(inv) != 1 || inv[0].Revision != 9 || len(wallet) != 1 || wallet[0].Cause != "market" || wallet[0].Delta != -400 ||
			wallet[0].Revision != 52 {
			t.Fatalf("the buyer heard %+v and %+v", eventsOf[model.InventoryChanged](s), wallet)
		}
		if len(told.sold) != 1 || told.sold[0] != sold {
			t.Fatalf("the world was told of %+v", told.sold)
		}
	})
}

// The seller on a map is told of a sale as the world finds them: the notice and the gold, as their wallet stands.
func TestASellerOnTheMapHearsOfTheSale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop, p, s := brokerRun(t, &fakeShopping{}, nil)
		defer stop()
		if err := inst.TellSold(
			model.SoldNotice{
				Seller:   p.ID,
				Template: "iron_sword",
				Quantity: 1,
				Price:    400,
				Fee:      20,
				Balance:  1380,
				Revision: 63,
			},
		); err != nil {
			t.Fatal(err)
		}
		tick(2)
		sold, wallet := eventsOf[model.MarketSold](s), eventsOf[model.WalletChanged](s)
		if len(sold) != 1 || sold[0].Price != 400 || sold[0].Fee != 20 || sold[0].Balance != 1380 || len(wallet) != 1 ||
			wallet[0].Delta != 380 ||
			wallet[0].Balance != 1380 ||
			wallet[0].Cause != "market" ||
			wallet[0].Revision != 63 {
			t.Fatalf("the seller heard %+v and %+v", sold, wallet)
		}
		if err := inst.TellSold(model.SoldNotice{Seller: kernel.NewCharacterID(), Template: "iron_sword"}); err != nil {
			t.Fatal(err) // a seller not on this map: nothing to tell
		}
		tick(2)
		if n := len(eventsOf[model.MarketSold](s)); n != 1 {
			t.Fatalf("%d sale notices, want 1", n)
		}
	})
}

// A broker serves the marketplace only: a shopkeeper isn't one, and a broker keeps no shop, whatever is asked; the item module hears of neither.
func TestABrokerAndAShopkeeperEachServeTheirOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shops := &fakeShopping{}
		inst, stop, p, _ := brokerRun(t, shops, nil)
		defer stop()
		ctx := context.Background()
		for name, call := range map[string]func() error{
			"a shop buy from a broker": func() error {
				return inst.ShopBuy(ctx, p.ID, "c1", "willowbrook_broker", "k-1", "red_potion", 1)
			},
			"a market buy from a broker out of reach": func() error {
				return inst.MarketBuy(ctx, p.ID, "c1", "palmwater_broker", "k-2", uuidv7.New())
			},
			"a market listing at a shopkeeper": func() error {
				return inst.MarketList(ctx, p.ID, "c1", "willowbrook_shopkeeper", "k-3", kernel.NewItemID(), 1, 10)
			},
			"a market buy at the guide": func() error {
				return inst.MarketBuy(ctx, p.ID, "c1", "town_guide", "k-4", uuidv7.New())
			},
		} {
			done := asyncErr(call)
			tick(3)
			if err := <-done; !errors.Is(err, kernel.ErrNpcOutOfReach) {
				t.Fatalf("%s: %v, want ErrNpcOutOfReach", name, err)
			}
		}
		if n := shops.count(); n != 0 {
			t.Fatalf("the item module heard of %d calls", n)
		}
	})
}

// A browse and a seller's own list are answered by the item module through a broker within reach.
func TestABrokerAnswersABrowseAndTheSellersOwnList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		listing := model.Listing{ID: uuidv7.New(), Template: "iron_sword", Quantity: 1, Price: 400, State: "open"}
		shops := &fakeShopping{
			listings: []model.Listing{listing},
			mine: model.MarketMine{
				Listings: []model.Listing{listing},
				Waiting:  []model.WaitingItem{{Item: kernel.NewItemID(), Template: "slime_gel", Quantity: 3}},
			},
		}
		inst, stop, p, _ := brokerRun(t, shops, nil)
		defer stop()
		found := make(chan []model.Listing, 1)
		mine := make(chan model.MarketMine, 1)
		go func() {
			l, err := inst.MarketSearch(
				context.Background(),
				p.ID,
				"c1",
				"willowbrook_broker",
				model.MarketSearch{Name: "sword"},
			)
			if err != nil {
				t.Error(err)
			}
			found <- l
			m, err := inst.MarketMine(context.Background(), p.ID, "c1", "willowbrook_broker")
			if err != nil {
				t.Error(err)
			}
			mine <- m
		}()
		tick(6)
		if l := <-found; len(l) != 1 || l[0].ID != listing.ID {
			t.Fatalf("the browse %+v", l)
		}
		if m := <-mine; len(m.Listings) != 1 || len(m.Waiting) != 1 || m.Waiting[0].Template != "slime_gel" {
			t.Fatalf("the seller's own %+v", m)
		}
	})
}

// A shopkeeper within reach is no broker: the marketplace's commands are refused at its stall.
func TestAMarketCommandAtAShopkeeperIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		shops := &fakeShopping{}
		inst, stop := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			nil,
			worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
		)
		defer stop()
		p := besideNPC(t, data, "Ayla", "willowbrook_shopkeeper")
		p.Level, p.Connection = 2, "c1"
		join(t, inst, p)
		done := asyncErr(func() error {
			return inst.MarketBuy(context.Background(), p.ID, "c1", "willowbrook_shopkeeper", "k-1", uuidv7.New())
		})
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrNpcOutOfReach) || shops.count() != 0 {
			t.Fatalf("a market buy at a shopkeeper: %v, %d calls", err, shops.count())
		}
	})
}
