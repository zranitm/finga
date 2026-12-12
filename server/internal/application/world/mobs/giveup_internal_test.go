package mobs

import (
	"math/rand/v2"
	"testing"
	"time"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/kernel"
	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

// hurtSlime is a green slime at (20, 20) on an open meadow at half its HP, and a player 6 m north of it.
func hurtSlime(t *testing.T) (*Arena, *mob, Body) {
	t.Helper()
	data := gamedatatest.Shipped(t)
	g := sim.Geometry{
		SizeX:     40,
		SizeZ:     40,
		Terrain:   sim.NewTerrain(40, 2, 2, []float64{0, 0, 0, 0}, 0.7),
		Boxes:     []sim.Box{},
		Cylinders: []sim.Cylinder{},
	}
	grid := nav.New(g, data.Movement().Step)
	m := &gamedata.Map{
		ID:       "meadow",
		Kind:     gamedata.Region,
		Geometry: g,
		Grid:     func() *nav.Grid { return grid },
		Spawns: []gamedata.Spawn{
			{Mob: "green_slime", Max: 1, Respawn: 5 * time.Second, At: gamedata.Point{X: 20, Z: 20}, Radius: 0.01},
		},
	}
	a := NewArena(
		Deps{Map: m, Data: data, Roll: rand.New(rand.NewPCG(1, 3))},
		Tuning{TickInterval: 50 * time.Millisecond},
	)
	k := a.mobs[0]
	k.hp = k.def.HP / 2
	return a, k, Body{ID: kernel.NewCharacterID(), X: 20, Z: 14, Radius: 0.375, Height: 1.75}
}

// A mob that loses its target from sight gives up the same way: its target steps out of its sight (12 m off, inside its leash) and a second later it's at full HP, untouchable.
func TestAMobThatLostItsTargetFromSightGivesUpHealed(t *testing.T) {
	a, k, p := hurtSlime(t)
	a.Step(1, []Body{p}, nil)
	if k.homing || k.target != p.ID {
		t.Fatalf("homing %v, target %v; want it chasing", k.homing, k.target)
	}
	p.Z = 8 // 12 m off
	var gave uint64
	for n := uint64(2); n <= 60 && gave == 0; n++ {
		a.Step(n, []Body{p}, nil)
		if k.homing {
			gave = n
		}
	}
	if gave < 20 || gave > 2+20+3 || k.hp != k.def.HP {
		t.Fatalf(
			"it gave up at tick %d at %d of %d HP; want it a second after it lost them, tick 20 to 25, healed",
			gave,
			k.hp,
			k.def.HP,
		)
	}
}

// A chase that gets nowhere for 3 s, with the target in reach from where it could stand, gives up the same way: healed and untouchable.
func TestAStuckChaseGivesUpHealed(t *testing.T) {
	a, k, p := hurtSlime(t)
	a.Step(1, []Body{p}, nil)
	a.Step(2, []Body{p}, nil)
	if k.pathFor != p.ID {
		t.Fatal("it never set off after them")
	}
	k.movedAt = 0 // it has got nowhere since the start
	n := a.ticks(stuckFor) + 2
	a.Step(n, []Body{p}, nil)
	if !k.homing || k.hp != k.def.HP {
		t.Fatalf("homing %v at %d of %d HP; want a stuck chase given up, healed", k.homing, k.hp, k.def.HP)
	}
}

// A mob stuck on its way home beyond its leash is put home, not left to give up again where it stands: at full HP and evading, for ever. One stuck inside its leash wanders from where it is.
func TestAMobStuckBeyondItsLeashIsSnappedHome(t *testing.T) {
	for _, beyond := range []bool{true, false} {
		a, k, _ := hurtSlime(t)
		x := 20 + a.leash(k) + 3
		if !beyond {
			x = 20 + k.homeR + 0.5
		}
		k.x, k.homing, k.wentAt = x, true, 0
		a.tick = a.ticks(stuckFor) + 5
		if got := a.strayed(k); got != beyond {
			t.Fatalf("beyond %v: strayed %v, the setup is wrong", beyond, got)
		}
		a.goHome(k)
		atHome := nav.Distance(k.at(), k.home) <= k.homeR
		if k.homing || atHome != beyond {
			t.Fatalf(
				"beyond %v: homing %v, home %v; want it stopped, and home only if it was beyond its leash",
				beyond,
				k.homing,
				atHome,
			)
		}
	}
}
