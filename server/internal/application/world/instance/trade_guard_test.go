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
	"finga/pkg/transient"
)

// A trade message answers unavailable for a character not on the map through its connection, and ErrCharacterDead for a
// dead player, before it looks at what it asks.
func TestATradeMessageAnswersByPresenceConnectionAndLife(t *testing.T) {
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
		act := func(id kernel.CharacterID, conn string) error {
			done := asyncErr(func() error {
				return inst.Trade(
					context.Background(),
					id,
					conn,
					model.TradeAct{Kind: model.TradeInvite, Target: kernel.NewCharacterID()},
				)
			})
			tick(1)
			return <-done
		}
		if err := act(kernel.NewCharacterID(), "c1"); !errors.Is(err, transient.ErrUnavailable) {
			t.Errorf("a character not on the map: %v; want unavailable", err)
		}
		if err := act(p.ID, "c2"); !errors.Is(err, transient.ErrUnavailable) {
			t.Errorf("another connection: %v; want unavailable", err)
		}
		if err := act(p.ID, "c1"); !errors.Is(err, kernel.ErrTradeNobody) {
			t.Errorf("a living player inviting a stranger: %v; want ErrTradeNobody", err)
		}
		untilDead(t, s, p.ID)
		if err := act(p.ID, "c1"); !errors.Is(err, kernel.ErrCharacterDead) {
			t.Errorf("a dead player: %v; want ErrCharacterDead", err)
		}
	})
}
