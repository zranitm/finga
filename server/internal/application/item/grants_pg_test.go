package item_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/item"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/gamedatatest"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/internal/repository/dbtest"
	repository "finga/internal/repository/item"
	"finga/internal/repository/item/itemtest"
	"finga/pkg/dbx"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// These rules are about transactions, so they run against real Postgres.

type harness struct {
	pool  *pgxpool.Pool
	store *repository.Store
	svc   *application.Module
	data  *gamedata.Data
	actor model.Actor
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	data := gamedatatest.Shipped(t)
	pool := dbtest.DB(t)
	store := repository.New(pool, nil)
	return &harness{
		pool:  pool,
		store: store,
		svc: application.NewModuleOver(
			application.Deps{
				Store:   store,
				Content: data,
				Dice:    application.SystemDice(),
				Logger:  slog.New(slog.DiscardHandler),
			},
		),
		data:  data,
		actor: model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()},
	}
}

func (h *harness) add(t *testing.T, key, template string, qty int) application.Changes {
	t.Helper()
	res, err := h.svc.Add(
		context.Background(),
		h.actor,
		application.AddRequest{
			Key:        asKey(key),
			TemplateID: template,
			Quantity:   qty,
			Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
			Stats:      h.roll(template),
		},
	)
	if err != nil {
		t.Fatalf("add %s x%d: %v", template, qty, err)
	}
	return res
}

// roll is equipment's top roll, which a starter's lowest never equals; anything else has none.
func (h *harness) roll(template string) *progression.ItemStats {
	tmpl, ok := h.data.Item(template)
	if !ok || tmpl.Tab != gamedata.Equip {
		return nil
	}
	top := progression.Rolled(tmpl.Rolls, func(r gamedata.Range) int { return r.Max })
	return &top
}

func (h *harness) inventory(t *testing.T) []model.Item {
	t.Helper()
	inv, err := h.svc.Inventory(context.Background(), h.actor.Character)
	if err != nil {
		t.Fatal(err)
	}
	return inv.Items
}

func (h *harness) revision(t *testing.T) uint64 {
	t.Helper()
	inv, err := h.svc.Inventory(context.Background(), h.actor.Character)
	if err != nil {
		t.Fatal(err)
	}
	return inv.Revision
}

