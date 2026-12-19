package item

import (
	"encoding/hex"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
)

// A changed fingerprint refuses every retry stored before the deploy; a deliberate change bumps the version and value.
func TestFingerprintsAreStable(t *testing.T) {
	c, err := kernel.ParseCharacterID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9012")
	if err != nil {
		t.Fatal(err)
	}
	item, err := kernel.ParseItemID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0b")
	if err != nil {
		t.Fatal(err)
	}
	other, err := kernel.ParseItemID("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9a0c")
	if err != nil {
		t.Fatal(err)
	}
	drop := uuid.MustParse("0190a0f4-1c2d-7e3f-8a4b-5c6d7e8f9c0d")
	slot := 7
	trial := HandInInput{
		Quest:      "warriors_trial",
		Completion: 1,
		Take:       []model.Grant{{Item: "slime_gel", Quantity: 4}},
		Give:       []RewardLine{{TemplateID: "red_potion", Quantity: 20}},
	}
	withPiece := trial
	withPiece.Pieces = []string{"bronze_sword"}
	for _, tc := range []struct {
		name string
		got  []byte
		want string
	}{
		{"add", AddInput{Key: "k-1", TemplateID: "slime_gel", Quantity: 3, Cause: model.Cause{Type: model.CauseDrop, ID: drop}}.fingerprint(c), "9bc9067390e6ffe7307c29d20b1e993f3811fe3e628349f50194bae4b48414b2"},
		{"add with a roll", AddInput{Key: "k-1", TemplateID: "iron_sword", Quantity: 1, Cause: model.Cause{Type: model.CauseDrop, ID: drop}, Stats: &progression.ItemStats{PhysicalAttack: 17, CritRate: 5}}.fingerprint(c), "4ec5f4c807274c84caa1a56dc35f00d442303ff2cccbbc84cefe0b774bd92d7d"},
		{"add with a later stat", AddInput{Key: "k-1", TemplateID: "iron_sword", Quantity: 1, Cause: model.Cause{Type: model.CauseDrop, ID: drop}, Stats: &progression.ItemStats{PhysicalAttack: 17, MagicAttack: 4, MoveSpeed: 20}}.fingerprint(c), "f135b8dab00210ff7e94eb442034884e9a38a4afdd7627c5f45b98b3485a84c4"},
		{"move", MoveRequest{Key: "k-1", ItemID: item, Tab: gamedata.Use, Slot: 7}.fingerprint(c), "75b5e3b6161dbf0fe70935cb9e77fbb717c119ff92df45c1c9d951780f49e026"},
		{"equip", EquipRequest{Key: "k-1", ItemID: item, EquipSlot: "ring_2", Level: 9, Class: kernel.Class("warrior")}.fingerprint(c), "4d802f08e9649e4e7d82a0577e6e6b94655d4a9ab4f4dbd0ce2474cab43d8023"},
		{"unequip", UnequipRequest{Key: "k-1", EquipSlot: "ring_2"}.fingerprint(c), "073208012179538dcf3df878102415c402d45d6bb8c5bb35a7a4072838584c51"},
		{"unequip to a slot", UnequipRequest{Key: "k-1", EquipSlot: "ring_2", ToSlot: &slot}.fingerprint(c), "14261d0402ea762f54c4b35d003f976f5c4358e134d16bacb86463a987a78394"},
		{"discard", DiscardRequest{Key: "k-1", ItemID: item, Quantity: 2}.fingerprint(c), "693b3c5bd5cd91ea7cd9157dead199a007206e0f3090fafb9ad8b11cfdaba75e"},
		{"discard many", DiscardManyRequest{Key: "k-1", ItemIDs: []kernel.ItemID{item, other}}.fingerprint(c), "350cb85b85ec945be97205521609fdb302b7acc6ebacbda7de466cda5b030470"},
		{"hand-in", trial.fingerprint(c), "fe7f29d2cd8b24d0fc21517900c98909f08d6204eafa31d9f4f54b5cc704241c"},
		{"hand-in with a piece", withPiece.fingerprint(c), "e197560b071796382fc94bddfa4ac05e0ce390ce1d5876ad25670725166887b6"},
	} {
		if got := hex.EncodeToString(tc.got); got != tc.want {
			t.Errorf(
				"%s fingerprint changed: retries made before this deploy would be refused\ngot  %s\nwant %s",
				tc.name,
				got,
				tc.want,
			)
		}
	}
}

// The same input from another character is another request, and the key is not part of it.
func TestAFingerprintNamesTheCharacterNotTheKey(t *testing.T) {
	in := MoveRequest{Key: "k-1", ItemID: kernel.NewItemID(), Tab: gamedata.Use, Slot: 7}
	c := kernel.NewCharacterID()
	if hex.EncodeToString(in.fingerprint(c)) == hex.EncodeToString(in.fingerprint(kernel.NewCharacterID())) {
		t.Fatal("two characters' moves share a fingerprint")
	}
	other := in
	other.Key = "k-2"
	if hex.EncodeToString(in.fingerprint(c)) != hex.EncodeToString(other.fingerprint(c)) {
		t.Fatal("the key changed the fingerprint")
	}
}

// A roll is part of an add: the same drop rolled otherwise is another request.
func TestAnAddsRollIsPartOfItsFingerprint(t *testing.T) {
	c := kernel.NewCharacterID()
	in := AddInput{
		Key:        "k-1",
		TemplateID: "iron_sword",
		Quantity:   1,
		Cause:      model.Cause{Type: model.CauseDrop},
		Stats:      &progression.ItemStats{PhysicalAttack: 17},
	}
	other := in
	other.Stats = &progression.ItemStats{PhysicalAttack: 18}
	none := in
	none.Stats = nil
	if hex.EncodeToString(in.fingerprint(c)) == hex.EncodeToString(other.fingerprint(c)) ||
		hex.EncodeToString(in.fingerprint(c)) == hex.EncodeToString(none.fingerprint(c)) {
		t.Fatal("two rolls, or a roll and none, share a fingerprint")
	}
	seen := map[string]string{hex.EncodeToString(none.fingerprint(c)): "no roll"}
	stats := reflect.TypeFor[progression.ItemStats]()
	for i := range stats.NumField() {
		var roll progression.ItemStats
		reflect.ValueOf(&roll).Elem().Field(i).SetInt(1)
		one := in
		one.Stats = &roll
		fp := hex.EncodeToString(one.fingerprint(c))
		if was, ok := seen[fp]; ok {
			t.Fatalf("a roll of 1 %s shares a fingerprint with %s", stats.Field(i).Name, was)
		}
		seen[fp] = stats.Field(i).Name
	}
}

// An equip is the item and the slot: a retry after a level-up, a spend, or as another class, is the same request.
func TestAnEquipsFingerprintLeavesOutTheLevelClassAndStats(t *testing.T) {
	c, item := kernel.NewCharacterID(), kernel.NewItemID()
	in := EquipRequest{
		Key:    "k-1",
		ItemID: item,
		Level:  3,
		Class:  kernel.Class("warrior"),
		Stats:  gamedata.Stats{STR: 12},
	}
	later := in
	later.Level, later.Class, later.Stats = 4, kernel.Class("bowman"), gamedata.Stats{STR: 13, DEX: 5}
	elsewhere := in
	elsewhere.EquipSlot = "ring_2"
	if hex.EncodeToString(in.fingerprint(c)) != hex.EncodeToString(later.fingerprint(c)) ||
		hex.EncodeToString(in.fingerprint(c)) == hex.EncodeToString(elsewhere.fingerprint(c)) {
		t.Fatal("the level, class or stats are part of an equip, or the slot is not")
	}
}
