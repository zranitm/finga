package message

import (
	"testing"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/pkg/copytest"
)

// itemRenames are an item's fields under the wire's names, from one path to another.
func itemRenames(from, to string) map[string]string {
	renames := map[string]string{from: to, from + ".TemplateID": to + ".Template", from + ".ID": to + ".ItemId"}
	for f, w := range map[string]string{"STR": "Str", "DEX": "Dex", "INT": "Int", "AGI": "Agi", "VIT": "Vit", "MaxHP": "MaxHp", "HPRegen": "HpRegen"} {
		renames[from+".Stats."+f] = to + ".Stats." + w
	}
	return renames
}

// An inventory reaches the client in its Welcome with every field of every item, its roll too: those in a tab as items, the worn ones by their equip slot.
func TestAnInventoryKeepsItsFields(t *testing.T) {
	inventory := func(wearing bool) func(item.Inventory) []*clientv1.ItemView {
		return func(inv item.Inventory) []*clientv1.ItemView {
			for i := range inv.Items {
				if !wearing {
					inv.Items[i].EquipSlot = ""
				}
			}
			if !wearing {
				return inventoryItems(inv)
			}
			var out []*clientv1.ItemView
			for _, s := range worn(inv) {
				out = append(out, s.Item)
			}
			return out
		}
	}
	tabs := copytest.Match{Renames: itemRenames("Items", "")}
	tabs.Skip = map[string]string{
		"Revision":     "the revision is the Welcome's own: TestAnInventoryKeepsItsRevision",
		"Gold":         "the wallet is the Welcome's own: TestAnInventoryCarriesItsGold",
		"GoldRevision": "the wallet's revision is the Welcome's own: TestAnInventoryCarriesItsGold",
		"Items.Owner":  "the owner is the caller, who needs no telling",
	}
	if got := tabs.Diff(inventory(false)); len(got) > 0 {
		t.Errorf("in tabs: %v", got)
	}
	wornM := copytest.Match{Renames: itemRenames("Items", "")}
	wornM.Skip = map[string]string{
		"Revision":     "the revision is the Welcome's own: TestAnInventoryKeepsItsRevision",
		"Gold":         "the wallet is the Welcome's own: TestAnInventoryCarriesItsGold",
		"GoldRevision": "the wallet's revision is the Welcome's own: TestAnInventoryCarriesItsGold",
	}
	wornM.Skip["Items.EquipSlot"] = "it names the equip slot, which the slot carries"
	wornM.Skip["Items.Owner"] = "the owner is the caller, who needs no telling"
	if got := wornM.Diff(inventory(true)); len(got) > 0 {
		t.Errorf("worn: %v", got)
	}
}

// The gold a character holds reaches the client in its Welcome, beside its items.
func TestAnInventoryCarriesItsGold(t *testing.T) {
	var out clientv1.Welcome
	welcomeInventory(item.Inventory{Gold: 1234, GoldRevision: 77}, &out)
	if out.GetGold() != 1234 || out.GetGoldRevision() != 77 {
		t.Fatalf("the Welcome holds %d gold at revision %d, want 1234 at 77", out.GetGold(), out.GetGoldRevision())
	}
}

// The piece an add to the wardrobe made is told as the item's: its ID, and an item as what gave it.
func TestAnAddedPieceIsToldAsTheItems(t *testing.T) {
	got := pieceAdded(item.PiecesAdded{Piece: "knight_plate"})
	if len(got.Pieces) != 1 || got.Pieces[0].Id != "knight_plate" || got.Pieces[0].Cause != item.PieceFromItem {
		t.Fatalf("told %+v", got)
	}
}

// The slots an item command changed reach the client with every field: each item with its roll.
func TestTheSlotsACommandChangedKeepEveryField(t *testing.T) {
	renames := itemRenames("Changed.Item", "Slots.Item")
	renames["Changed"] = "Slots"
	match := copytest.Match{
		Renames: renames,
		Skip: map[string]string{
			"Changed.Item.EquipSlot": "an item in a tab is worn nowhere",
			"Changed.Item.Owner":     "the owner is the caller, who needs no telling",
		},
	}
	if got := match.Diff[item.InventoryChanged, *clientv1.InventoryChanged](itemsChanged); len(got) > 0 {
		t.Error(got)
	}
}

// Each of the item module's deliveries is a message the client has, the module's own.
func TestTheItemEventsMakeMessages(t *testing.T) {
	changed := item.InventoryChanged{Changed: []item.Slot{{Tab: "gear", Slot: 2}}, Revision: 9}
	for name, c := range map[string]struct {
		event any
		want  proto.Message
	}{
		"slots": {changed, &clientv1.InventoryChanged{Slots: []*clientv1.InventorySlot{{Tab: "gear", Slot: 2}}, Revision: 9}},
		"piece": {item.PiecesAdded{Piece: "knight_plate"}, pieceAdded(item.PiecesAdded{Piece: "knight_plate"})},
	} {
		if got, err := Item(c.event); err != nil || !proto.Equal(got, c.want) {
			t.Errorf("%s: made %v (%v), want %v", name, got, err, c.want)
		}
	}
}

// The gold a shop or the market moved, and a seller's notice of a sale, reach the client with every field.
func TestWhatTheItemModuleSaysOfGoldKeepsItsFields(t *testing.T) {
	wallet := copytest.Match{
		Renames:  map[string]string{"Balance": "Gold"},
		Computed: map[string]string{"Mob": "only a kill's gold, which the world tells, names a mob"},
	}
	if got := wallet.Diff(itemWallet); len(got) > 0 {
		t.Errorf("WalletChanged: %v", got)
	}
	if got := (copytest.Match{Renames: map[string]string{"Balance": "Gold"}}).Diff(itemSold); len(got) > 0 {
		t.Errorf("MarketSold: %v", got)
	}
}