func (h *harness) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAdd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)

	t.Run("a stackable item goes to the first free slot of its tab", func(t *testing.T) {
		res := h.add(t, "k1", "red_potion", 30)
		if len(res.Changed) != 1 || res.Changed[0].Tab != gamedata.Use || res.Changed[0].Slot != 0 ||
			res.Changed[0].Item.Quantity != 30 {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("more of it goes into the existing stack", func(t *testing.T) {
		res := h.add(t, "k2", "red_potion", 50)
		inv := h.inventory(t)
		if len(inv) != 1 || inv[0].Quantity != 80 || len(res.Changed) != 1 || res.Changed[0].Item.Quantity != 80 {
			t.Fatalf("inventory %+v result %+v", inv, res)
		}
	})
	t.Run("overflow fills the stack and opens a new slot", func(t *testing.T) {
		res := h.add(t, "k3", "red_potion", 50) // 20 fit, 30 overflow
		inv := h.inventory(t)
		if len(inv) != 2 || inv[0].Quantity != 100 || inv[1].Quantity != 30 || inv[1].Slot != 1 {
			t.Fatalf("inventory %+v", inv)
		}
		if len(res.Changed) != 2 {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("equipment never stacks", func(t *testing.T) {
		h.add(t, "k4", "wooden_sword", 1)
		h.add(t, "k5", "wooden_sword", 1)
		inv := h.inventory(t)
		swords := 0
		for _, it := range inv {
			if it.TemplateID == "wooden_sword" {
				swords++
				if it.Quantity != 1 || it.Tab != gamedata.Equip {
					t.Fatalf("sword %+v", it)
				}
			}
		}
		if swords != 2 {
			t.Fatalf("%d sword rows, want 2", swords)
		}
	})
	t.Run("a full Etc tab refuses the gel and writes nothing", func(t *testing.T) {
		for i := range model.SlotsPerTab - 2 { // the etc tab fills with 22 more gels
			h.add(t, "fill-"+string(rune('a'+i)), "slime_gel", 100)
		}
		h.add(t, "fill-x", "slime_gel", 100)
		h.add(t, "fill-y", "slime_gel", 100)
		items, events, outbox := h.count(
			t,
			`SELECT count(*) FROM items`,
		), h.count(
			t,
			`SELECT count(*) FROM item_events`,
		), h.count(
			t,
			`SELECT count(*) FROM outbox`,
		)
		_, err := h.svc.Add(
			ctx,
			h.actor,
			application.AddRequest{
				Key:        keyed("full"),
				TemplateID: "slime_gel",
				Quantity:   1,
				Cause:      application.Cause{Type: application.CauseDrop},
			},
		)
		if !errors.Is(err, kernel.ErrEtcTabFull) {
			t.Fatalf("err = %v", err)
		}
		if h.count(t, `SELECT count(*) FROM items`) != items ||
			h.count(t, `SELECT count(*) FROM item_events`) != events ||
			h.count(t, `SELECT count(*) FROM outbox`) != outbox {
			t.Fatal("a failed add wrote rows")
		}
		if h.count(t, `SELECT count(*) FROM idempotency_keys WHERE key = $1`, keyed("full")) != 0 {
			t.Fatal("a failed add stored its idempotency key")
		}
	})
	t.Run("bad input", func(t *testing.T) {
		tests := []struct {
			name string
			in   application.AddRequest
			want error
		}{
			{
				"unknown template",
				application.AddRequest{
					Key:        keyed("b1"),
					TemplateID: "excalibur",
					Quantity:   1,
					Cause:      application.Cause{Type: application.CauseDrop},
				},
				kernel.ErrUnknownItem,
			},
			{
				"zero quantity",
				application.AddRequest{
					Key:        keyed("b2"),
					TemplateID: "red_potion",
					Quantity:   0,
					Cause:      application.Cause{Type: application.CauseDrop},
				},
				kernel.ErrBadQuantity,
			},
			{
				"more than a stack",
				application.AddRequest{
					Key:        keyed("b3"),
					TemplateID: "red_potion",
					Quantity:   101,
					Cause:      application.Cause{Type: application.CauseDrop},
				},
				kernel.ErrBadQuantity,
			},
			{
				"two swords at once",
				application.AddRequest{
					Key:        keyed("b4"),
					TemplateID: "wooden_sword",
					Quantity:   2,
					Cause:      application.Cause{Type: application.CauseDrop},
				},
				kernel.ErrBadQuantity,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := h.svc.Add(ctx, h.actor, tt.in); !errors.Is(err, tt.want) {
					t.Fatalf("err = %v, want %v", err, tt.want)
				}
			})
		}
	})
}

// rollingEverything is the game data with one item rolling every stat, which items.yaml may not have.
type rollingEverything struct {
	*gamedata.Data
	item string
}

func (r rollingEverything) Item(id string) (gamedata.Item, bool) {
	it, ok := r.Data.Item(id)
	if id == r.item {
		for _, f := range reflect.ValueOf(&it.Rolls).Elem().Fields() {
			f.Set(reflect.ValueOf(gamedata.Range{Min: 1, Max: 21}))
		}
	}
	return it, ok
}

func TestEveryStatOfARollIsStoredReadBackAndReplayedInItsOwnField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.svc = application.NewModuleOver(
		application.Deps{
			Store:   h.store,
			Content: rollingEverything{h.data, "iron_sword"},
			Logger:  slog.New(slog.DiscardHandler),
		},
	)
	whole := application.AddRequest{
		Key:        keyed("r-whole"),
		TemplateID: "iron_sword",
		Quantity:   1,
		Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
		Stats: &progression.ItemStats{
			STR:             1,
			DEX:             2,
			INT:             3,
			AGI:             4,
			VIT:             5,
			PhysicalAttack:  6,
			MagicAttack:     7,
			PhysicalDefense: 8,
			MagicDefense:    9,
			MaxHP:           10,
			Accuracy:        11,
			Evasion:         12,
			CritRate:        13,
			CritDamage:      14,
			Penetration:     15,
			HPRegen:         16,
			CooldownSpeed:   17,
			MoveSpeed:       18,
		},
	}
	for _, try := range []string{"the add", "its replay"} {
		res, err := h.svc.Add(ctx, h.actor, whole)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Changed[0].Item; got.Stats == nil || *got.Stats != *whole.Stats {
			t.Fatalf("%s: %+v, want %+v", try, got.Stats, *whole.Stats)
		}
		if inv := h.inventory(t); len(inv) != 1 || inv[0].Stats == nil || *inv[0].Stats != *whole.Stats {
			t.Fatalf("after %s, read back %+v; want the one sword with %+v", try, inv, *whole.Stats)
		}
	}
}

func TestRolls(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	in := application.AddRequest{
		Key:        keyed("r1"),
		TemplateID: "iron_sword",
		Quantity:   1,
		Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
		Stats:      &progression.ItemStats{PhysicalAttack: 17},
	}
	rolled := func(t *testing.T, what string, it *model.Item) {
		t.Helper()
		if it == nil || it.Stats == nil || *it.Stats != *in.Stats {
			t.Fatalf("%s: %+v, want the sword's roll %+v", what, it, *in.Stats)
		}
	}
	first, err := h.svc.Add(ctx, h.actor, in)
	if err != nil {
		t.Fatal(err)
	}
	sword := *first.Changed[0].Item

	t.Run("equipment keeps the roll it was added with", func(t *testing.T) {
		rolled(t, "the added sword", &sword)
		inv := h.inventory(t)
		rolled(t, "the sword read back", &inv[0])
		if h.count(t, `SELECT count(*) FROM item_rolls WHERE item_id = $1 AND physical_attack = 17`, sword.ID) != 1 {
			t.Fatal("no roll row")
		}
	})
	t.Run("a retry replays the roll, and another roll under the key is refused", func(t *testing.T) {
		again, err := h.svc.Add(ctx, h.actor, in)
		if err != nil {
			t.Fatal(err)
		}
		rolled(t, "the replayed sword", again.Changed[0].Item)
		other := in
		other.Stats = &progression.ItemStats{PhysicalAttack: 18}
		if _, err := h.svc.Add(ctx, h.actor, other); !errors.Is(err, kernel.ErrIdempotencyKeyReused) {
			t.Fatalf("err = %v, want ErrKeyReused", err)
		}
	})
	t.Run("a moved sword keeps its roll, replayed too", func(t *testing.T) {
		mv := application.MoveRequest{Key: keyed("r2"), ItemID: sword.ID, Tab: gamedata.Equip, Slot: 9}
		for _, try := range []string{"the move", "its replay"} {
			res, err := h.svc.Move(ctx, h.actor, mv)
			if err != nil {
				t.Fatal(err)
			}
			rolled(t, try, res.Changed[1].Item)
		}
	})
	t.Run("anything but equipment has no roll", func(t *testing.T) {
		res := h.add(t, "r3", "red_potion", 3)
		if it := res.Changed[0].Item; it.Stats != nil {
			t.Fatalf("potion %+v", it)
		}
	})
	t.Run("bad rolls write nothing", func(t *testing.T) {
		tests := []struct {
			name     string
			template string
			stats    *progression.ItemStats
		}{
			{"equipment without a roll", "iron_sword", nil},
			{"a stat above its range", "iron_sword", &progression.ItemStats{PhysicalAttack: 21}},
			{"a stat below its range", "iron_sword", &progression.ItemStats{PhysicalAttack: 15}},
			{"a stat the template doesn't give", "iron_sword", &progression.ItemStats{PhysicalAttack: 17, STR: 1}},
			{"a potion with a roll", "red_potion", &progression.ItemStats{}},
		}
		for k, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				items, rolls := h.count(t, `SELECT count(*) FROM items`), h.count(t, `SELECT count(*) FROM item_rolls`)
				key := fmt.Sprintf("bad-%d", k)
				_, err := h.svc.Add(
					ctx,
					h.actor,
					application.AddRequest{
						Key:        asKey(key),
						TemplateID: tt.template,
						Quantity:   1,
						Cause:      application.Cause{Type: application.CauseDrop},
						Stats:      tt.stats,
					},
				)
				if !errors.Is(err, kernel.ErrBadRoll) {
					t.Fatalf("err = %v, want ErrBadRoll", err)
				}
				if h.count(t, `SELECT count(*) FROM items`) != items ||
					h.count(t, `SELECT count(*) FROM item_rolls`) != rolls ||
					h.count(t, `SELECT count(*) FROM idempotency_keys WHERE key = $1`, key) != 0 {
					t.Fatal("a refused roll wrote rows")
				}
			})
		}
	})
}

