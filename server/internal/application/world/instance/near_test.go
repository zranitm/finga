package instance_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
	"finga/pkg/transient"
)

func asyncErr(f func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	return done
}

// askNear asks the map whether the character is within reach of the NPC, as the role, and lets the tick answer.
func askNear(inst *instance.Instance, id kernel.CharacterID, conn, npc string, role model.NpcRole) error {
	done := asyncErr(func() error { return inst.Near(context.Background(), id, conn, npc, role) })
	tick(3)
	return <-done
}

// townRun is a town with a player beside the NPC.
func townRun(t *testing.T, npc string) (*instance.Instance, func(), model.Player) {
	t.Helper()
	data := worldtest.LoadData(t)
	inst, stop := worldtest.RunMap(
		t,
		data,
		worldtest.Town(data),
		nil,
		worldtest.Options{ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
	)
	p := besideNPC(t, data, "Ayla", npc)
	p.Level, p.Connection = 2, "c1"
	join(t, inst, p)
	return inst, stop, p
}

// The map judges the player each time: an NPC out of reach, on another map or none, and a connection that doesn't hold the character, all refuse.
func TestAnNPCIsNearOnlyWhenWithinReachOnThePlayersMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop, p := townRun(t, "willowbrook_shopkeeper")
		defer stop()
		for _, c := range []struct {
			name, conn, npc string
			want            error
		}{
			{"the shopkeeper beside them", "c1", "willowbrook_shopkeeper", nil},
			{"an NPC out of reach", "c1", "town_guide", kernel.ErrNpcOutOfReach},
			{"an NPC on another map", "c1", "palmwater_shopkeeper", kernel.ErrNpcOutOfReach},
			{"no such NPC", "c1", "nobody", kernel.ErrNpcOutOfReach},
			{"a connection that doesn't hold the character", "c2", "willowbrook_shopkeeper", transient.ErrUnavailable},
		} {
			if err := askNear(inst, p.ID, c.conn, c.npc, model.Shopkeeper); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		worldtest.Walk(inst, p.ID, 0, sim.Input{Right: true}, 10) // 2.5 m aside: out of reach
		if err := askNear(
			inst,
			p.ID,
			"c1",
			"willowbrook_shopkeeper",
			model.Shopkeeper,
		); !errors.Is(
			err,
			kernel.ErrNpcOutOfReach,
		) {
			t.Fatalf("walked out of reach: %v", err)
		}
	})
}

// A shopkeeper is no broker, a broker keeps no shop, and an NPC that keeps neither is neither, whatever is asked.
func TestAnNPCIsNearOnlyAsTheRoleItKeeps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, c := range []struct {
			npc  string
			role model.NpcRole
			want error
		}{
			{"willowbrook_shopkeeper", model.Shopkeeper, nil},
			{"willowbrook_shopkeeper", model.Broker, kernel.ErrNpcOutOfReach},
			{"willowbrook_broker", model.Broker, nil},
			{"willowbrook_broker", model.Shopkeeper, kernel.ErrNpcOutOfReach},
			{"town_guide", model.Shopkeeper, kernel.ErrNpcOutOfReach},
			{"town_guide", model.Broker, kernel.ErrNpcOutOfReach},
		} {
			inst, stop, p := townRun(t, c.npc)
			if err := askNear(inst, p.ID, "c1", c.npc, c.role); !errors.Is(err, c.want) {
				t.Fatalf("%s as role %d: %v, want %v", c.npc, c.role, err, c.want)
			}
			stop()
		}
	})
}

func TestADeadPlayerIsNearNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(
			t,
			data,
			arena(t, time.Hour),
			nil,
			worldtest.Options{Transfer: &transferRecorder{}, ItemCalls: runningPool(t)},
		)
		defer stop()
		tick(1)
		p := warriorAt(nextToSlime)
		p.HP, p.Connection = 1, "c1"
		untilDead(t, join(t, inst, p), p.ID)
		tick(1)
		if err := askNear(
			inst,
			p.ID,
			"c1",
			"willowbrook_shopkeeper",
			model.Shopkeeper,
		); !errors.Is(
			err,
			kernel.ErrCharacterDead,
		) {
			t.Fatalf("err = %v, want ErrCharacterDead", err)
		}
	})
}
