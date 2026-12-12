package instance_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// forgeRun is a town with a player at the Willowbrook blacksmith wearing a wooden sword rolled 10 attack, and the equipment fake that answers its tries.
func forgeRun(t *testing.T, eq *fakeEquipment, npc string) (inst forgeInstance, p model.Player, s *worldtest.Sink) {
	t.Helper()
	data := worldtest.LoadData(t)
	i, stop := worldtest.RunMap(
		t,
		data,
		worldtest.Town(data),
		nil,
		worldtest.Options{Equipment: eq, ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
	)
	t.Cleanup(stop)
	p = besideNPC(t, data, "Ayla", npc)
	p.Level, p.Connection = 2, "c1"
	p.Worn = model.Worn{
		Revision: 4,
		Items:    []model.WornItem{{Template: "wooden_sword", Stats: progression.ItemStats{PhysicalAttack: 10}}},
	}
	return forgeInstance{i}, p, join(t, i, p)
}

type forgeInstance struct {
	in interface {
		Enhance(ctx context.Context, id kernel.CharacterID, conn, npc, key string, item kernel.ItemID, at int) error
	}
}

func (f forgeInstance) try(p model.Player, npc string, at int) <-chan error {
	return asyncErr(func() error {
		return f.in.Enhance(context.Background(), p.ID, "c1", npc, "k-1", kernel.NewItemID(), at)
	})
}

// A try at a blacksmith within reach goes to the item module as sent, and once it answers the player has the stats of the weapon's new level, the gold it cost and the outcome.
func TestAForgeTryAppliesTheNewStatsTheGoldAndTheOutcome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		weapon := &model.SlotItem{
			ID:          kernel.NewItemID(),
			Template:    "wooden_sword",
			Quantity:    1,
			Stats:       &progression.ItemStats{PhysicalAttack: 10},
			Enhancement: 15,
		}
		eq := &fakeEquipment{forged: model.Enhancing{
			Slots:     []model.Slot{{Tab: "etc", Slot: 3}},
			Equipment: []model.EquipSlot{{Slot: "weapon", Item: weapon}},
			Worn: model.Worn{
				Revision: 5,
				Items:    []model.WornItem{{Template: "wooden_sword", Stats: *weapon.Stats, Enhancement: 15}},
			},
			Wallet:  &model.Wallet{Balance: 900, Delta: -20, Revision: 7},
			Outcome: model.Enhanced{Item: weapon.ID, Result: "succeeded", From: 14, To: 15, Chance: 10, Roll: 3},
		}}
		f, p, s := forgeRun(t, eq, "willowbrook_blacksmith")
		before := eventsOf[model.StatsChanged](s)
		done := f.try(p, "willowbrook_blacksmith", 14)
		tick(4)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if c := eq.enhances[0]; c.Character != p.ID || c.Account != p.Account || c.Key != "k-1" || c.At != 14 {
			t.Fatalf("call %+v; want the try as sent, for this character", c)
		}
		stats := eventsOf[model.StatsChanged](s)
		if len(stats) != len(before)+1 || stats[len(stats)-1].Sheet == nil ||
			stats[len(stats)-1].Sheet.DerivedWorn.PhysicalAttack != 10+6 { // +15's 65% of a rolled 10, rounded down
			t.Fatalf("stats changes %+v; want the +15 sword's 16 attack as the equipment's share", stats)
		}
		wallet := eventsOf[model.WalletChanged](s)
		if len(wallet) != 1 || wallet[0].Balance != 900 || wallet[0].Delta != -20 || wallet[0].Cause != "enhance" ||
			wallet[0].Revision != 7 {
			t.Fatalf("wallet changes %+v", wallet)
		}
		out := eventsOf[model.Enhanced](s)
		if len(out) != 1 || out[0].Item != weapon.ID || out[0].Result != "succeeded" || out[0].From != 14 ||
			out[0].To != 15 ||
			out[0].Chance != 10 ||
			out[0].Roll != 3 {
			t.Fatalf("outcomes %+v", out)
		}
		inv := eventsOf[model.InventoryChanged](s)
		if len(inv) != 1 || len(inv[0].Slots) != 1 || len(inv[0].Equipment) != 1 ||
			inv[0].Equipment[0].Item.Enhancement != 15 {
			t.Fatalf("inventory changes %+v; want the stones' slot and the weapon at +15", inv)
		}
	})
}

