package instance_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// Each message a player sends the map for their own character answers unavailable for a character not on the map
// through that connection, and by its own rule for one that is: an equip or a potion is refused to a dead player, while
// points, skill points and a quest's abandon go on for one.
func TestAMessageForOnesOwnCharacterAnswersByPresenceConnectionAndLife(t *testing.T) {
	item := kernel.NewItemID()
	type ask func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error
	for name, tt := range map[string]struct {
		ask      ask
		deadWant func(error) bool // the answer to a dead player on their own connection
		why      string
		canAsk   bool // whether a living player's own press can be sent without an item module
	}{
		"equip": {
			func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error {
				return inst.Equip(ctx, id, conn, "k", item, "")
			},
			func(err error) bool { return errors.Is(err, kernel.ErrCharacterDead) }, "ErrCharacterDead", false,
		},
		"use": {
			func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error {
				return inst.UseItem(ctx, id, conn, "k", item, "red_potion")
			},
			func(err error) bool { return errors.Is(err, kernel.ErrCharacterDead) }, "ErrCharacterDead", false,
		},
		"points": {
			func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error {
				return inst.SpendPoints(ctx, id, conn, 0, gamedata.Stats{STR: 1})
			},
			func(err error) bool { return errors.Is(err, kernel.ErrNotEnoughPoints) }, "ErrNotEnoughPoints", true,
		},
		"skill points": {
			func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error {
				return inst.SpendSkillPoints(ctx, id, conn, 0, map[string]int{"x": 1})
			},
			func(err error) bool { return errors.Is(err, kernel.ErrSkillNotLearnable) }, "ErrSkillNotLearnable", true,
		},
		"abandon": {
			func(inst *instance.Instance, ctx context.Context, id kernel.CharacterID, conn string) error {
				return inst.AbandonQuest(ctx, id, conn, "errand")
			},
			func(err error) bool { return err == nil }, "nil", true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				inst, stop := worldtest.RunMap(
					t,
					worldtest.LoadData(t),
					arena(t, time.Hour),
					nil,
					worldtest.Options{Transfer: &transferRecorder{}},
				)
				defer stop()
				tick(1)
				p := warriorAt(nextToSlime)
				p.HP, p.Connection = 1, "c1"
				s := join(t, inst, p)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				ask := func(id kernel.CharacterID, conn string) error {
					done := asyncErr(func() error { return tt.ask(inst, ctx, id, conn) })
					tick(1)
					return <-done
				}
				if err := ask(kernel.NewCharacterID(), "c1"); !errors.Is(err, transient.ErrUnavailable) {
					t.Errorf("a character not on the map: %v; want unavailable", err)
				}
				if err := ask(p.ID, "c2"); !errors.Is(err, transient.ErrUnavailable) {
					t.Errorf("another connection: %v; want unavailable", err)
				}
				if tt.canAsk {
					if err := ask(p.ID, "c1"); !tt.deadWant(err) {
						t.Errorf("a living player's own press: %v; want %s", err, tt.why)
					}
				}
				untilDead(t, s, p.ID)
				if err := ask(p.ID, "c1"); !tt.deadWant(err) {
					t.Errorf("a dead player's own press: %v; want %s", err, tt.why)
				}
			})
		})
	}
}
