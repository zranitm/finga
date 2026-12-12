package instance_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// asks is a message addressed to a player, sent as the connection conn says the character id is on this map.
type asks func(inst *instance.Instance, id kernel.CharacterID, conn, waypoint string) <-chan error

var teleportAsks asks = func(inst *instance.Instance, id kernel.CharacterID, conn, waypoint string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- inst.Teleport(context.Background(), id, conn, waypoint, 0) }()
	return done
}

var switchAsks asks = func(inst *instance.Instance, id kernel.CharacterID, conn, _ string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- inst.SwitchChannel(context.Background(), id, conn, 2, 0) }()
	return done
}

// A message addressed to a player answers by who is asking and what state they are in, each message in its own words:
// unavailable for a character not on the map through that connection, ErrTeleportBusy for a channel already running, and
// ErrTeleportDead for a dead player; a teleport judges its waypoint before the player's death.
func TestAPlayersMessagesAnswerByPresenceConnectionAndLife(t *testing.T) {
	for name, tt := range map[string]struct {
		ask      asks
		unknown  error // what a dead player's press at a waypoint nobody has answers
		waypoint string
	}{
		"teleport": {teleportAsks, kernel.ErrTeleportUnknownWaypoint, "palmwater"},
		"switch":   {switchAsks, kernel.ErrTeleportDead, ""},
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
				ask := func(id kernel.CharacterID, conn, waypoint string) error {
					done := tt.ask(inst, id, conn, waypoint)
					tick(1)
					return <-done
				}
				if err := ask(kernel.NewCharacterID(), "c1", tt.waypoint); !errors.Is(err, transient.ErrUnavailable) {
					t.Errorf("a character not on the map: %v; want unavailable", err)
				}
				if err := ask(p.ID, "c2", tt.waypoint); !errors.Is(err, transient.ErrUnavailable) {
					t.Errorf("another connection: %v; want unavailable", err)
				}
				if err := ask(p.ID, "c1", tt.waypoint); err != nil {
					t.Fatalf("the player asking through their connection: %v; want it started", err)
				}
				if err := ask(p.ID, "c1", tt.waypoint); !errors.Is(err, kernel.ErrTeleportBusy) {
					t.Errorf("a second press while the channel runs: %v; want ErrTeleportBusy", err)
				}
				untilDead(t, s, p.ID)
				if err := ask(p.ID, "c1", tt.waypoint); !errors.Is(err, kernel.ErrTeleportDead) {
					t.Errorf("a dead player: %v; want ErrTeleportDead", err)
				}
				if err := ask(p.ID, "c1", "nowhere"); !errors.Is(err, tt.unknown) {
					t.Errorf("a dead player at a waypoint nobody has: %v; want %v", err, tt.unknown)
				}
			})
		})
	}
}
