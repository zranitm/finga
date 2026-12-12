package item

import (
	"reflect"
	"testing"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// A reply as the item module's first build stored it; a retry replays rows like it for as long as keys live.
const storedReply = `{"changed":[{"tab":"use","slot":3,"item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"red_potion","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"use","Slot":3,"Quantity":5}},{"tab":"etc","slot":0}]}`

func storedResult(t *testing.T) application.Changes {
	t.Helper()
	id, err := kernel.ParseItemID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := kernel.ParseCharacterID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012")
	if err != nil {
		t.Fatal(err)
	}
	return application.Changes{Changed: []model.Slot{
		{
			Tab:  gamedata.Use,
			Slot: 3,
			Item: &model.Item{ID: id, TemplateID: "red_potion", Owner: owner, Tab: gamedata.Use, Slot: 3, Quantity: 5},
		},
		{Tab: gamedata.Etc, Slot: 0},
	}}
}

func TestAStoredReplyDecodes(t *testing.T) {
	t.Parallel()
	got, err := decodeReply([]byte(storedReply))
	if err != nil {
		t.Fatal(err)
	}
	want := storedResult(t)
	if len(got.Changed) != 2 || got.Changed[1] != want.Changed[1] || got.Changed[0].Tab != want.Changed[0].Tab ||
		got.Changed[0].Slot != want.Changed[0].Slot {
		t.Fatalf("slots %+v", got.Changed)
	}
	if it := got.Changed[0].Item; it == nil || *it != *want.Changed[0].Item {
		t.Fatalf("item %+v, want %+v", it, want.Changed[0].Item)
	}
}

func TestAReplyIsStoredInTheSameFormat(t *testing.T) {
	t.Parallel()
	got, err := encodeReply(storedResult(t))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != storedReply {
		t.Fatalf(
			"stored reply changed: rows already stored would no longer read the same\ngot  %s\nwant %s",
			got,
			storedReply,
		)
	}
}

func TestAnEmptyReply(t *testing.T) {
	t.Parallel()
	got, err := encodeReply(application.Changes{})
	if err != nil || string(got) != `{"changed":null}` {
		t.Fatalf("encoded %s, %v", got, err)
	}
	for _, raw := range []string{`{"changed":null}`, ``} {
		if res, err := decodeReply([]byte(raw)); err != nil || res.Changed != nil {
			t.Fatalf("decoded %q as %+v, %v", raw, res, err)
		}
	}
}

func TestAReplyThatDoesNotDecodeFails(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{`{"changed":[{"tab":"use","slot":1,"item":{"ID":"nope"}}]}`, `{"changed":[{"tab":"use","slot":1,"item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","Owner":"nope"}}]}`, `[`} {
		if _, err := decodeReply([]byte(raw)); err == nil {
			t.Fatalf("decoded %s", raw)
		}
	}
}

// A reply keeps the revision its change took; one stored before revisions has none, and replays as revision 0.
func TestAReplyKeepsItsRevision(t *testing.T) {
	t.Parallel()
	res := storedResult(t)
	res.Revision = 42
	raw, err := encodeReply(res)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeReply(raw); err != nil || got.Revision != 42 || len(got.Changed) != 2 {
		t.Fatalf("decoded %s as %+v, %v; want revision 42 and both slots", raw, got, err)
	}
	if old, err := decodeReply([]byte(storedReply)); err != nil || old.Revision != 0 {
		t.Fatalf("a reply stored before revisions decoded as %+v, %v; want revision 0", old, err)
	}
}

// A hand-in's reply keeps the pieces it gave, so a repeat or a join tells of them again; a reply without them stores none.
func TestAReplyKeepsAHandInsPieces(t *testing.T) {
	t.Parallel()
	res := storedResult(t)
	res.Pieces = []string{"bronze_sword", "bronze_knife"}
	raw, err := encodeReply(res)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeReply(raw); err != nil || !reflect.DeepEqual(got.Pieces, res.Pieces) || len(got.Changed) != 2 {
		t.Fatalf("decoded %s as %+v, %v; want both pieces and both slots", raw, got, err)
	}
	if old, err := decodeReply([]byte(storedReply)); err != nil || old.Pieces != nil {
		t.Fatalf("a reply stored without pieces decoded as %+v, %v", old, err)
	}
}

// A reply with an equipment item, its roll stored beside it; rows like it replay for as long as keys live.
const storedRollReply = `{"changed":[{"tab":"equip","slot":2,"item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"equip","Slot":2,"Quantity":1,"Stats":{"PhysicalAttack":17,"CritRate":5}}}],"revision":3}`

func TestAReplyKeepsAnItemsRoll(t *testing.T) {
	t.Parallel()
	res := storedResult(t)
	sword := *res.Changed[0].Item
	sword.TemplateID, sword.Tab, sword.Slot, sword.Quantity = "iron_sword", gamedata.Equip, 2, 1
	sword.Stats = &progression.ItemStats{PhysicalAttack: 17, CritRate: 5}
	res = application.Changes{Changed: []model.Slot{{Tab: gamedata.Equip, Slot: 2, Item: &sword}}, Revision: 3}
	raw, err := encodeReply(res)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != storedRollReply {
		t.Fatalf(
			"stored reply changed: rows already stored would no longer read the same\ngot  %s\nwant %s",
			raw,
			storedRollReply,
		)
	}
	got, err := decodeReply(raw)
	if err != nil {
		t.Fatal(err)
	}
	if it := got.Changed[0].Item; it == nil || it.Stats == nil || *it.Stats != *sword.Stats {
		t.Fatalf("decoded %+v, want the roll %+v", it, *sword.Stats)
	}
	old, err := decodeReply([]byte(storedReply))
	if err != nil || old.Changed[0].Item.Stats != nil {
		t.Fatalf("a reply stored before rolls decoded as %+v, %v; want no roll", old.Changed[0].Item, err)
	}
}

// An equip's reply: the slot the sword left, the equip slot it fills, and all that is worn after it.
const storedEquipReply = `{"changed":[{"tab":"equip","slot":2}],"revision":4,"equipment":[{"slot":"weapon","item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"","Slot":0,"Quantity":1,"Stats":{"PhysicalAttack":17},"EquipSlot":"weapon"}}],"worn":[{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"","Slot":0,"Quantity":1,"Stats":{"PhysicalAttack":17},"EquipSlot":"weapon"}]}`

func TestAReplyKeepsWhatIsWorn(t *testing.T) {
	t.Parallel()
	sword := *storedResult(t).Changed[0].Item
	sword.TemplateID, sword.Tab, sword.Slot, sword.Quantity, sword.EquipSlot = "iron_sword", "", 0, 1, "weapon"
	sword.Stats = &progression.ItemStats{PhysicalAttack: 17}
	res := application.Changes{
		Changed:   []model.Slot{{Tab: gamedata.Equip, Slot: 2}},
		Equipment: []model.WornSlot{{Slot: "weapon", Item: &sword}},
		Worn:      []model.Item{sword},
		Revision:  4,
	}
	raw, err := encodeReply(res)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != storedEquipReply {
		t.Fatalf(
			"stored reply changed: rows already stored would no longer read the same\ngot  %s\nwant %s",
			raw,
			storedEquipReply,
		)
	}
	got, err := decodeReply(raw)
	if err != nil || !reflect.DeepEqual(got, res) {
		t.Fatalf("decoded %+v, %v; want %+v", got, err, res)
	}
	unequipped := application.Changes{Changed: res.Changed, Equipment: []model.WornSlot{{Slot: "weapon"}}, Revision: 5}
	raw, err = encodeReply(unequipped)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeReply(raw); err != nil || !reflect.DeepEqual(got, unequipped) {
		t.Fatalf("an unequip with nothing left worn decoded %s as %+v, %v", raw, got, err)
	}
}

// A reply with a full roll, every slot kind and every stat set, as the item module wrote it before its rolls were converted by type; its names are stored, so it never changes.
const storedFullReply = `{"changed":[{"tab":"equip","slot":2,"item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"equip","Slot":2,"Quantity":1,"Stats":{"STR":1,"DEX":2,"INT":3,"AGI":4,"VIT":5,"PhysicalAttack":6,"MagicAttack":7,"PhysicalDefense":8,"MagicDefense":9,"MaxHP":10,"Accuracy":11,"Evasion":12,"CritRate":13,"CritDamage":14,"Penetration":15,"HPRegen":16,"CooldownSpeed":17,"MoveSpeed":18},"EquipSlot":"weapon","Enhancement":4}}],"revision":9,"equipment":[{"slot":"weapon","item":{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"equip","Slot":2,"Quantity":1,"Stats":{"STR":1,"DEX":2,"INT":3,"AGI":4,"VIT":5,"PhysicalAttack":6,"MagicAttack":7,"PhysicalDefense":8,"MagicDefense":9,"MaxHP":10,"Accuracy":11,"Evasion":12,"CritRate":13,"CritDamage":14,"Penetration":15,"HPRegen":16,"CooldownSpeed":17,"MoveSpeed":18},"EquipSlot":"weapon","Enhancement":4}}],"worn":[{"ID":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b","TemplateID":"iron_sword","Owner":"0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012","Tab":"equip","Slot":2,"Quantity":1,"Stats":{"STR":1,"DEX":2,"INT":3,"AGI":4,"VIT":5,"PhysicalAttack":6,"MagicAttack":7,"PhysicalDefense":8,"MagicDefense":9,"MaxHP":10,"Accuracy":11,"Evasion":12,"CritRate":13,"CritDamage":14,"Penetration":15,"HPRegen":16,"CooldownSpeed":17,"MoveSpeed":18},"EquipSlot":"weapon","Enhancement":4}]}`

func fullResult(t *testing.T) application.Changes {
	t.Helper()
	id, err := kernel.ParseItemID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := kernel.ParseCharacterID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012")
	if err != nil {
		t.Fatal(err)
	}
	stats := progression.ItemStats{
		STR: 1, DEX: 2, INT: 3, AGI: 4, VIT: 5, PhysicalAttack: 6, MagicAttack: 7, PhysicalDefense: 8, MagicDefense: 9,
		MaxHP: 10, Accuracy: 11, Evasion: 12, CritRate: 13, CritDamage: 14, Penetration: 15, HPRegen: 16,
		CooldownSpeed: 17, MoveSpeed: 18,
	}
	sword := model.Item{
		ID: id, TemplateID: "iron_sword", Owner: owner, Tab: gamedata.Equip, Slot: 2, Quantity: 1,
		Stats: &stats, EquipSlot: "weapon", Enhancement: 4,
	}
	return application.Changes{
		Changed:   []model.Slot{{Tab: gamedata.Equip, Slot: 2, Item: &sword}},
		Equipment: []model.WornSlot{{Slot: "weapon", Item: &sword}},
		Worn:      []model.Item{sword},
		Revision:  9,
	}
}

func TestAStoredReplyWithARollDecodesAndIsWrittenAsStored(t *testing.T) {
	t.Parallel()
	want := fullResult(t)
	got, err := decodeReply([]byte(storedFullReply))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded %+v, want %+v", got, want)
	}
	written, err := encodeReply(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != storedFullReply {
		t.Fatalf("written %s, stored %s", written, storedFullReply)
	}
}
