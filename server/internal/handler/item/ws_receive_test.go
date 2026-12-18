package item

import (
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/pkg/copytest"
)

// The slots a move or a discard changed reach the client with every field: each item with its roll.
func TestTheSlotsACommandChangedKeepEveryField(t *testing.T) {
	renames := itemRenames("Changed.Item", "Slots.Item")
	renames["Changed"] = "Slots"
	match := copytest.Match{
		Renames: renames,
		Skip: map[string]string{
			"Changed.Item.EquipSlot": "an item in a tab is worn nowhere",
			"Changed.Item.Owner":     "the owner is the caller, who needs no telling",
			"Equipment":              "a move or a discard changes no worn item",
			"Worn":                   "a move or a discard changes no worn item",
			"Piece":                  "an add's piece comes beside its slots",
			"Pieces":                 "only a hand-in, which the world asks for, gives pieces",
			"Look":                   "a move or a discard changes no look",
			"Wallet":                 "a move or a discard moves no gold",
			"Sold":                   "a market buy tells its seller, which no inventory change carries",
			"Enhanced":               "a forge try's outcome comes in the forge's own answer",
		},
	}
	if got := match.Diff[item.Result, *clientv1.InventoryChanged](inventoryChanged); len(got) > 0 {
		t.Error(got)
	}
}

// itemRenames are an item's fields under the wire's names, from one path to another.
func itemRenames(from, to string) map[string]string {
	renames := map[string]string{from: to, from + ".TemplateID": to + ".Template", from + ".ID": to + ".ItemId"}
	for f, w := range map[string]string{"STR": "Str", "DEX": "Dex", "INT": "Int", "AGI": "Agi", "VIT": "Vit", "MaxHP": "MaxHp", "HPRegen": "HpRegen"} {
		renames[from+".Stats."+f] = to + ".Stats." + w
	}
	return renames
}
