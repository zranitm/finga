package item_test

import (
	"context"
	"errors"
	"testing"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/uuidv7"
)

func (h *harness) trade(
	key string,
	a, b model.Actor,
	give, take []application.TradeItem,
	goldA, goldB int64,
) (application.Changes, application.Changes, error) {
	res, err := h.svc.Trade(context.Background(), application.TradeRequest{Key: asKey(key),
		A: application.TradeSide{Actor: a, Items: give, Gold: goldA},
		B: application.TradeSide{Actor: b, Items: take, Gold: goldB}})
	return res.A, res.B, err
}

// held is a player's items by id with their quantity, for comparing before and after.
func (h *harness) snapshot(t *testing.T, a model.Actor) map[kernel.ItemID]int {
	t.Helper()
	inv, err := h.svc.Inventory(context.Background(), a.Character)
	if err != nil {
		t.Fatal(err)
	}
	out := map[kernel.ItemID]int{}
	for _, it := range inv.Items {
		out[it.ID] = it.Quantity
	}
	return out
}

// A trade gives each side what the other offered, items whole or the part of a stack, and gold, in one go under the trade's key: a retry answers both sides again and moves nothing, and the checks hold.
func TestATradeSwapsItemsAndGoldOnceAndAnswersBothSides(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	ann, bob := h.actor, h.other()
	h.fund(t, ann, 500)
	h.fund(t, bob, 100)
	sword := h.give(t, ann, "iron_sword", 1)
	potions := h.give(t, ann, "red_potion", 10)
	club := h.give(t, bob, "wooden_club", 1)
	key := uuidv7.NewString()
	give := []application.TradeItem{{ItemID: sword.ID, Quantity: 1}, {ItemID: potions.ID, Quantity: 4}}
	take := []application.TradeItem{{ItemID: club.ID, Quantity: 1}}
	a, b, err := h.trade(key, ann, bob, give, take, 300, 50)
	if err != nil {
		t.Fatal(err)
	}
	if h.heldBy(t, ann, "iron_sword") != 0 || h.heldBy(t, bob, "iron_sword") != 1 ||
		h.heldBy(t, ann, "red_potion") != 6 ||
		h.heldBy(t, bob, "red_potion") != 4 ||
		h.heldBy(t, ann, "wooden_club") != 1 ||
		h.heldBy(t, bob, "wooden_club") != 0 {
		t.Fatalf("items: ann %v, bob %v", h.snapshot(t, ann), h.snapshot(t, bob))
	}
	if h.goldOf(t, ann) != 250 || h.goldOf(t, bob) != 350 {
		t.Fatalf("gold: ann %d, bob %d; want 250 and 350", h.goldOf(t, ann), h.goldOf(t, bob))
	}
	if a.Wallet == nil || a.Wallet.Balance != 250 || a.Wallet.Delta != -250 || b.Wallet == nil ||
		b.Wallet.Balance != 350 ||
		b.Wallet.Delta != 250 {
		t.Fatalf("wallets: %+v, %+v", a.Wallet, b.Wallet)
	}
	if a.Revision == 0 || b.Revision == 0 || len(a.Changed) == 0 || len(b.Changed) == 0 {
		t.Fatalf("answers: %+v, %+v", a, b)
	}
	if h.locationOf(t, sword.ID) != "inventory" ||
		h.count(
			t,
			`SELECT count(*) FROM items WHERE id = $1 AND owner_id = $2`,
			[16]byte(sword.ID),
			[16]byte(bob.Character),
		) != 1 {
		t.Fatal("the sword did not change hands as one row")
	}
	before := h.count(t, `SELECT count(*) FROM item_events`)
	a2, b2, err := h.trade(key, ann, bob, give, take, 300, 50)
	if err != nil || h.count(t, `SELECT count(*) FROM item_events`) != before || h.goldOf(t, ann) != 250 ||
		a2.Revision != a.Revision ||
		b2.Revision != b.Revision ||
		b2.Wallet == nil ||
		b2.Wallet.Balance != 350 {
		t.Fatalf("the retry: %+v, %+v, %v; want the same answers and nothing moved", a2, b2, err)
	}
	if _, _, err := h.trade(key, ann, bob, give, take, 301, 50); !errors.Is(err, kernel.ErrIdempotencyKeyReused) {
		t.Fatalf("one key, other gold: %v; want ErrKeyReused", err)
	}
	checkInvariants(t, h.pool, h.data)
	_ = ctx
}

