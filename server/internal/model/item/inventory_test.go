package item_test

import (
	"errors"
	"slices"
	"testing"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
)

func TestAFullTabHasNoFreeSlot(t *testing.T) {
	owner := kernel.NewCharacterID()
	var inv []model.Item
	for slot := range model.SlotsPerTab {
		inv = append(
			inv,
			model.Item{
				ID:         kernel.NewItemID(),
				TemplateID: "slime_gel",
				Owner:      owner,
				Tab:        gamedata.Etc,
				Slot:       slot,
				Quantity:   100,
			},
		)
	}
	if _, ok := model.FreeSlot(inv, gamedata.Etc); ok {
		t.Fatal("a full tab reported a free slot")
	}
	if slot, ok := model.FreeSlot(inv, gamedata.Use); !ok || slot != 0 {
		t.Fatalf("another tab: %d, %v", slot, ok)
	}
}

func TestAnItemGoesToASlotOfItsKind(t *testing.T) {
	slots := []gamedata.EquipSlot{
		{ID: "weapon", Kind: "weapon"},
		{ID: "hat", Kind: "hat"},
		{ID: "ring_1", Kind: "ring"},
		{ID: "ring_2", Kind: "ring"},
	}
	wearing := func(ids ...string) []model.Item {
		var inv []model.Item
		for _, id := range ids {
			inv = append(inv, model.Item{ID: kernel.NewItemID(), EquipSlot: id, Quantity: 1})
		}
		return append(inv, model.Item{ID: kernel.NewItemID(), Tab: gamedata.Equip, Slot: 0, Quantity: 1})
	}
	tests := []struct {
		name  string
		kind  gamedata.SlotKind
		asked string
		inv   []model.Item
		want  string
		err   error
	}{
		{"a weapon goes to the weapon slot", "weapon", "", wearing(), "weapon", nil},
		{"onto a worn weapon too, which it swaps out", "weapon", "", wearing("weapon"), "weapon", nil},
		{"a ring takes the first empty ring slot", "ring", "", wearing("ring_1"), "ring_2", nil},
		{"with every ring slot taken, the first", "ring", "", wearing("ring_1", "ring_2"), "ring_1", nil},
		{"with none taken, the first", "ring", "", wearing(), "ring_1", nil},
		{"a ring asked into ring_2 goes there, worn or not", "ring", "ring_2", wearing("ring_2"), "ring_2", nil},
		{"a ring asked into the hat slot", "ring", "hat", wearing(), "", kernel.ErrWrongEquipSlot},
		{"a slot the data doesn't have", "weapon", "boots", wearing(), "", kernel.ErrWrongEquipSlot},
		{"a kind no slot takes", "cape", "", wearing(), "", kernel.ErrWrongEquipSlot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := model.EquipSlotFor(slots, tt.kind, tt.asked, tt.inv)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func stack(template string, tab gamedata.Tab, slot, quantity int) model.Item {
	return model.Item{ID: kernel.NewItemID(), TemplateID: template, Tab: tab, Slot: slot, Quantity: quantity}
}

func TestStackIntoFillsTheStacksInOrderAndLeavesTheRest(t *testing.T) {
	worn := stack("potion", gamedata.Use, 0, 1)
	worn.EquipSlot = "ring_1"
	inv := []model.Item{
		stack("elixir", gamedata.Use, 0, 1), // another template
		worn,                                // worn: never stacked on
		stack("potion", gamedata.Use, 1, 98),
		stack("potion", gamedata.Use, 2, 100), // full
		stack("potion", gamedata.Use, 3, 90),
	}
	tests := []struct {
		name     string
		max, qty int
		steps    []model.Step
		left     int
	}{
		{"fills the first with room, then the next", 100, 15, []model.Step{{At: 2, Take: 2}, {At: 4, Take: 10}}, 3},
		{"stops when the quantity is placed", 100, 1, []model.Step{{At: 2, Take: 1}}, 0},
		{"a stack of one stacks nowhere", 1, 5, nil, 5},
		{"a quantity that exactly fills", 100, 12, []model.Step{{At: 2, Take: 2}, {At: 4, Take: 10}}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps, left := model.StackInto(inv, "potion", tt.max, tt.qty)
			if !slices.Equal(steps, tt.steps) || left != tt.left {
				t.Fatalf("got %v and %d left, want %v and %d", steps, left, tt.steps, tt.left)
			}
		})
	}
}

func TestTakeFromTakesTheSmallestStacksFirstThenByTabAndSlot(t *testing.T) {
	worn := stack("gel", gamedata.Etc, 0, 50)
	worn.EquipSlot = "ring_1"
	inv := []model.Item{
		stack("gel", gamedata.Etc, 5, 4),
		worn,
		stack("fang", gamedata.Etc, 1, 1),
		stack("gel", gamedata.Etc, 2, 4), // as small, a slot before
		stack("gel", gamedata.Use, 1, 4), // as small, in a later tab with a lower slot
		stack("gel", gamedata.Etc, 7, 10),
		stack("gel", gamedata.Etc, 8, 0), // empty: no stack
	}
	steps, err := model.TakeFrom(inv, "gel", 11)
	want := []model.Step{{At: 3, Take: 4}, {At: 0, Take: 4}, {At: 4, Take: 3}}
	if err != nil || !slices.Equal(steps, want) {
		t.Fatalf("got %v, %v; want %v", steps, err, want)
	}
	if _, err := model.TakeFrom(inv, "gel", 23); !errors.Is(err, kernel.ErrNotEnoughItems) {
		t.Fatalf("23 of 22 held: %v", err)
	}
	if steps, err := model.TakeFrom(inv, "gel", 22); err != nil || len(steps) != 4 {
		t.Fatalf("all 22: %v, %v", steps, err)
	}
}
