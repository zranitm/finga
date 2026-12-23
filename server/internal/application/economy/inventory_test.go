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

// fakeWorld is the world: the items a character offered in a trade, and the NPCs it stands near.
type fakeWorld struct {
	held  map[kernel.ItemID]bool
	near  error // what Near answers
	nears []nearCall
}

// nearCall is a check of a character's place at an NPC, as the world got it.
type nearCall struct {
	who  economy.Actor
	npc  string
	role economy.Role
}

func (w *fakeWorld) Held(_ kernel.CharacterID, items ...kernel.ItemID) bool {
	return slices.ContainsFunc(items, func(id kernel.ItemID) bool { return w.held[id] })
}

func (w *fakeWorld) Near(_ context.Context, who economy.Actor, npc string, role economy.Role) error {
	w.nears = append(w.nears, nearCall{who, npc, role})
	return w.near
}

// items is the item module, recording its calls; a call takes delay to answer, and for ever when it is negative.
type items struct {
	calls   []string
	delay   time.Duration
	err     error // what every call fails with
	sales   []economy.ShopSale
	found   []economy.Listing
	mine    economy.MarketMine
	buys    []economy.ShopBuyRequest
	sells   []economy.ShopSellRequest
	backs   []economy.BuyBackRequest
	lists   []economy.ListRequest
	unlists []economy.UnlistRequest
	bought  []economy.MarketBuyRequest
	who     []economy.Actor // who each call was for
}