func TestMove(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.add(t, "a1", "red_potion", 60) // use slot 0
	h.add(t, "a2", "white_potion", 10)
	inv := h.inventory(t)
	red, white := inv[0], inv[1]
	move := func(key string, id kernel.ItemID, slot int) (application.Changes, error) {
		return h.svc.Move(
			ctx,
			h.actor,
			application.MoveRequest{Key: asKey(key), ItemID: id, Tab: gamedata.Use, Slot: slot},
		)
	}

	t.Run("to an empty slot", func(t *testing.T) {
		res, err := move("m1", red.ID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Changed) != 2 || res.Changed[0].Item != nil || res.Changed[0].Slot != 0 ||
			res.Changed[1].Slot != 5 ||
			res.Changed[1].Item.ID != red.ID {
			t.Fatalf("result %+v", res)
		}
		if h.count(
			t,
			`SELECT count(*) FROM item_events WHERE item_id = $1 AND kind = 'moved' AND quantity_delta = 0`,
			red.ID,
		) != 1 {
			t.Fatal("no moved event")
		}
	})
	t.Run("onto a different item is a conflict", func(t *testing.T) {
		_, err := move("m2", red.ID, 1) // white is in slot 1
		if !errors.Is(err, kernel.ErrSlotHoldsOtherItem) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("merging into a matching stack", func(t *testing.T) {
		h.add(t, "a3", "red_potion", 50) // red at 5 has 60: 40 fit, 10 open slot 0
		inv := h.inventory(t)
		var second model.Item
		for _, it := range inv {
			if it.TemplateID == "red_potion" && it.ID != red.ID {
				second = it
			}
		}
		if second.Quantity != 10 {
			t.Fatalf("second red stack %+v", second)
		}
		// Make room: discard 20 from the big one (100 → 80), then merge the 10 in.
		if _, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d0"), ItemID: red.ID, Quantity: 20},
		); err != nil {
			t.Fatal(err)
		}
		res, err := move("m3", second.ID, 5)
		if err != nil {
			t.Fatal(err)
		}
		inv = h.inventory(t)
		reds := 0
		for _, it := range inv {
			if it.TemplateID == "red_potion" {
				reds++
				if it.Quantity != 90 {
					t.Fatalf("merged stack %+v", it)
				}
			}
		}
		if reds != 1 || len(res.Changed) != 2 || res.Changed[0].Item != nil {
			t.Fatalf("reds %d result %+v", reds, res)
		}
		if h.count(
			t,
			`SELECT count(*) FROM items WHERE id = $1 AND location = 'destroyed' AND quantity = 0`,
			second.ID,
		) != 1 {
			t.Fatal("the emptied source is not destroyed")
		}
	})
	t.Run("a partial merge leaves the rest in place", func(t *testing.T) {
		h.add(t, "a4", "red_potion", 30) // 10 fit into the 90, 20 open a slot
		inv := h.inventory(t)
		var rest model.Item
		for _, it := range inv {
			if it.TemplateID == "red_potion" && it.Quantity == 20 {
				rest = it
			}
		}
		if rest.ID.IsZero() {
			t.Fatalf("inventory %+v", inv)
		}
		if _, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d1"), ItemID: red.ID, Quantity: 5},
		); err != nil { // 100 → 95: room for 5
			t.Fatal(err)
		}
		if _, err := move("m4", rest.ID, 5); err != nil {
			t.Fatal(err)
		}
		inv = h.inventory(t)
		for _, it := range inv {
			if it.ID == rest.ID && it.Quantity != 15 {
				t.Fatalf("rest %+v, want 15 left", it)
			}
			if it.ID == red.ID && it.Quantity != 100 {
				t.Fatalf("target %+v, want 100", it)
			}
		}
	})
	t.Run("onto a full stack of the same item is stack_full, not a different item", func(t *testing.T) {
		var rest model.Item
		for _, it := range h.inventory(t) {
			if it.TemplateID == "red_potion" && it.ID != red.ID {
				rest = it
			}
		}
		if _, err := move("m5", rest.ID, 5); !errors.Is(err, kernel.ErrStackFull) {
			t.Fatalf("err = %v, want ErrStackFull", err)
		}
	})
	t.Run("bad moves", func(t *testing.T) {
		tests := []struct {
			name string
			in   application.MoveRequest
			want error
		}{
			{
				"another tab",
				application.MoveRequest{Key: keyed("mb1"), ItemID: white.ID, Tab: gamedata.Etc, Slot: 2},
				kernel.ErrWrongTab,
			},
			{
				"slot out of range",
				application.MoveRequest{Key: keyed("mb2"), ItemID: white.ID, Tab: gamedata.Use, Slot: 24},
				kernel.ErrBadSlot,
			},
			{
				"negative slot",
				application.MoveRequest{Key: keyed("mb3"), ItemID: white.ID, Tab: gamedata.Use, Slot: -1},
				kernel.ErrBadSlot,
			},
			{
				"someone else's item",
				application.MoveRequest{Key: keyed("mb4"), ItemID: kernel.NewItemID(), Tab: gamedata.Use, Slot: 2},
				kernel.ErrItemNotFound,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := h.svc.Move(ctx, h.actor, tt.in); !errors.Is(err, tt.want) {
					t.Fatalf("err = %v, want %v", err, tt.want)
				}
			})
		}
	})
	t.Run("someone else's item cannot be moved by another character", func(t *testing.T) {
		other := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		_, err := h.svc.Move(
			ctx,
			other,
			application.MoveRequest{Key: keyed("x"), ItemID: white.ID, Tab: gamedata.Use, Slot: 9},
		)
		if !errors.Is(err, kernel.ErrItemNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestDiscard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.add(t, "a1", "red_potion", 40)
	h.add(t, "a2", "wooden_sword", 1)
	inv := h.inventory(t)
	var potion, sword model.Item
	for _, it := range inv {
		switch it.TemplateID {
		case "red_potion":
			potion = it
		case "wooden_sword":
			sword = it
		}
	}
	t.Run("part of a stack", func(t *testing.T) {
		res, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d1"), ItemID: potion.ID, Quantity: 15},
		)
		if err != nil || len(res.Changed) != 1 || res.Changed[0].Item.Quantity != 25 {
			t.Fatalf("result %+v err %v", res, err)
		}
	})
	t.Run("a whole item", func(t *testing.T) {
		res, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d2"), ItemID: sword.ID, Quantity: 1},
		)
		if err != nil || len(res.Changed) != 1 || res.Changed[0].Item != nil || res.Changed[0].Tab != gamedata.Equip {
			t.Fatalf("result %+v err %v", res, err)
		}
		if len(h.inventory(t)) != 1 {
			t.Fatal("the sword is still in the inventory")
		}
		if h.count(t, `SELECT count(*) FROM outbox WHERE type = 'ItemDiscarded'`) != 2 {
			t.Fatal("no ItemDiscarded outbox events")
		}
	})
	t.Run("more than held, zero, and someone else's", func(t *testing.T) {
		if _, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d3"), ItemID: potion.ID, Quantity: 26},
		); !errors.Is(
			err,
			kernel.ErrBadQuantity,
		) {
			t.Fatalf("err = %v", err)
		}
		if _, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d4"), ItemID: potion.ID, Quantity: 0},
		); !errors.Is(
			err,
			kernel.ErrBadQuantity,
		) {
			t.Fatalf("err = %v", err)
		}
		other := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		if _, err := h.svc.Discard(
			ctx,
			other,
			application.DiscardRequest{Key: keyed("d5"), ItemID: potion.ID, Quantity: 1},
		); !errors.Is(
			err,
			kernel.ErrItemNotFound,
		) {
			t.Fatalf("err = %v", err)
		}
		if _, err := h.svc.Discard(
			ctx,
			h.actor,
			application.DiscardRequest{Key: keyed("d6"), ItemID: sword.ID, Quantity: 1},
		); !errors.Is(
			err,
			kernel.ErrItemNotFound,
		) {
			t.Fatalf("a destroyed item: %v", err)
		}
	})
}