// A weapon that breaks leaves the player unarmed: the stats drop back, the slot comes empty, and the outcome says broken.
func TestABrokenWeaponLeavesThePlayerUnarmed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := kernel.NewItemID()
		eq := &fakeEquipment{forged: model.Enhancing{
			Equipment: []model.EquipSlot{{Slot: "weapon"}},
			Worn:      model.Worn{Revision: 5},
			Wallet:    &model.Wallet{Balance: 100, Delta: -900, Revision: 8},
			Outcome: model.Enhanced{
				Item:        id,
				Result:      "broken",
				From:        14,
				To:          14,
				Chance:      15,
				Roll:        60,
				BreakChance: 20,
				BreakRoll:   new(int),
			},
		}}
		f, p, s := forgeRun(t, eq, "willowbrook_blacksmith")
		done := f.try(p, "willowbrook_blacksmith", 14)
		tick(4)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		stats := eventsOf[model.StatsChanged](s)
		if got := stats[len(stats)-1]; got.Sheet == nil || got.Sheet.DerivedWorn.PhysicalAttack != 0 {
			t.Fatalf("stats %+v; want nothing worn", got)
		}
		inv := eventsOf[model.InventoryChanged](s)
		if len(inv) != 1 || len(inv[0].Equipment) != 1 || inv[0].Equipment[0].Item != nil {
			t.Fatalf("inventory changes %+v; want the weapon slot emptied", inv)
		}
		if out := eventsOf[model.Enhanced](s); len(out) != 1 || out[0].Result != "broken" || out[0].BreakRoll == nil {
			t.Fatalf("outcomes %+v", out)
		}
	})
}

// Only a blacksmith within reach forges: another NPC, or none in reach, is refused before the item module hears of it.
func TestOnlyABlacksmithWithinReachForges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eq := &fakeEquipment{}
		f, p, s := forgeRun(t, eq, "willowbrook_broker") // standing beside the broker
		for name, npc := range map[string]string{"the broker, in reach": "willowbrook_broker", "the blacksmith, out of reach": "willowbrook_blacksmith", "an NPC that isn't there": "no_such_npc"} {
			done := f.try(p, npc, 0)
			tick(3)
			if err := <-done; !errors.Is(err, kernel.ErrNpcOutOfReach) {
				t.Errorf("%s: %v; want ErrNpcOutOfReach", name, err)
			}
		}
		if n := len(eq.enhances); n != 0 || len(eventsOf[model.Enhanced](s)) != 0 {
			t.Fatalf("%d calls reached the item module; want none", n)
		}
	})
}

// An item module that refuses a try tells the player nothing more than the refusal.
func TestARefusedForgeTryChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eq := &fakeEquipment{err: kernel.ErrNotEnoughGold}
		f, p, s := forgeRun(t, eq, "willowbrook_blacksmith")
		done := f.try(p, "willowbrook_blacksmith", 0)
		tick(4)
		if err := <-done; !errors.Is(err, kernel.ErrNotEnoughGold) {
			t.Fatalf("%v; want ErrNotEnoughGold", err)
		}
		if n := len(
			eventsOf[model.WalletChanged](s),
		) + len(
			eventsOf[model.Enhanced](s),
		) + len(
			eventsOf[model.InventoryChanged](s),
		); n != 0 {
			t.Fatalf("%d changes told after a refusal", n)
		}
	})
}