func (i *items) call(ctx context.Context, name string, who economy.Actor) error {
	i.calls, i.who = append(i.calls, name), append(i.who, who)
	if i.delay != 0 {
		var done <-chan time.Time
		if i.delay > 0 {
			done = time.After(i.delay)
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return i.err
}

func (i *items) Sales(ctx context.Context, who economy.Actor) ([]economy.ShopSale, error) {
	return i.sales, i.call(ctx, "sales", who)
}

func (i *items) Buy(ctx context.Context, who economy.Actor, r economy.ShopBuyRequest) error {
	i.buys = append(i.buys, r)
	return i.call(ctx, "buy", who)
}

func (i *items) Sell(ctx context.Context, who economy.Actor, r economy.ShopSellRequest) error {
	i.sells = append(i.sells, r)
	return i.call(ctx, "sell", who)
}

func (i *items) BuyBack(ctx context.Context, who economy.Actor, r economy.BuyBackRequest) error {
	i.backs = append(i.backs, r)
	return i.call(ctx, "buy back", who)
}

func (i *items) Search(ctx context.Context, _ economy.MarketSearch) ([]economy.Listing, error) {
	return i.found, i.call(ctx, "search", economy.Actor{})
}

func (i *items) Mine(ctx context.Context, seller kernel.CharacterID) (economy.MarketMine, error) {
	return i.mine, i.call(ctx, "mine", economy.Actor{Character: seller})
}

func (i *items) List(ctx context.Context, who economy.Actor, r economy.ListRequest) error {
	i.lists = append(i.lists, r)
	return i.call(ctx, "list", who)
}

func (i *items) Unlist(ctx context.Context, who economy.Actor, r economy.UnlistRequest) error {
	i.unlists = append(i.unlists, r)
	return i.call(ctx, "unlist", who)
}

func (i *items) MarketBuy(ctx context.Context, who economy.Actor, r economy.MarketBuyRequest) error {
	i.bought = append(i.bought, r)
	return i.call(ctx, "market buy", who)
}

func (i *items) Collect(ctx context.Context, who economy.Actor, _ economy.CollectRequest) error {
	return i.call(ctx, "collect", who)
}

func (i *items) Move(ctx context.Context, who economy.Actor, _ economy.MoveRequest) error {
	return i.call(ctx, "move", who)
}

func (i *items) Discard(ctx context.Context, who economy.Actor, _ economy.DiscardRequest) error {
	return i.call(ctx, "discard", who)
}

func (i *items) DiscardMany(ctx context.Context, who economy.Actor, _ economy.DiscardManyRequest) error {
	return i.call(ctx, "discard many", who)
}

func (i *items) AddToWardrobe(ctx context.Context, who economy.Actor, _ economy.WardrobeRequest) error {
	return i.call(ctx, "wardrobe", who)
}

// commands is each inventory command, asked for the items.
var commands = map[string]func(m *economy.Module, who economy.Actor, ids ...kernel.ItemID) error{
	"move": func(m *economy.Module, who economy.Actor, ids ...kernel.ItemID) error {
		return m.Move(
			context.Background(),
			who,
			economy.MoveRequest{Key: "k", ItemID: ids[0], Tab: gamedata.Use, Slot: 1},
		)
	},
	"discard": func(m *economy.Module, who economy.Actor, ids ...kernel.ItemID) error {
		return m.Discard(context.Background(), who, economy.DiscardRequest{Key: "k", ItemID: ids[0], Quantity: 1})
	},
	"discard many": func(m *economy.Module, who economy.Actor, ids ...kernel.ItemID) error {
		return m.DiscardMany(context.Background(), who, economy.DiscardManyRequest{Key: "k", ItemIDs: ids})
	},
	"wardrobe": func(m *economy.Module, who economy.Actor, ids ...kernel.ItemID) error {
		return m.AddToWardrobe(context.Background(), who, economy.WardrobeRequest{Key: "k", ItemID: ids[0]})
	},
}

// newModule is the module over the fakes, and game data.
func newModule(w *fakeWorld, it *items) *economy.Module {
	return economy.New(economy.Ports{World: w, Items: it, Content: content{}})
}

var who = economy.Actor{Account: kernel.AccountID(uuidv7.New()), Character: kernel.CharacterID(uuidv7.New())}

func TestAnItemOfferedInATradeIsRefusedBeforeTheItemModuleIsAsked(t *testing.T) {
	offered := kernel.ItemID(uuidv7.New())
	for name, ask := range commands {
		t.Run(name, func(t *testing.T) {
			it := &items{}
			m := newModule(&fakeWorld{held: map[kernel.ItemID]bool{offered: true}}, it)
			if err := ask(m, who, offered); !errors.Is(err, kernel.ErrItemHeld) {
				t.Fatalf("err = %v, want ErrItemHeld", err)
			}
			if len(it.calls) != 0 {
				t.Fatalf("the item module was asked: %v", it.calls)
			}
		})
	}
}

func TestABatchWithOneItemOfferedInATradeIsRefusedWhole(t *testing.T) {
	offered, free := kernel.ItemID(uuidv7.New()), kernel.ItemID(uuidv7.New())
	it := &items{}
	m := newModule(&fakeWorld{held: map[kernel.ItemID]bool{offered: true}}, it)
	if err := commands["discard many"](m, who, free, offered); !errors.Is(err, kernel.ErrItemHeld) {
		t.Fatalf("err = %v, want ErrItemHeld", err)
	}
	if len(it.calls) != 0 {
		t.Fatalf("the item module was asked: %v", it.calls)
	}
}

func TestAFreeItemGoesToTheItemModule(t *testing.T) {
	free := kernel.ItemID(uuidv7.New())
	for name, ask := range commands {
		t.Run(name, func(t *testing.T) {
			it := &items{}
			if err := ask(newModule(&fakeWorld{}, it), who, free); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(it.calls, []string{name}) {
				t.Fatalf("calls = %v, want one %s", it.calls, name)
			}
		})
	}
}

func TestAnItemModuleThatDoesNotAnswerInThreeAndAHalfSecondsIsUnavailable(t *testing.T) {
	free := kernel.ItemID(uuidv7.New())
	for name, ask := range commands {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if err := ask(newModule(&fakeWorld{}, &items{delay: 3 * time.Second}), who, free); err != nil {
					t.Fatalf("an answer in 3 s: %v", err)
				}
				err := ask(newModule(&fakeWorld{}, &items{delay: 4 * time.Second}), who, free)
				if !errors.Is(err, transient.ErrUnavailable) {
					t.Fatalf("an answer in 4 s: err = %v, want it unavailable", err)
				}
				err = ask(newModule(&fakeWorld{}, &items{delay: -1}), who, free)
				if !errors.Is(err, transient.ErrUnavailable) {
					t.Fatalf("no answer: err = %v, want it unavailable", err)
				}
			})
		})
	}
}