func TestDiscardMany(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.add(t, uuidv7.NewString(), "red_potion", 40)
	potion := h.inventory(t)[0]
	sword, hat, worn := h.added(t, "wooden_sword"), h.added(t, "leather_cap"), h.added(t, "wooden_sword")
	if _, err := h.equip(uuidv7.NewString(), worn.ID, "", 1); err != nil {
		t.Fatal(err)
	}
	// inTabs is what the tabs hold, the worn sword aside.
	inTabs := func() []model.Item {
		return slices.DeleteFunc(h.inventory(t), func(it model.Item) bool { return it.EquipSlot != "" })
	}
	// effects counts what a discard writes, so a refusal can show it wrote nothing.
	effects := func() [3]int {
		return [3]int{
			len(inTabs()),
			h.count(t, `SELECT count(*) FROM item_events WHERE kind = 'discarded'`),
			h.count(t, `SELECT count(*) FROM outbox WHERE type = 'ItemDiscarded'`),
		}
	}
	before := effects()
	t.Run("a batch that can't be taken whole takes none of it", func(t *testing.T) {
		gone := kernel.NewItemID()
		for _, tt := range []struct {
			name string
			ids  []kernel.ItemID
			want error
		}{
			{"none", nil, kernel.ErrBadBatchSize},
			{"more than a tab holds", make([]kernel.ItemID, model.SlotsPerTab+1), kernel.ErrBadBatchSize},
			{"the same item twice", []kernel.ItemID{sword.ID, hat.ID, sword.ID}, kernel.ErrBadBatchSize},
			{"a worn one", []kernel.ItemID{sword.ID, worn.ID}, kernel.ErrItemWorn},
			{"one not held", []kernel.ItemID{potion.ID, sword.ID, gone}, kernel.ErrItemNotFound},
		} {
			if _, err := h.svc.DiscardMany(
				ctx,
				h.actor,
				application.DiscardManyRequest{Key: uuidv7.NewString(), ItemIDs: tt.ids},
			); !errors.Is(
				err,
				tt.want,
			) {
				t.Fatalf("%s: err = %v, want %v", tt.name, err, tt.want)
			}
		}
		other := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		if _, err := h.svc.DiscardMany(
			ctx,
			other,
			application.DiscardManyRequest{Key: uuidv7.NewString(), ItemIDs: []kernel.ItemID{sword.ID}},
		); !errors.Is(
			err,
			kernel.ErrItemNotFound,
		) {
			t.Fatalf("someone else's: %v", err)
		}
		if after := effects(); after != before {
			t.Fatalf("held, discarded events, outbox: %v, then %v", before, after)
		}
	})
	key := uuidv7.NewString()
	in := application.DiscardManyRequest{Key: asKey(key), ItemIDs: []kernel.ItemID{sword.ID, potion.ID, hat.ID}}
	var first application.Changes
	t.Run("whole items and a whole stack go together, each with its own event", func(t *testing.T) {
		var err error
		first, err = h.svc.DiscardMany(ctx, h.actor, in)
		if err != nil || len(first.Changed) != 3 || first.Revision == 0 {
			t.Fatalf("result %+v err %v", first, err)
		}
		for _, c := range first.Changed {
			if c.Item != nil {
				t.Fatalf("slot %s %d still holds %+v", c.Tab, c.Slot, c.Item)
			}
		}
		if inv := inTabs(); len(inv) != 0 {
			t.Fatalf("still held: %+v", inv)
		}
		if h.count(
			t,
			`SELECT count(*) FROM item_events WHERE kind = 'discarded' AND item_id = $1 AND quantity_delta = -40`,
			potion.ID,
		) != 1 ||
			effects() != [3]int{0, 3, 3} {
			t.Fatalf("held, discarded events, outbox: %v", effects())
		}
	})
	t.Run("the same key again, in any order, replays the answer and discards nothing more", func(t *testing.T) {
		again, err := h.svc.DiscardMany(
			ctx,
			h.actor,
			application.DiscardManyRequest{Key: asKey(key), ItemIDs: []kernel.ItemID{hat.ID, sword.ID, potion.ID}},
		)
		if err != nil || again.Revision != first.Revision || len(again.Changed) != 3 || effects() != [3]int{0, 3, 3} {
			t.Fatalf("replay %+v err %v, first %+v", again, err, first)
		}
		if _, err := h.svc.DiscardMany(
			ctx,
			h.actor,
			application.DiscardManyRequest{Key: asKey(key), ItemIDs: []kernel.ItemID{sword.ID}},
		); !errors.Is(
			err,
			kernel.ErrIdempotencyKeyReused,
		) {
			t.Fatalf("the key with other items: %v", err)
		}
	})
}

