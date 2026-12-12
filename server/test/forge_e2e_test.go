package e2e_test

import (
	"context"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/shared/gamedata"
	"finga/pkg/uuidv7"
	"finga/pkg/wsconn"
	"finga/test/e2etest"
)

// enhancement.md section 8: at the blacksmith a +1 try, which is certain, takes its gold and a whetstone, raises the worn weapon, and tells the player how it ended, judged by the world's answers; a second try from the old level is refused as stale and takes nothing.
func TestAForgeTryRaisesTheWornWeaponAndATryFromTheOldLevelIsRefused(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	token, id := s.CreateCharacter(t, "smith", "Smith", "warrior")
	s.Place(
		t,
		id,
		"willowmere",
		gamedata.Point{X: 62, Z: 47},
		134,
		0,
	) // a metre from the stand-in's blacksmith at (62, 48)
	ctx := context.Background()
	actor := s.Actor(t, id)
	key := uuidv7.New()
	if _, err := s.Items.AddMany(
		ctx,
		actor,
		[]item.AddRequest{
			{Key: key.String(), Gold: 1000, GoldCause: item.GoldDrop, Cause: item.Cause{Type: item.CauseDrop, ID: key}},
		},
	); err != nil {
		t.Fatal(err)
	}
	stoneKey := uuidv7.New()
	if _, err := s.Items.Add(
		ctx,
		actor,
		item.AddRequest{
			Key:        stoneKey.String(),
			TemplateID: "rough_whetstone",
			Quantity:   5,
			Cause:      item.Cause{Type: item.CauseDrop, ID: stoneKey},
		},
	); err != nil {
		t.Fatal(err)
	}
	l, w := s.Hello(t, token, id)
	if len(w.Equipment) != 1 || w.Equipment[0].GetEquipSlot() != "weapon" ||
		w.Equipment[0].GetItem().GetEnhancement() != 0 {
		t.Fatalf("welcome equipment %+v; want the starter weapon at +0", w.Equipment)
	}
	weapon := w.Equipment[0].GetItem().GetItemId()
	before := w.GetCharacter().GetSheet().GetDerivedWorn().GetPhysicalAttack()

	l.Send(
		wsconn.Message{
			ReqID: "f-1",
			Data: &clientv1.Enhance{
				IdempotencyKey: e2etest.Key(),
				NpcId:          "willowbrook_blacksmith",
				ItemId:         weapon,
				At:             0,
			},
		},
	)
	got := l.Gather("Response", "Enhanced", "WalletChanged", "InventoryChanged", "StatsChanged")
	if r := got["Response"]; r.ReqID != "f-1" || !r.Data.(*clientv1.Response).GetOk() {
		t.Fatalf("the try answered %+v", r)
	}
	e := got["Enhanced"].Data.(*clientv1.Enhanced)
	if e.GetItemId() != weapon || e.GetResult() != clientv1.EnhanceResult_ENHANCE_RESULT_SUCCEEDED ||
		e.GetFrom() != 0 ||
		e.GetTo() != 1 ||
		e.GetChance() != 100 ||
		e.GetBreakChance() != 0 ||
		e.BreakRoll != nil {
		t.Fatalf("outcome %+v; want a certain +1 with no break to roll", e)
	}
	wallet := got["WalletChanged"].Data.(*clientv1.WalletChanged)
	if wallet.GetCause() != "enhance" || wallet.GetDelta() != -20 || wallet.GetGold() != 980 { // a level-1 weapon's +1
		t.Fatalf("wallet %+v; want 20 gold taken for the forge, 980 left", wallet)
	}
	ic := got["InventoryChanged"].Data.(*clientv1.InventoryChanged)
	if len(ic.Equipment) != 1 || ic.Equipment[0].GetEquipSlot() != "weapon" ||
		ic.Equipment[0].GetItem().GetItemId() != weapon ||
		ic.Equipment[0].GetItem().GetEnhancement() != 1 {
		t.Fatalf("inventory change %+v; want the weapon at +1 in its slot", ic)
	}
	if after := got["StatsChanged"].Data.(*clientv1.StatsChanged).GetSheet().
		GetDerivedWorn().
		GetPhysicalAttack(); after < before {
		t.Fatalf("attack %v after, %v before; want no less (+1 adds 3%% of the roll, rounded down)", after, before)
	}
	var level, tries, stones int
	if err := s.DB.QueryRow(ctx, `SELECT enhancement FROM items WHERE id = $1`, weapon).
		Scan(&level); err != nil ||
		level != 1 {
		t.Fatalf("the weapon's stored level %d (%v); want 1", level, err)
	}
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM enhance_tries WHERE item_id = $1 AND result = 'succeeded' AND chance = 100`, weapon).
		Scan(&tries); err != nil ||
		tries != 1 {
		t.Fatalf("%d tries kept (%v); want the one", tries, err)
	}
	if _, quantity, _ := s.ItemTotals(t, id, "rough_whetstone"); quantity != 4 {
		t.Fatalf("%d whetstones left; want 4 of 5", quantity)
	} else {
		stones = quantity
	}

	l.Send(
		wsconn.Message{
			ReqID: "f-2",
			Data: &clientv1.Enhance{
				IdempotencyKey: e2etest.Key(),
				NpcId:          "willowbrook_blacksmith",
				ItemId:         weapon,
				At:             0,
			},
		},
	)
	if r := l.Expect(
		"Response",
	); r.ReqID != "f-2" || r.Data.(*clientv1.Response).GetOk() ||
		r.Data.(*clientv1.Response).Code != code("ENHANCE_STALE") {
		t.Fatalf("a try from the old level answered %+v; want ENHANCE_STALE", r)
	}
	if _, quantity, _ := s.ItemTotals(t, id, "rough_whetstone"); quantity != stones {
		t.Fatalf("%d whetstones after the refusal; want %d", quantity, stones)
	}
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM enhance_tries WHERE item_id = $1`, weapon).
		Scan(&tries); err != nil ||
		tries != 1 {
		t.Fatalf("%d tries kept after the refusal (%v); want still the one", tries, err)
	}
}