// A trade that can't complete moves nothing: a worn, another's or listed item, a side short of gold even when it is given more in the same trade, no room, and a malformed offer.
func TestATradeThatCantCompleteMovesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ann, bob := h.actor, h.other()
	h.fund(t, ann, 100)
	h.fund(t, bob, 1000)
	sword := h.give(t, ann, "iron_sword", 1)
	worn := h.added(t, "wooden_club")
	if _, err := h.equip(uuidv7.NewString(), worn.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	listed := h.give(t, ann, "wooden_sword", 1)
	if _, err := h.list(ann, listed.ID, 1, 10); err != nil {
		t.Fatal(err)
	}
	theirs := h.give(t, bob, "iron_sword", 1)
	potions := h.give(t, ann, "red_potion", 3)
	soldOff := h.give(t, ann, "wooden_sword", 1)
	if _, err := h.sell(uuidv7.NewString(), soldOff.ID); err != nil {
		t.Fatal(err)
	}
	one := func(it kernel.ItemID, q int) []application.TradeItem {
		return []application.TradeItem{{ItemID: it, Quantity: q}}
	}
	for _, c := range []struct {
		name         string
		give, take   []application.TradeItem
		goldA, goldB int64
		want         error
	}{
		{"a worn item", one(worn.ID, 1), nil, 0, 0, kernel.ErrItemWorn},
		{"a listed item", one(listed.ID, 1), nil, 0, 0, kernel.ErrItemNotFound},
		{"the other's item as one's own", one(theirs.ID, 1), nil, 0, 0, kernel.ErrItemNotFound},
		{"an item sold to a shop after it was offered", one(soldOff.ID, 1), nil, 0, 0, kernel.ErrItemNotFound},
		{"more of a stack than held", one(potions.ID, 4), nil, 0, 0, kernel.ErrBadQuantity},
		{"gold the giver lacks, though the other gives it back", one(sword.ID, 1), nil, 150, 500, kernel.ErrNotEnoughGold},
		{"an item twice", []application.TradeItem{{ItemID: sword.ID, Quantity: 1}, {ItemID: sword.ID, Quantity: 1}}, nil, 0, 0, kernel.ErrBadBatchSize},
		{"no item count", one(sword.ID, 0), nil, 0, 0, kernel.ErrBadQuantity},
		{"gold below nothing", nil, nil, -5, 0, kernel.ErrBadAmount},
		{"nothing at all", nil, nil, 0, 0, kernel.ErrBadBatchSize},
		{"nine items a side", make([]application.TradeItem, 9), nil, 0, 0, kernel.ErrBadBatchSize},
	} {
		beforeA, beforeB := h.snapshot(t, ann), h.snapshot(t, bob)
		goldA, goldB := h.goldOf(t, ann), h.goldOf(t, bob)
		_, _, err := h.trade(uuidv7.NewString(), ann, bob, c.give, c.take, c.goldA, c.goldB)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v; want %v", c.name, err, c.want)
		}
		if errors.Is(c.want, kernel.ErrNotEnoughGold) &&
			lacking(err) != ann.Character { // the world tells both players whose wallet it was
			t.Errorf("%s: refused for %v; want the giver, %v", c.name, lacking(err), ann.Character)
		}
		if len(h.snapshot(t, ann)) != len(beforeA) || len(h.snapshot(t, bob)) != len(beforeB) ||
			h.goldOf(t, ann) != goldA ||
			h.goldOf(t, bob) != goldB {
			t.Errorf("%s moved something", c.name)
		}
	}
	if _, _, err := h.trade(
		uuidv7.NewString(),
		ann,
		ann,
		one(sword.ID, 1),
		nil,
		0,
		0,
	); !errors.Is(
		err,
		kernel.ErrBadBatchSize,
	) {
		t.Errorf("a trade with oneself: %v", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// An item sold to a shop after it was offered is not found when the trade swaps, and nothing moves: the economy checks a trade's holds before a sale, but the swap does not rely on it.
func TestATradeOfAnItemSoldToAShopMovesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ann, bob := h.actor, h.other()
	sword := h.give(t, ann, "wooden_sword", 1)
	if _, err := h.sell(uuidv7.NewString(), sword.ID); err != nil {
		t.Fatal(err)
	}
	beforeA, beforeB := h.snapshot(t, ann), h.snapshot(t, bob)
	goldA, goldB := h.goldOf(t, ann), h.goldOf(t, bob)
	_, _, err := h.trade(
		uuidv7.NewString(),
		ann,
		bob,
		[]application.TradeItem{{ItemID: sword.ID, Quantity: 1}},
		nil,
		0,
		0,
	)
	if !errors.Is(err, kernel.ErrItemNotFound) {
		t.Fatalf("a trade of a sold item: %v; want ErrItemNotFound", err)
	}
	if len(h.snapshot(t, ann)) != len(beforeA) || len(h.snapshot(t, bob)) != len(beforeB) ||
		h.goldOf(t, ann) != goldA ||
		h.goldOf(t, bob) != goldB {
		t.Error("the trade moved something")
	}
	checkInvariants(t, h.pool, h.data)
}

// lacking is the character a refused trade names as the one short of room or gold.
func lacking(err error) kernel.CharacterID {
	if l, ok := errors.AsType[*kernel.Lacks](err); ok {
		return l.Character
	}
	return kernel.CharacterID{}
}

// fillEquip gives a player swords until their Equip tab is full, and returns them.
func (h *harness) fillEquip(t *testing.T, a model.Actor, n int) []application.TradeItem {
	t.Helper()
	var out []application.TradeItem
	for range n {
		out = append(out, application.TradeItem{ItemID: h.give(t, a, "wooden_sword", 1).ID, Quantity: 1})
	}
	return out
}

// A side with no free slot in the tab of what comes in refuses the trade, and nothing moves.
func TestATradeIntoAFullTabIsRefused(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ann, bob := h.actor, h.other()
	sword := h.give(t, ann, "iron_sword", 1)
	h.fillEquip(t, bob, model.SlotsPerTab)
	_, _, err := h.trade(
		uuidv7.NewString(),
		ann,
		bob,
		[]application.TradeItem{{ItemID: sword.ID, Quantity: 1}},
		nil,
		0,
		0,
	)
	if !errors.Is(err, kernel.ErrEquipTabFull) {
		t.Fatalf("a full Equip tab: %v; want ErrEquipTabFull", err)
	}
	if lacking(err) != bob.Character { // the world tells both players whose tab it was
		t.Fatalf("refused for %v; want the receiver with the full tab, %v", lacking(err), bob.Character)
	}
	if h.heldBy(t, ann, "iron_sword") != 1 || h.heldBy(t, bob, "iron_sword") != 0 {
		t.Fatal("the sword moved though the trade was refused")
	}
	checkInvariants(t, h.pool, h.data)
}

// A slot a whole item leaves is free for the item that takes its place: a swap goes in the order the slots free up when one side has room to start, and is refused when both tabs are full.
func TestASwapGoesInTheOrderTheSlotsFreeUp(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ann, bob := h.actor, h.other()
	iron := h.give(t, ann, "iron_sword", 1)
	h.fillEquip(t, ann, model.SlotsPerTab-1) // Ann's Equip tab is full
	bobs := h.fillEquip(t, bob, model.SlotsPerTab)
	give := []application.TradeItem{{ItemID: iron.ID, Quantity: 1}}
	if _, _, err := h.trade(
		uuidv7.NewString(),
		ann,
		bob,
		give,
		bobs[:1],
		0,
		0,
	); !errors.Is(
		err,
		kernel.ErrEquipTabFull,
	) {
		t.Fatalf("a swap with a full tab on each side: %v; want it refused, neither slot freeing first", err)
	}
	if h.heldBy(t, bob, "iron_sword") != 0 || h.heldBy(t, ann, "iron_sword") != 1 {
		t.Fatal("something moved though the swap was refused")
	}
	if _, err := h.svc.Discard(
		context.Background(),
		ann,
		application.DiscardRequest{Key: uuidv7.NewString(), ItemID: h.heldItem(t, ann, "wooden_sword").ID, Quantity: 1},
	); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.trade(uuidv7.NewString(), ann, bob, give, bobs[:1], 0, 0); err != nil {
		t.Fatalf("a swap once Ann has a free slot: %v; want it to go, Bob's slot freeing as hers fills", err)
	}
	if h.heldBy(t, bob, "iron_sword") != 1 || h.heldBy(t, ann, "iron_sword") != 0 {
		t.Fatal("the swap did not go through")
	}
	checkInvariants(t, h.pool, h.data)
}

// heldItem is the first item of a template a player holds.
func (h *harness) heldItem(t *testing.T, a model.Actor, template string) model.Item {
	t.Helper()
	inv, err := h.svc.Inventory(context.Background(), a.Character)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range inv.Items {
		if it.TemplateID == template {
			return it
		}
	}
	t.Fatalf("%s holds no %s", a.Character, template)
	return model.Item{}
}

// Whetstones used in a forge try and then traded away keep check 18 whole: the tries are the first owner's.
func TestAStackUsedInTheForgeCanBeTradedAfterwards(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	ann, bob := h.actor, h.other()
	sword := h.added(t, "wooden_sword")
	if _, err := h.equip(uuidv7.NewString(), sword.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	h.rolling(0)
	if _, err := h.enhance(uuidv7.NewString(), sword.ID, 0); err != nil {
		t.Fatal(err)
	}
	stones := h.inventoryItem(t, "rough_whetstone")
	if _, _, err := h.trade(
		uuidv7.NewString(),
		ann,
		bob,
		[]application.TradeItem{{ItemID: stones.ID, Quantity: stones.Quantity}},
		nil,
		0,
		0,
	); err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, h.pool, h.data)
}
