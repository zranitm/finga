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

// holds is the world: the items a character offered in a trade.
type holds struct{ held map[kernel.ItemID]bool }

func (h holds) Held(_ kernel.CharacterID, items ...kernel.ItemID) bool {
	return slices.ContainsFunc(items, func(id kernel.ItemID) bool { return h.held[id] })
}

// items is the item module, recording its calls; a call takes delay to answer, and for ever when it is negative.
type items struct {
	calls []string
	delay time.Duration
}

func (i *items) call(ctx context.Context, name string) error {
	i.calls = append(i.calls, name)
	if i.delay == 0 {
		return nil
	}
	var done <-chan time.Time
	if i.delay > 0 {
		done = time.After(i.delay)
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (i *items) Move(ctx context.Context, _ economy.Actor, _ economy.MoveRequest) error {
	return i.call(ctx, "move")
}

func (i *items) Discard(ctx context.Context, _ economy.Actor, _ economy.DiscardRequest) error {
	return i.call(ctx, "discard")
}

func (i *items) DiscardMany(ctx context.Context, _ economy.Actor, _ economy.DiscardManyRequest) error {
	return i.call(ctx, "discard many")
}

func (i *items) AddToWardrobe(ctx context.Context, _ economy.Actor, _ economy.WardrobeRequest) error {
	return i.call(ctx, "wardrobe")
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

func newModule(w holds, it *items) *economy.Module {
	return economy.New(economy.Ports{World: w, Items: it})
}

var who = economy.Actor{Account: kernel.AccountID(uuidv7.New()), Character: kernel.CharacterID(uuidv7.New())}

func TestAnItemOfferedInATradeIsRefusedBeforeTheItemModuleIsAsked(t *testing.T) {
	offered := kernel.ItemID(uuidv7.New())
	for name, ask := range commands {
		t.Run(name, func(t *testing.T) {
			it := &items{}
			m := newModule(holds{held: map[kernel.ItemID]bool{offered: true}}, it)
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
	m := newModule(holds{held: map[kernel.ItemID]bool{offered: true}}, it)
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
			if err := ask(newModule(holds{}, it), who, free); err != nil {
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
				if err := ask(newModule(holds{}, &items{delay: 3 * time.Second}), who, free); err != nil {
					t.Fatalf("an answer in 3 s: %v", err)
				}
				err := ask(newModule(holds{}, &items{delay: 4 * time.Second}), who, free)
				if !errors.Is(err, transient.ErrUnavailable) {
					t.Fatalf("an answer in 4 s: err = %v, want it unavailable", err)
				}
				err = ask(newModule(holds{}, &items{delay: -1}), who, free)
				if !errors.Is(err, transient.ErrUnavailable) {
					t.Fatalf("no answer: err = %v, want it unavailable", err)
				}
			})
		})
	}
}
