package instance_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/sim"
)

// climbs is the movement data with a climb block and flight's, which the shipped data has none of until the maps are proven (climbing.md section 5).
func climbs(t *testing.T) map[string]func(string) string {
	t.Helper()
	return map[string]func(string) string{"movement.yaml": func(s string) string {
		return s + "climb: {grab: 0.3, speed: 2, above: 2.2, mantle: 0.4}\nflight: {beats: 3, beat: 9.9, ceiling: 5.5, sink: 2, open: 4, plunge: 25}\n"
	}}
}

// rock is the arena with a climbable box 4 m tall whose south face is at z 5, out of the slime's sight; under, if set, makes it a place below.
func rock(t *testing.T, under string) *gamedata.Map {
	t.Helper()
	m := arena(t, time.Hour)
	m.Under = under
	m.Geometry.Boxes = append(m.Geometry.Boxes, sim.Box{X: arenaX, Z: 6, HalfW: 2, HalfD: 1, UX: 1, Top: 4, Climb: true})
	return worldtest.Gridded(t, m)
}

// climbing.md section 6: a player who pushes into a climbable surface grabs on after 0.3 s and climbs it, and the world tells it as the player's own state.
func TestAPlayerWalkingIntoARockGrabsOnAndClimbs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, climbs(t))
		inst, stop := worldtest.RunMap(t, data, rock(t, ""), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		seq := worldtest.Walk(inst, id, 0, sim.Input{Up: true}, 40) // 2 s: to the face, 0.3 s of pushing, then up
		st := viewAfter(t, s, id, seq)
		if st.Climb.Kind != 1 || st.Y < 1 || st.OnGround {
			t.Fatalf("after 2 s pushing north %+v; want it on the rock's wall, climbing", st)
		}
	})
}

// An attack or a skill pressed lets go of a climb, from the input after the press, and the attack swings as a basic attack.
func TestAnAttackOrASkillPressedLetsGoOfAClimb(t *testing.T) {
	for _, press := range []string{"attack", "skill"} {
		t.Run(press, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := worldtest.LoadDataWith(t, climbs(t))
				inst, stop := worldtest.RunMap(t, data, rock(t, ""), nil, worldtest.Options{})
				defer stop()
				tick(1)
				s := join(t, inst, caster(spawnZ))
				id := idOf(t, s)
				seq := worldtest.Walk(inst, id, 0, sim.Input{Up: true}, 40)
				if viewAfter(t, s, id, seq).Climb.Kind == 0 {
					t.Fatal("not on the wall before the press")
				}
				if press == "attack" {
					_ = inst.Attack(id, 0, model.EntityRef{})
				} else {
					_ = useDuring(inst, id, "strike", seq)
				}
				synctest.Wait()
				seq = worldtest.Walk(inst, id, seq, sim.Input{}, 1)
				if st := viewAfter(t, s, id, seq); st.Climb.Kind != 0 {
					t.Fatalf("an input after the %s press %+v; want it let go", press, st)
				}
				if press == "attack" {
					worldtest.Walk(inst, id, seq, sim.Input{}, 10)
					if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
						t.Fatalf("%d attacks used; want the one basic attack", len(used))
					}
				}
			})
		})
	}
}

// A place below never climbs, whatever the data says.
func TestAPlaceBelowHasNoClimbing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, climbs(t))
		inst, stop := worldtest.RunMap(t, data, rock(t, "above"), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		seq := worldtest.Walk(inst, id, 0, sim.Input{Up: true}, 40)
		if st := viewAfter(t, s, id, seq); st.Climb.Kind != 0 || st.Y != 0 {
			t.Fatalf("after 2 s pushing north %+v; want it at the rock's foot, not climbing", st)
		}
	})
}

// flight.md section 2: the dive is the action. A skill or an attack pressed in it is refused, and the strike lands alone.
func TestAPressInADiveIsRefusedAndTheStrikeLandsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, climbs(t))
		m := worldtest.Gridded(t, &gamedata.Map{ID: "arena", Kind: gamedata.Region, Geometry: worldtest.Flat(40), Spawns: []gamedata.Spawn{slimeNorth(arenaX, 38)}, PlayerSpawn: gamedata.Point{X: arenaX, Z: spawnZ}})
		inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{NewRoll: worldtest.Rolls(0.5)})
		defer stop()
		tick(1)
		s := join(t, inst, caster(0.5))
		id := idOf(t, s)
		seq := flyUp(inst, id, 0)
		for viewAfter(t, s, id, seq).Y > 3.3 {
			seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
		if st := viewAfter(t, s, id, seq); !st.Plunging {
			t.Fatalf("after the press %+v; want it diving", st)
		}
		skill := useDuring(inst, id, "strike", seq)
		_ = inst.Attack(id, 0, model.EntityRef{}) // and an attack, in the dive
		tick(1)
		if err := <-skill; !errors.Is(err, model.ErrCantAct) {
			t.Fatalf("a skill pressed in the dive: %v; want it refused", err)
		}
		tick(10)
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d attacks used; want the strike alone", len(used))
		}
		if used := worldtest.Of[model.SkillUsed](s); len(used) != 0 {
			t.Fatalf("%d skills used; want none in the dive", len(used))
		}
	})
}

// A skill is judged for the dive on the body as the input it was pressed during leaves it, as the client judges it: pressed during the input that lands the dive, it goes ahead, sent before the world has stepped that input; pressed during one the dive is still under way after, it is refused.
func TestASkillPressedAsTheDiveLandsGoesAhead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, climbs(t))
		m := worldtest.Gridded(t, &gamedata.Map{ID: "arena", Kind: gamedata.Region, Geometry: worldtest.Flat(40), Spawns: []gamedata.Spawn{slimeNorth(arenaX, 38)}, PlayerSpawn: gamedata.Point{X: arenaX, Z: spawnZ}})
		inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{NewRoll: worldtest.Rolls(0.5)})
		defer stop()
		tick(1)
		s := join(t, inst, caster(0.5))
		id := idOf(t, s)
		seq := flyUp(inst, id, 0)
		for viewAfter(t, s, id, seq).Y > 3.3 {
			seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
		if st := viewAfter(t, s, id, seq); !st.Plunging {
			t.Fatalf("after the press %+v; want it diving", st)
		}
		// two inputs more bring it down; the skill is pressed during the second, all sent before the world steps them
		_ = inst.Input(id, seq+1, sim.Input{}, 0)
		_ = inst.Input(id, seq+2, sim.Input{}, 0)
		skill := useDuring(inst, id, "strike", seq+2)
		synctest.Wait()
		tick(4)
		if err := <-skill; err != nil {
			t.Fatalf("a skill pressed during the input that lands the dive: %v; want it to go ahead", err)
		}
	})
}
