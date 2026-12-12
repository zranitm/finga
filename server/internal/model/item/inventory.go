package item

import (
	"cmp"
	"slices"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
)

// SlotOf is the changed slot an item sits in, holding a copy of it.
func SlotOf(it Item) Slot {
	copied := it
	return Slot{Tab: it.Tab, Slot: it.Slot, Item: &copied}
}

// Find is the first item of inv pred accepts, nil when none; it points into inv.
func Find(inv []Item, pred func(Item) bool) *Item {
	for k := range inv {
		if pred(inv[k]) {
			return &inv[k]
		}
	}
	return nil
}

// FreeSlot is the first empty slot of a tab, false when it is full.
func FreeSlot(inv []Item, tab gamedata.Tab) (int, bool) {
	used := make([]bool, SlotsPerTab)
	for _, it := range inv {
		if it.Tab == tab && it.Slot >= 0 && it.Slot < SlotsPerTab {
			used[it.Slot] = true
		}
	}
	for slot, taken := range used {
		if !taken {
			return slot, true
		}
	}
	return 0, false
}

// WornItems is every worn item of inv, by equip slot.
func WornItems(inv []Item) []Item {
	var out []Item
	for _, it := range inv {
		if it.Worn() {
			out = append(out, it)
		}
	}
	SortInventory(out)
	return out
}

// EquipSlotFor is where an item of kind goes: the slot asked for, which must take that kind; else the first empty slot of the kind, else its first.
func EquipSlotFor(slots []gamedata.EquipSlot, kind gamedata.SlotKind, asked string, inv []Item) (string, error) {
	first := ""
	for _, es := range slots {
		if es.Kind != kind {
			continue
		}
		if asked != "" {
			if es.ID == asked {
				return asked, nil
			}
			continue
		}
		if first == "" {
			first = es.ID
		}
		if Find(inv, func(it Item) bool { return it.EquipSlot == es.ID }) == nil {
			return es.ID, nil
		}
	}
	if first == "" {
		return "", kernel.ErrWrongEquipSlot
	}
	return first, nil
}

// Step is some of a stack, in the inventory a rule read it from: the item at index At of the slice, and how many of it the rule adds to it or takes from it. The rule only reads the slice; its caller changes the items.
type Step struct {
	At   int
	Take int
}

// StackInto is where quantity more of a template goes among the stacks inv already holds, each filled to maxStack in inv's order, and how many are left over for new items; none when maxStack allows no stacking. Worn items and other templates' are skipped.
func StackInto(inv []Item, templateID string, maxStack, quantity int) (steps []Step, left int) {
	left = quantity
	if maxStack <= 1 {
		return nil, left
	}
	for k, it := range inv {
		room := maxStack - it.Quantity
		if it.Worn() || it.TemplateID != templateID || room <= 0 {
			continue
		}
		take := min(room, left)
		steps = append(steps, Step{At: k, Take: take})
		if left -= take; left == 0 {
			break
		}
	}
	return steps, left
}

// TakeFrom is where quantity of a template comes from among the stacks inv holds that aren't worn: the smallest first, then by tab and slot, each as much as it has. kernel.ErrNotEnoughItems when they hold less.
func TakeFrom(inv []Item, templateID string, quantity int) ([]Step, error) {
	var stacks []int
	held := 0
	for k, it := range inv {
		if !it.Worn() && it.TemplateID == templateID && it.Quantity > 0 {
			stacks, held = append(stacks, k), held+it.Quantity
		}
	}
	if held < quantity {
		return nil, kernel.ErrNotEnoughItems
	}
	slices.SortStableFunc(stacks, func(a, b int) int {
		x, y := inv[a], inv[b]
		return cmp.Or(cmp.Compare(x.Quantity, y.Quantity), cmp.Compare(x.Tab, y.Tab), cmp.Compare(x.Slot, y.Slot))
	})
	var steps []Step
	left := quantity
	for _, k := range stacks {
		take := min(inv[k].Quantity, left)
		steps = append(steps, Step{At: k, Take: take})
		if left -= take; left == 0 {
			break
		}
	}
	return steps, nil
}
