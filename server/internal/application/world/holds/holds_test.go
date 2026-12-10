package holds_test

import (
	"testing"

	"finga/internal/application/world/holds"
	"finga/internal/shared/kernel"
)

func TestHoldsAreOneCharactersAndClear(t *testing.T) {
	h := holds.New()
	ann, bob := kernel.NewCharacterID(), kernel.NewCharacterID()
	a, b, c := kernel.NewItemID(), kernel.NewItemID(), kernel.NewItemID()
	h.Set(ann, []kernel.ItemID{a, b})
	if !h.Any(ann, a) || !h.Any(ann, c, b) || h.Any(ann, c) || h.Any(bob, a) {
		t.Fatal("a hold is its character's items alone")
	}
	h.Set(ann, []kernel.ItemID{c})
	if h.Any(ann, a) || !h.Any(ann, c) {
		t.Fatal("Set replaces what was held")
	}
	h.Clear(ann)
	if h.Any(ann, c) {
		t.Fatal("Clear releases it")
	}
}

func TestHoldingIsWhetherAnythingIsHeld(t *testing.T) {
	h := holds.New()
	who := kernel.NewCharacterID()
	if h.Holding(who) {
		t.Fatal("a character with nothing held is holding")
	}
	h.Set(who, []kernel.ItemID{kernel.NewItemID()})
	if !h.Holding(who) {
		t.Fatal("a character with an item held is not holding")
	}
	h.Clear(who)
	if h.Holding(who) {
		t.Fatal("a cleared character is holding")
	}
}
