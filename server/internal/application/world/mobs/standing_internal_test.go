package mobs

import (
	"math/rand/v2"
	"testing"
	"time"

	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/kernel"
	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

// homing is King Slime awake and walking home from 12 m south of its spot, 3 m round (30, 30) on an open meadow, and a player.
func homing(t *testing.T) (*Arena, *mob, Body) {
	t.Helper()
	data := gamedatatest.Shipped(t)
	g := sim.Geometry{
		SizeX:     40,
		SizeZ:     40,
		Terrain:   sim.NewTerrain(40, 2, 2, []float64{0, 0, 0, 0}, 0.7),
		Cylinders: []sim.Cylinder{},
	}
	grid := nav.New(g, data.Movement().Step)
	m := &gamedata.Map{ID: "meadow", Kind: gamedata.Region, Geometry: g, Grid: func() *nav.Grid { return grid }}
	a := NewArena(
		Deps{Map: m, Data: data, Roll: rand.New(rand.NewPCG(1, 3))},
		Tuning{TickInterval: 50 * time.Millisecond},
	)
	def, _ := data.Mob("king_slime")
	a.SpawnBoss(def, gamedata.BossSpot{Mob: def.ID, At: gamedata.Point{X: 30, Z: 30}, Radius: 3})
	k := a.mobs[0]
	k.calm = false
	a.giveUp(k)
	k.x, k.z = 30, 18
	a.bodies.moved(k)
	return a, k, Body{ID: kernel.NewCharacterID(), Radius: 0.375, Height: 1.75}
}

// bit reports whether the arena's last tick landed a mob's attack on id.
func bit(a *Arena, id kernel.CharacterID) bool {
	for _, l := range a.Landings() {
		for _, h := range l.Hits {
			if h.Player == id {
				return true
			}
		}
	}
	return false
}

// A boss that gave up and is hit all the way home takes nothing: every blow shows Evade, none provokes it, and it gets there at full HP and calm, never fighting on past the provoke.
func TestABossHitAllTheWayHomeIsUntouchableAndCalmAtHome(t *testing.T) {
	a, k, p := homing(t)
	k.hp = k.def.HP / 2 // hurt before it gave up: giving up healed it
	a.giveUp(k)
	var tick uint64
	for ; tick < 2000 && nav.Distance(k.at(), k.home) > k.homeR; tick++ {
		p.X, p.Z = k.x, k.z-3 // following it, behind
		if tick%20 == 0 {
			blows := a.Strike(
				Strike{
					By:    p.ID,
					Shape: gamedata.Shape{Kind: gamedata.AreaShape, Radius: 30},
					Most:  1,
					Power: model.Attacker{Damage: gamedata.Physical, PhysicalAttack: 1},
					Aim:   model.Aim{X: p.X, Z: p.Z},
				},
			)
			if len(blows) != 1 || !blows[0].Damage.Evade || blows[0].Dealt != 0 {
				t.Fatalf("tick %d: blows %+v on its way home; want Evade, no damage", tick, blows)
			}
		}
		a.Step(tick+1, []Body{p}, nil)
	}
	if nav.Distance(k.at(), k.home) > k.homeR {
		t.Fatalf("the king at %v never got home", k.at())
	}
	for end := tick + 400; tick < end; tick++ {
		a.Step(tick+1, []Body{p}, nil)
		if bit(a, p.ID) && tick > a.ticks(a.data.MobRules().Provoke) {
			t.Fatal("the king bit a player beside it, provoked by blows it evaded")
		}
	}
	if !k.calm || k.hp != k.def.HP || k.homing {
		t.Fatalf("calm %v, HP %d of %d, homing %v; want it calm at home, at full HP", k.calm, k.hp, k.def.HP, k.homing)
	}
}

// A boss caught on its way home is put back at its spot, and calm there, never calm where it was caught.
func TestABossCaughtOnItsWayHomeIsPutBackAtItsSpot(t *testing.T) {
	a, k, p := homing(t)
	p.X, p.Z = 30, 27 // beside its spot
	tick := a.ticks(stuckFor) + 2
	a.Step(tick, []Body{p}, nil) // its walk home started on tick 0 and got nowhere since
	if k.at() != k.home || !k.calm || k.homing {
		t.Fatalf("the king at %v, calm %v, homing %v; want it at its spot %v, calm", k.at(), k.calm, k.homing, k.home)
	}
	for end := tick + 200; tick < end; tick++ {
		a.Step(tick+1, []Body{p}, nil)
		if bit(a, p.ID) {
			t.Fatal("the king put back at its spot bit a player beside it")
		}
	}
}
