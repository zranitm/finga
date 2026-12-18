package item

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	model "finga/internal/model/account"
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
	welcomeInventory(model.Welcome{}, item.Inventory{Gold: 1234, GoldRevision: 77}, &out)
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

// Every method of the Push makes a message a connection can send: the client's own, which a push the outbox could not send would never be. A zero input is enough to find one that returns anything else.
func TestEveryMethodOfThePushMakesAMessage(t *testing.T) {
	push := New()
	value := reflect.ValueOf(push)
	seen := 0
	for m := range reflect.TypeOf(push).Methods() {
		seen++
		args := make([]reflect.Value, 0, m.Type.NumIn()-1)
		for k := 1; k < m.Type.NumIn(); k++ {
			args = append(args, reflect.New(m.Type.In(k)).Elem())
		}

		got := func() (out any) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panicked on a zero input: %v", m.Name, r)
				}
			}()
			return value.MethodByName(m.Name).Call(args)[0].Interface()
		}()
		if _, ok := got.(proto.Message); !ok {

			t.Errorf("%s made a %T, which no connection can send", m.Name, got)
		}
	}
	if seen == 0 {
		t.Fatal("found no method of the Push: is the walk broken?")
	}
}
