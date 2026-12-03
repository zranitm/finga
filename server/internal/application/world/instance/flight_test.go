package instance_test

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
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

// flyUp is a jump and three presses walking north, each a tick after the last's release: the player flies, three beats spent.
func flyUp(inst *instance.Instance, id kernel.CharacterID, seq uint32) uint32 {
	hop, rest := sim.Input{Jump: true, Up: true}, sim.Input{Up: true}
	for range 4 {
		seq = worldtest.Walk(inst, id, seq, hop, 1)
		seq = worldtest.Walk(inst, id, seq, rest, 2)
	}
	return seq
}

// plungeOver flies a warrior north from z 0 over a map holding spawns, presses attack at the first input at 3.3 m or lower, and lets the dive land: where it did, and the sink's events.
func plungeOver(t *testing.T, spawns ...gamedata.Spawn) (z float64, s *worldtest.Sink, id kernel.CharacterID, sentAt uint32) {
	t.Helper()
	data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
	m := worldtest.Gridded(t, &gamedata.Map{ID: "arena", Kind: gamedata.Region, Geometry: worldtest.Flat(40), Spawns: spawns, PlayerSpawn: gamedata.Point{X: arenaX, Z: spawnZ}})
	inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{})
	t.Cleanup(stop)
	tick(1)
	s = join(t, inst, warriorAt(0.5))
	id = idOf(t, s)
	seq := flyUp(inst, id, 0)
	for viewAfter(t, s, id, seq).Y > 3.3 {
		seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
	}
	_ = inst.Attack(id, 0, model.EntityRef{})
	seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 2)
	tick(10)
	own, _ := s.Own(id)
	return own.State.Z, s, id, seq
}

func slimeNorth(x, z float64) gamedata.Spawn {
	return gamedata.Spawn{Mob: "green_slime", Max: 1, Respawn: time.Hour, At: gamedata.Point{X: x, Z: z}, Radius: 0.01}
}

// landed is where plungeOver's dive comes down on the empty arena, which the same flight reaches again over any map.
const landed = 12.4517

// The strike's circle is 3 m round the landing spot and reaches a mob whose body touches it: a slime 3.2 m off is hit, one 3.9 m off (its radius 0.5, past 3.5, even after the step it takes toward the player) isn't.
func TestThePlungeStrikeReachesThreeMetresAndNoFurther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		z, s, id, _ := plungeOver(t, slimeNorth(arenaX+3.2, landed), slimeNorth(arenaX-3.9, landed))
		if math.Abs(z-landed) > 1e-3 {
			t.Fatalf("landed at %.4f; want %.4f as over the empty arena", z, landed)
		}
		var near, far uint64
		for mid, m := range mobsIn(s) {
			if m.X > arenaX {
				near = mid
			} else {
				far = mid
			}
		}
		hit := map[uint64]bool{}
		for _, d := range damages(s) {
			if d.Source.Player == id {
				hit[d.Target.Mob] = true
			}
		}
		if !hit[near] || hit[far] {
			t.Fatalf("hits %v; want the slime 3.2 m off (%d) and not the one 3.9 m off (%d)", hit, near, far)
		}
	})
}

// A plunge onto nothing just lands: one swing, no Damage, and no combat after, so the wings beat again.
func TestAPlungeOntoNothingStartsNoFight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s, id, seq := plungeOver(t, slimeNorth(arenaX, 38))
		if n := len(damages(s)); n != 0 {
			t.Fatalf("%d hits from a plunge onto nothing", n)
		}
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d attacks used; want the one strike", len(used))
		}
		_ = seq
		_ = id
	})
}

// An attack decides what it is at the input after its press, on the body stepped to it: with the beat's input still waiting, the body flies there and the press dives, swinging nothing.
func TestAnAttackPressedWithTheBeatStillPendingDives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		hop, rest := sim.Input{Jump: true}, sim.Input{}
		seq := worldtest.Walk(inst, id, 0, hop, 1)
		seq = worldtest.Walk(inst, id, seq, rest, 2)
		_ = inst.Input(id, seq+1, hop, 0) // the beat, not yet stepped
		_ = inst.Attack(id, 0, model.EntityRef{})
		synctest.Wait()
		worldtest.Walk(inst, id, seq+1, rest, 12)
		if !dived(s, id) {
			t.Fatal("the body never dived; want the press a plunge")
		}
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d attacks used; want the strike alone, no basic attack beside the dive", len(used))
		}
	})
}

// dived is whether any view of the player shows a plunge under way.
func dived(s *worldtest.Sink, id kernel.CharacterID) bool {
	for _, d := range s.Deltas() {
		for _, p := range d.Players {
			if p.ID == id && p.State.Plunging {
				return true
			}
		}
	}
	return false
}

// With the landing's input still waiting, the body has landed by the press's input, so the attack is a basic attack, swung once.
func TestAnAttackPressedWithTheLandingStillPendingSwings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"movement.yaml": wings(t)})
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		rest := sim.Input{}
		seq := flyUp(inst, id, 0)
		for viewAfter(t, s, id, seq).Y > 0.3 {
			seq = worldtest.Walk(inst, id, seq, rest, 1)
		}
		for k := uint32(1); k <= 4; k++ { // inputs that land it, none stepped yet
			_ = inst.Input(id, seq+k, rest, 0)
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		synctest.Wait()
		worldtest.Walk(inst, id, seq+4, rest, 6)
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d swings; want one basic attack, the press not lost to a dive that never came", len(used))
		}
		if dived(s, id) {
			t.Fatal("the body dived; want the press a basic attack")
		}
	})
}
