package item

import (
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
