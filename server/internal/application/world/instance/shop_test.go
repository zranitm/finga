package instance_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
)

// fakeShopping is the item module's shop calls, recording each as it came and answering with what a test sets.
type fakeShopping struct {
	mu     sync.Mutex
	calls  []model.ShopCall
	kinds  []string
	result model.ShopResult
	sales  []model.ShopSale
	err    error
	gate   chan struct{} // when set, a call waits for it to close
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

func (f *fakeShopping) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// shopRun is a town with the Willowbrook shopkeeper, and a player beside it.
func shopRun(t *testing.T, shops *fakeShopping) (*instance.Instance, func(), model.Player, *worldtest.Sink) {
	t.Helper()
	data := worldtest.LoadData(t)
	inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour})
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
		sale := model.ShopSale{ID: uuid.New(), Template: "wooden_sword", Quantity: 1, Price: 56}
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
		if len(opened.Shop.Items) != len(keeper.Shop.Potions)+len(keeper.Shop.Gear) || !opened.Shop.Sells("red_potion") || opened.Shop.Sells("orange_potion") || opened.Shop.Sells("dragonfang") {
			t.Fatalf("stock %+v", opened.Shop)
		}
		if potion, _ := data.Item("red_potion"); opened.Shop.Items[0] != (model.ShopItem{Template: "red_potion", Price: potion.Price}) {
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
			Items:  model.Inventory{Revision: 9, Slots: []model.Slot{{Tab: gamedata.Use, Slot: 0, Item: &model.SlotItem{ID: kernel.NewItemID(), Template: "red_potion", Quantity: 3}}}},
			Wallet: &model.Wallet{Balance: 410, Delta: -90},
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
		if c := shops.calls[0]; c.Character != p.ID || c.Account != p.Account || c.Key != "k-1" || c.Template != "red_potion" || c.Quantity != 3 {
			t.Fatalf("call %+v", c)
		}
		inv, wallet := eventsOf[model.InventoryChanged](s), eventsOf[model.WalletChanged](s)
		if len(inv) != 1 || inv[0].Revision != 9 || inv[0].Slots[0].Item.Quantity != 3 {
			t.Fatalf("inventory changes %+v", inv)
		}
		if len(wallet) != 1 || wallet[0].Balance != 410 || wallet[0].Delta != -90 || wallet[0].Cause != "shop" {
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
		sale := uuid.New()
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
		if shops.kinds[0] != "sell" || len(shops.calls[0].Items) != 2 || shops.calls[0].Items[1] != items[1] || shops.kinds[1] != "buyback" || shops.calls[1].Sale != sale || shops.calls[1].Key != "k-2" {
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
			{"an item the shopkeeper doesn't sell", "c1", "willowbrook_shopkeeper", "dragonfang", model.ErrNotInStock},
			{"a potion only another region's shop sells", "c1", "willowbrook_shopkeeper", "white_potion", model.ErrNotInStock},
			{"an NPC out of reach", "c1", "town_guide", "red_potion", model.ErrNpcOutOfReach},
			{"an NPC on another map", "c1", "palmwater_shopkeeper", "red_potion", model.ErrNpcOutOfReach},
			{"no such NPC", "c1", "nobody", "red_potion", model.ErrNpcOutOfReach},
			{"a connection that doesn't hold the character", "c2", "willowbrook_shopkeeper", "red_potion", transient.ErrUnavailable},
		} {
			if err := buy(c.conn, c.npc, c.template); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		worldtest.Walk(inst, p.ID, 0, sim.Input{Right: true}, 10) // 2.5 m aside: out of reach
		if err := buy("c1", "willowbrook_shopkeeper", "red_potion"); !errors.Is(err, model.ErrNpcOutOfReach) {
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
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{Shopping: shops, ItemCalls: runningPool(t), CheckpointInterval: time.Hour})
		defer stop()
		p := besideNPC(t, data, "Ayla", "town_guide")
		p.Level, p.Connection = 2, "c1"
		join(t, inst, p)
		done := asyncErr(func() error {
			return inst.ShopBuy(context.Background(), p.ID, "c1", "town_guide", "k-1", "red_potion", 1)
		})
		tick(3)
		if err := <-done; !errors.Is(err, model.ErrNpcOutOfReach) || shops.count() != 0 {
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
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{Transfer: &transferRecorder{}, ItemCalls: runningPool(t)})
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
		if err := <-done; !errors.Is(err, model.ErrCharacterDead) {
			t.Fatalf("err = %v, want ErrCharacterDead", err)
		}
	})
}