func TestIdempotency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	in := application.AddRequest{
		Key:        keyed("pickup-1"),
		TemplateID: "red_potion",
		Quantity:   3,
		Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
	}
	first, err := h.svc.Add(ctx, h.actor, in)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("the same key twice gives the same response and one effect", func(t *testing.T) {
		second, err := h.svc.Add(ctx, h.actor, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(second.Changed) != 1 || second.Changed[0].Item.ID != first.Changed[0].Item.ID ||
			second.Changed[0].Item.Quantity != 3 {
			t.Fatalf("replay %+v, first %+v", second, first)
		}
		inv := h.inventory(t)
		if len(inv) != 1 || inv[0].Quantity != 3 {
			t.Fatalf("inventory after the replay %+v", inv)
		}
		if h.count(t, `SELECT count(*) FROM item_events`) != 1 || h.count(t, `SELECT count(*) FROM outbox`) != 1 {
			t.Fatal("the replay wrote events")
		}
	})
	t.Run("the same key with a different request gives idempotency_key_reused", func(t *testing.T) {
		other := in
		other.Quantity = 4
		_, err := h.svc.Add(ctx, h.actor, other)
		if !errors.Is(err, kernel.ErrIdempotencyKeyReused) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("keys are scoped to the account", func(t *testing.T) {
		other := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		if _, err := h.svc.Add(ctx, other, in); err != nil {
			t.Fatalf("another account with the same key: %v", err)
		}
	})
	t.Run("move and discard are idempotent too", func(t *testing.T) {
		inv := h.inventory(t)
		mv := application.MoveRequest{Key: keyed("mv"), ItemID: inv[0].ID, Tab: gamedata.Use, Slot: 9}
		a, err := h.svc.Move(ctx, h.actor, mv)
		if err != nil {
			t.Fatal(err)
		}
		b, err := h.svc.Move(ctx, h.actor, mv)
		if err != nil || len(b.Changed) != len(a.Changed) || b.Changed[1].Slot != 9 {
			t.Fatalf("replayed move %+v err %v", b, err)
		}
		if h.inventory(t)[0].Slot != 9 {
			t.Fatal("the replayed move changed the slot again")
		}
		d := application.DiscardRequest{Key: keyed("dc"), ItemID: inv[0].ID, Quantity: 1}
		if _, err := h.svc.Discard(ctx, h.actor, d); err != nil {
			t.Fatal(err)
		}
		if res, err := h.svc.Discard(ctx, h.actor, d); err != nil || res.Changed[0].Item.Quantity != 2 {
			t.Fatalf("replayed discard %+v err %v", res, err)
		}
		if h.inventory(t)[0].Quantity != 2 {
			t.Fatal("the replayed discard discarded again")
		}
	})
}

func TestGrantStarter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	newbie := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
	first, err := h.svc.GrantStarter(ctx, newbie)
	if err != nil {
		t.Fatal(err)
	}
	read, err := h.svc.Inventory(ctx, newbie.Character)
	if err != nil {
		t.Fatal(err)
	}
	inv := read.Items
	if len(inv) != 2 || inv[0].TemplateID != "red_potion" || inv[0].Quantity != 5 || inv[0].Tab != gamedata.Use ||
		inv[1].TemplateID != "wooden_club" ||
		inv[1].EquipSlot != "weapon" {
		t.Fatalf("starter inventory %+v; want 5 potions in the Use tab and the club worn", inv)
	}
	club, _ := h.data.Item("wooden_club")
	if lowest := progression.Lowest(club.Rolls); inv[1].Stats == nil || *inv[1].Stats != lowest {
		t.Fatalf("starter club rolled %+v, want the lowest roll %+v", inv[1].Stats, lowest)
	}
	worn := inv[1]
	if len(first.Changed) != 1 || first.Changed[0].Item.TemplateID != "red_potion" ||
		!reflect.DeepEqual(first.Equipment, []model.WornSlot{{Slot: "weapon", Item: &worn}}) || first.Revision != 1 {
		t.Fatalf(
			"grant changed %+v and %+v at revision %d; want the potions' slot and the club in the weapon slot, at 1",
			first.Changed,
			first.Equipment,
			first.Revision,
		)
	}
	// Created, then equipped: the club's events say it is worn, so check 12 holds.
	if h.count(
		t,
		`SELECT count(*) FROM item_events WHERE cause_type = 'starter' AND to_owner = $1`,
		newbie.Character,
	) != 3 ||
		h.count(t, `SELECT count(*) FROM item_events WHERE kind = 'equipped' AND item_id = $1`, worn.ID) != 1 {
		t.Fatal("starter events missing")
	}
	if h.count(t, `SELECT count(*) FROM outbox WHERE type = 'ItemGranted'`) != 2 {
		t.Fatal("ItemGranted outbox events missing")
	}
	if mismatches, err := itemtest.CheckInvariants(ctx, h.pool, h.data); err != nil || len(mismatches) > 0 {
		t.Fatalf("invariants: %v %v", mismatches, err)
	}

	unchanged := func(t *testing.T, again application.Changes, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if len(again.Changed) != 0 || len(again.Equipment) != 0 {
			t.Fatalf("a second grant changed %+v and %+v", again.Changed, again.Equipment)
		}
		if h.count(t, `SELECT count(*) FROM item_events WHERE to_owner = $1`, newbie.Character) != 3 ||
			h.count(t, `SELECT count(*) FROM outbox`) != 2 {
			t.Fatal("the second grant wrote again")
		}
	}
	t.Run("a second grant for the same character changes nothing", func(t *testing.T) {
		again, err := h.svc.GrantStarter(ctx, newbie)
		unchanged(t, again, err)
	})
	t.Run("the grant is recorded for good, not only while its idempotency key is kept", func(t *testing.T) {
		if _, err := h.pool.Exec(ctx, `DELETE FROM idempotency_keys`); err != nil {
			t.Fatal(err)
		}
		again, err := h.svc.GrantStarter(ctx, newbie)
		unchanged(t, again, err)
	})
	t.Run("concurrent grants give one kit", func(t *testing.T) {
		mage := model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, err := h.svc.GrantStarter(ctx, mage); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if n := h.count(t, `SELECT count(*) FROM item_events WHERE to_owner = $1`, mage.Character); n != 3 {
			t.Fatalf("%d starter events, want one kit's 3", n)
		}
	})
	// A grant that comes late, from the world's safety net, may find a weapon already worn.
	t.Run("starter equipment whose slot is taken lands in the inventory", func(t *testing.T) {
		late := newHarness(t)
		late.actor = model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
		bow := late.added(t, "short_bow")
		if _, err := late.svc.Equip(
			ctx,
			late.actor,
			application.EquipRequest{Key: uuidv7.NewString(), ItemID: bow.ID, Level: 1, Class: "bowman"},
		); err != nil {
			t.Fatal(err)
		}
		kit, err := late.svc.GrantStarter(ctx, late.actor)
		if err != nil {
			t.Fatal(err)
		}
		inv := late.inventory(t)
		if len(kit.Equipment) != 0 || len(kit.Changed) != 2 || len(inv) != 3 || inv[0].TemplateID != "wooden_club" ||
			inv[0].Tab != gamedata.Equip ||
			inv[2].ID != bow.ID ||
			inv[2].EquipSlot != "weapon" {
			t.Fatalf(
				"late grant changed %+v and %+v, inventory %+v; want the starter club in the Equip tab, the worn bow kept",
				kit.Changed,
				kit.Equipment,
				inv,
			)
		}
		if mismatches, err := itemtest.CheckInvariants(ctx, late.pool, late.data); err != nil || len(mismatches) > 0 {
			t.Fatalf("invariants: %v %v", mismatches, err)
		}
	})
}

func TestOutboxRowsExistExactlyWhenTheChangeCommits(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	before := h.count(t, `SELECT count(*) FROM outbox`)
	h.add(t, "o1", "slime_gel", 2)
	if h.count(t, `SELECT count(*) FROM outbox WHERE type = 'ItemLooted'`) != before+1 {
		t.Fatal("no ItemLooted row after a committed add")
	}
	// A transaction that fails after the add succeeds leaves no row.
	svc := application.NewModuleOver(
		application.Deps{Store: rollingBack{h.store}, Content: h.data, Logger: slog.New(slog.DiscardHandler)},
	)
	_, err := svc.Add(
		ctx,
		h.actor,
		application.AddRequest{
			Key:        keyed("o2"),
			TemplateID: "slime_gel",
			Quantity:   1,
			Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
		},
	)
	if err == nil {
		t.Fatal("no error")
	}
	if h.count(t, `SELECT count(*) FROM outbox`) != before+1 {
		t.Fatal("a rolled-back change left an outbox row")
	}
	if h.inventory(t)[0].Quantity != 2 {
		t.Fatal("a rolled-back change changed the inventory")
	}
}

// An inventory lock held past lock_timeout, through every rerun, is transient.ErrUnavailable, which callers retry.
func TestAnInventoryLockedPastTheTimeoutIsUnavailable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	pool, err := dbx.Open(ctx, dbx.Config{URL: dbtest.URL(t), MaxConns: 2, LockTimeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := repository.New(pool, nil)
	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error)
	go func() {
		done <- store.InTx(ctx, func(uow application.UnitOfWork) error {
			if _, err := uow.Items().LockInventory(ctx, h.actor.Character); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	_, err = application.NewModuleOver(application.Deps{Store: store, Content: h.data, Logger: slog.New(slog.DiscardHandler)}).
		Add(ctx, h.actor, application.AddRequest{Key: keyed("late"), TemplateID: "red_potion", Quantity: 1, Cause: application.Cause{Type: application.CauseDrop}})
	close(release)
	if !errors.Is(err, transient.ErrUnavailable) {
		t.Fatalf("err = %v, want transient.ErrUnavailable", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// rollingBack is the real store with transactions that fail after their work succeeds.
type rollingBack struct{ *repository.Store }

func (r rollingBack) InTx(ctx context.Context, fn func(uow application.UnitOfWork) error) error {
	return r.Store.InTx(ctx, func(uow application.UnitOfWork) error {
		if err := fn(uow); err != nil {
			return err
		}
		return errors.New("roll it back")
	})
}

// Each outbox row carries its own slot's change, signed as its event's, so the rows add up to what changed.
func TestEachOutboxRowCarriesItsSlotsChange(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.add(t, "seed", "red_potion", 60)
	h.add(t, "more", "red_potion", 70) // +40 onto the stack of 60, and a new stack of 30
	first := h.inventory(t)[0]
	if _, err := h.svc.Discard(
		ctx,
		h.actor,
		application.DiscardRequest{Key: keyed("less"), ItemID: first.ID, Quantity: 25},
	); err != nil {
		t.Fatal(err)
	}
	rows, err := h.pool.Query(ctx, `
		SELECT (convert_from(o.payload, 'UTF8')::jsonb->>'quantity')::int,
		       (SELECT sum(e.quantity_delta) FROM item_events e WHERE e.item_id::text = o.key AND e.occurred_at = o.occurred_at)
		FROM outbox o ORDER BY o.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got [][2]int
	for rows.Next() {
		var q, delta int
		if err := rows.Scan(&q, &delta); err != nil {
			t.Fatal(err)
		}
		got = append(got, [2]int{q, delta})
	}
	want := [][2]int{{60, 60}, {40, 40}, {30, 30}, {-25, -25}}
	if !slices.Equal(got, want) {
		t.Fatalf("outbox quantity and its event's delta per row: %v, want %v", got, want)
	}
}

// Every row a command writes carries one stamp, its transaction's time; a later change moves only updated_at.
func TestACommandStampsItsRowsAlike(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.add(t, "seed", "red_potion", 5)
	stamps := func() int {
		t.Helper()
		return h.count(t, `SELECT count(DISTINCT s) FROM (
			SELECT created_at FROM items UNION ALL SELECT updated_at FROM items
			UNION ALL SELECT created_at FROM item_events UNION ALL SELECT updated_at FROM item_events
			UNION ALL SELECT created_at FROM outbox UNION ALL SELECT updated_at FROM outbox
			UNION ALL SELECT created_at FROM idempotency_keys UNION ALL SELECT updated_at FROM idempotency_keys) AS t(s)`)
	}
	if n := stamps(); n != 1 {
		t.Fatalf("one add wrote %d distinct stamps, want 1", n)
	}
	it := h.inventory(t)[0]
	if _, err := h.svc.Move(
		ctx,
		h.actor,
		application.MoveRequest{Key: keyed("move"), ItemID: it.ID, Tab: it.Tab, Slot: it.Slot + 1},
	); err != nil {
		t.Fatal(err)
	}
	if h.count(t, `SELECT count(*) FROM items WHERE updated_at > created_at`) != 1 {
		t.Fatal("the move left the item's updated_at")
	}
}
