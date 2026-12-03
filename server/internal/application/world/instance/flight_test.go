package instance_test

import (
	"testing"
	"testing/synctest"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/sim"
)

// wings is the movement data with a flight block, which the shipped data has none of until the climbing maps are proven (flight.md section 4).
func wings(t *testing.T) func(string) string {
	t.Helper()
	return func(s string) string {
		return s + "flight: {beats: 3, beat: 9.9, ceiling: 5.5, sink: 2, open: 4, plunge: 25}\n"
	}
}

// flight.md section 5: a flier out of combat who presses attack dives straight down in place of the class's attack, and on landing strikes the mobs within 3 m once, at twice the basic attack, as a basic attack's action.
func TestAnAttackPressedInFlightDivesAndStrikesOnLanding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(slimeZ-9)) // out of the slime's sight
		id := idOf(t, s)
		up, hop := sim.Input{Up: true}, sim.Input{Up: true, Jump: true}
		seq := uint32(0)
		for range 4 {
			seq = worldtest.Walk(inst, id, seq, hop, 1)
			seq = worldtest.Walk(inst, id, seq, up, 2)
		}
		if st := viewAfter(t, s, id, seq); !st.Flying || st.Beats != 3 {
			t.Fatalf("after a jump and three presses %+v; want flying with three beats", st)
		}
		for viewAfter(t, s, id, seq).Z < slimeStands-2.5 {
			seq = worldtest.Walk(inst, id, seq, up, 1)
		}
		if len(damages(s)) != 0 || viewAfter(t, s, id, seq).Y < 3 {
			t.Fatalf("over the slime %+v with %d hits; want it high and out of sight, out of combat", viewAfter(t, s, id, seq), len(damages(s)))
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		seq = worldtest.Walk(inst, id, seq, sim.Input{}, 1)
		if st := viewAfter(t, s, id, seq); !st.Plunging || st.Flying || st.VY > -20 {
			t.Fatalf("after the press %+v; want it diving at 25 m/s", st)
		}
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 0 {
			t.Fatalf("%d attacks used in the dive; want the strike at the landing", len(used))
		}
		tick(10)
		var hit []model.Damage
		for _, d := range damages(s) {
			if d.Source.Player == id && !d.Miss {
				hit = append(hit, d)
			}
		}
		own, _ := s.Own(id)
		st := own.State
		if !st.OnGround || st.Plunging || len(hit) != 1 || len(worldtest.Of[model.AttackUsed](s)) != 1 {
			t.Fatalf("landed %+v with %d hits and %d attacks used; want one strike on the slime", st, len(hit), len(worldtest.Of[model.AttackUsed](s)))
		}
	})
}

// A skill pressed in flight ends it from the input after the press: the body falls the rest of the way.
func TestASkillPressedInFlightEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		hop, up := sim.Input{Jump: true}, sim.Input{}
		seq := uint32(0)
		for range 2 {
			seq = worldtest.Walk(inst, id, seq, hop, 1)
			seq = worldtest.Walk(inst, id, seq, up, 2)
		}
		if st := viewAfter(t, s, id, seq); !st.Flying {
			t.Fatalf("after a jump and a press %+v; want flying", st)
		}
		_ = useDuring(inst, id, "strike", seq) // pressed after this input, refused or not
		synctest.Wait()                        // the press reaches the map before the next input
		seq = worldtest.Walk(inst, id, seq, up, 1)
		if st := viewAfter(t, s, id, seq); st.Flying || st.Jumped || st.OnGround {
			t.Fatalf("an input after the press %+v; want the wings folded in the air, the ground not reopening them", st)
		}
		worldtest.Walk(inst, id, seq, up, 40)
		if own, _ := s.Own(id); !own.State.OnGround {
			t.Fatalf("2 s on %+v; want it down", own.State)
		}
	})
}

// A place below has no wings, in spite of the data: a jump pressed again in the air does nothing there.
func TestAPlaceBelowHasNoWings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
		m := arena(t, 0)
		m.Under = "above"
		inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		hop, rest := sim.Input{Jump: true}, sim.Input{}
		seq := uint32(0)
		for range 3 {
			seq = worldtest.Walk(inst, id, seq, hop, 1)
			seq = worldtest.Walk(inst, id, seq, rest, 2)
		}
		if st := viewAfter(t, s, id, seq); st.Flying || st.Beats != 0 || st.Ceiling != 0 {
			t.Fatalf("after a jump and two presses %+v; want no wings", st)
		}
	})
}
