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

// flight.md section 5: a flier out of combat who presses attack dives straight down in place of the class's attack, and on landing strikes the mobs within 3 m once, at twice the basic attack, as a basic attack's action.
func TestAnAttackPressedInFlightDivesAndStrikesOnLanding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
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
			t.Fatalf(
				"over the slime %+v with %d hits; want it high and out of sight, out of combat",
				viewAfter(t, s, id, seq),
				len(damages(s)),
			)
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
				hit = append(hit, d.Damage)
			}
		}
		own, _ := s.Own(id)
		st := own.State
		if !st.OnGround || st.Plunging || len(hit) != 1 || len(worldtest.Of[model.AttackUsed](s)) != 1 {
			t.Fatalf(
				"landed %+v with %d hits and %d attacks used; want one strike on the slime",
				st,
				len(hit),
				len(worldtest.Of[model.AttackUsed](s)),
			)
		}
	})
}

// A skill pressed in flight ends it from the input after the press: the body falls the rest of the way.
func TestASkillPressedInFlightEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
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
			t.Fatalf(
				"an input after the press %+v; want the wings folded in the air, the ground not reopening them",
				st,
			)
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
		data := worldtest.LoadData(t)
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
func plungeOver(
	t *testing.T,
	spawns ...gamedata.Spawn,
) (z float64, s *worldtest.Sink, id kernel.CharacterID, seq uint32, inst *instance.Instance) {
	t.Helper()
	data := worldtest.LoadData(t)
	m := worldtest.Gridded(
		t,
		&gamedata.Map{
			ID:          "arena",
			Kind:        gamedata.Region,
			Geometry:    worldtest.Flat(40),
			Spawns:      spawns,
			PlayerSpawn: gamedata.Point{X: arenaX, Z: spawnZ},
		},
	)
	inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{NewRoll: worldtest.Rolls(0.5)})
	t.Cleanup(stop)
	tick(1)
	s = join(t, inst, warriorAt(0.5))
	id = idOf(t, s)
	seq = flyUp(inst, id, 0)
	for viewAfter(t, s, id, seq).Y > 3.3 {
		seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
	}
	_ = inst.Attack(id, 0, model.EntityRef{})
	seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 2)
	tick(10)
	own, _ := s.Own(id)
	return own.State.Z, s, id, seq, inst
}

func slimeNorth(x, z float64) gamedata.Spawn {
	return gamedata.Spawn{Mob: "green_slime", Max: 1, Respawn: time.Hour, At: gamedata.Point{X: x, Z: z}, Radius: 0.01}
}

// landed is where plungeOver's dive comes down on the empty arena, which the same flight reaches again over any map.
const landed = 12.4517

// The strike's circle is 3 m round the landing spot and reaches a mob whose body touches it: a slime 3.2 m off is hit, one 3.9 m off (its radius 0.5, past 3.5, even after the step it takes toward the player) isn't.
func TestThePlungeStrikeReachesThreeMetresAndNoFurther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		z, s, id, _, _ := plungeOver(t, slimeNorth(arenaX+3.2, landed), slimeNorth(arenaX-3.9, landed))
		if math.Abs(z-landed) > 1e-3 {
			t.Fatalf("landed at %.4f; want %.4f as over the empty arena", z, landed)
		}
		var near, far uint64
		for _, m := range worldtest.Of[model.Snapshot](s)[0].Mobs { // as the join showed them: the slime hit dies, and goes from what the screen holds
			if m.X > arenaX {
				near = m.ID
			} else {
				far = m.ID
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
		_, s, _, _, _ := plungeOver(t, slimeNorth(arenaX, 38))
		if n := len(damages(s)); n != 0 {
			t.Fatalf("%d hits from a plunge onto nothing", n)
		}
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d attacks used; want the one strike", len(used))
		}
	})
}

// An attack decides what it is at the input after its press, on the body stepped to it: with the beat's input still waiting, the body flies there and the press dives, swinging nothing.
func TestAnAttackPressedWithTheBeatStillPendingDives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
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
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		rest := sim.Input{}
		seq := flyUp(inst, id, 0)
		for viewAfter(t, s, id, seq).Y > 0.15 { // one input from the ground
			seq = worldtest.Walk(inst, id, seq, rest, 1)
		}
		for k := uint32(1); k <= 3; k++ { // inputs that land it, none stepped yet
			_ = inst.Input(id, seq+k, rest, 0)
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		synctest.Wait()
		worldtest.Walk(inst, id, seq+3, rest, 6)
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d swings; want one basic attack, the press not lost to a dive that never came", len(used))
		}
		if dived(s, id) {
			t.Fatal("the body dived; want the press a basic attack")
		}
	})
}

// The strike is twice a basic attack on the same mob, with the rolls fixed (the attack stat times 2, so within a rounding of twice the damage), gives a basic attack's energy, and puts the diver in combat: the wings fold from then on.
func TestThePlungeStrikeIsTwiceABasicAttackWithEnergyAndCombat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s, id, seq, fly := plungeOver(t, slimeNorth(arenaX, landed))
		var dive []model.Damage
		for _, d := range damages(s) {
			if d.Source.Player == id && !d.Miss {
				dive = append(dive, d.Damage)
			}
		}
		if len(dive) != 1 {
			t.Fatalf("%d hits from the dive; want one", len(dive))
		}
		energy := 0
		for _, d := range s.Deltas() {
			if d.Energy != nil {
				energy = *d.Energy
			}
		}
		if energy != 2 {
			t.Fatalf("energy %d after the strike; want a basic attack's 2", energy)
		}
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(
			t,
			data,
			arena(t, time.Hour),
			nil,
			worldtest.Options{NewRoll: worldtest.Rolls(0.5)},
		)
		defer stop()
		tick(1)
		b := join(t, inst, warriorAt(slimeStands-1))
		bid := idOf(t, b)
		_ = inst.Attack(bid, 0, model.EntityRef{})
		tick(20)
		var plain []model.Damage
		for _, d := range damages(b) {
			if d.Source.Player == bid && !d.Miss {
				plain = append(plain, d.Damage)
			}
		}
		if len(plain) == 0 || plain[0].Amount == 0 {
			t.Fatalf("no basic attack to measure: %+v", plain)
		}
		if got, want := dive[0].Amount, 2*plain[0].Amount; got < want-1 || got > want+1 {
			t.Fatalf("the strike did %d, a basic attack %d; want twice, within a rounding", got, plain[0].Amount)
		}
		hop, rest := sim.Input{Jump: true}, sim.Input{}
		for range 2 {
			seq = worldtest.Walk(fly, id, seq, hop, 1)
			seq = worldtest.Walk(fly, id, seq, rest, 2)
		}
		if own, _ := s.Own(id); own.State.Beats != 0 || own.State.Flying {
			t.Fatalf("state %+v; want no wings once the strike put them in combat", own.State)
		}
	})
}

// A plain jump's attack, with no beat pressed, is a basic attack: the wings never opened.
func TestAnAttackInAPlainJumpIsABasicAttack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		seq := worldtest.Walk(inst, id, 0, sim.Input{Jump: true}, 1)
		_ = inst.Attack(id, 0, model.EntityRef{})
		worldtest.Walk(inst, id, seq, sim.Input{}, 2)
		tick(12)
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 || dived(s, id) {
			t.Fatalf("%d swings, dived %v; want one basic attack and no dive", len(used), dived(s, id))
		}
	})
}

// A hit folds a flier: the mob's blow puts them in combat, and the next input steps them with no wings.
func TestAHitFoldsAFlier(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, 0), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(slimeStands-1.5)) // in the slime's sight, so it comes for them
		id := idOf(t, s)
		hop, rest := sim.Input{Jump: true}, sim.Input{}
		seq := worldtest.Walk(inst, id, 0, hop, 1)
		seq = worldtest.Walk(inst, id, seq, rest, 2)
		seq = worldtest.Walk(inst, id, seq, hop, 1)
		if st := viewAfter(t, s, id, seq); !st.Flying {
			t.Fatalf("after a jump and a press %+v; want flying", st)
		}
		mobHitsOn(t, s, id, 1)
		worldtest.Walk(inst, id, seq, rest, 3)
		if own, _ := s.Own(id); own.State.Flying {
			t.Fatalf("state %+v after a hit; want the wings folded", own.State)
		}
	})
}

// A match never flies, whatever the data says: a fighter's second press of jump in the air does nothing.
func TestAMatchNeverFlies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, ayla, _, as, _, stop := twoFighters(t, data, &worldtest.Results{})
		defer stop()
		hop, rest := sim.Input{Jump: true}, sim.Input{}
		seq := worldtest.Walk(inst, ayla.ID, 0, hop, 1)
		seq = worldtest.Walk(inst, ayla.ID, seq, rest, 2)
		worldtest.Walk(inst, ayla.ID, seq, hop, 1)
		if own, _ := as.Own(ayla.ID); own.State.Flying || own.State.Beats != 0 {
			t.Fatalf("state %+v; want no wings in a match", own.State)
		}
	})
}

// An attack pressed with inputs waiting, the last the client sends, is not lost: with no input to carry it, the body as it stands answers it.
func TestAnAttackPressedWithInputsWaitingSwingsThoughNoneFollow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop := worldtest.RunMap(t, worldtest.LoadData(t), arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(spawnZ))
		id := idOf(t, s)
		_ = inst.Input(id, 1, sim.Input{Up: true}, 0)
		_ = inst.Input(id, 2, sim.Input{Up: true}, 0)
		_ = inst.Attack(id, 0, model.EntityRef{})
		tick(10)
		if used := worldtest.Of[model.AttackUsed](s); len(used) != 1 {
			t.Fatalf("%d swings; want the press answered once the inputs ran out", len(used))
		}
	})
}

// A mob a plunge kills is sent as removed: the plunge lands before the arena's step, and its removal must not be wiped by it, or every client that saw the mob keeps it and a later join holds a mob that is gone.
func TestAMobAPlungeKillsIsRemovedFromEveryScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s, id, _, inst := plungeOver(t, slimeNorth(arenaX, landed))
		tick(5)
		var kills int
		for _, e := range s.All() {
			if g, ok := e.(model.ExpGained); ok && g.Amount > 0 {
				kills++
			}
		}
		var dive []model.Damage
		for _, d := range damages(s) {
			if d.Source.Player == id && !d.Miss {
				dive = append(dive, d.Damage)
			}
		}
		held := mobsIn(s)
		fresh := join(t, inst, warriorAt(0.5))
		tick(2)
		if kills == 0 || len(dive) == 0 {
			t.Fatalf("the dive hit %+v and gave exp %d times, want it to kill the slime", dive, kills)
		}
		if len(held) != len(mobsIn(fresh)) {
			t.Fatalf(
				"the plunge killed the slime (exp %d) but the holder still holds %d mobs and a fresh join %d",
				kills,
				len(held),
				len(mobsIn(fresh)),
			)
		}
	})
}

// On a map cut into cells a mob a plunge killed leaves its cell, and a later join near it is sent no mob that is gone.
func TestAMobAPlungeKillsIsNotSentToALaterJoinOnACutMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		m := worldtest.Gridded(
			t,
			&gamedata.Map{
				ID:          "arena",
				Kind:        gamedata.Region,
				Geometry:    worldtest.Flat(256),
				Spawns:      []gamedata.Spawn{slimeNorth(arenaX, landed)},
				PlayerSpawn: gamedata.Point{X: arenaX, Z: spawnZ},
			},
		)
		inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{NewRoll: worldtest.Rolls(0.5)})
		defer stop()
		tick(1)
		s := join(t, inst, warriorAt(0.5))
		id := idOf(t, s)
		seq := flyUp(inst, id, 0)
		for viewAfter(t, s, id, seq).Y > 3.3 {
			seq = worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 1)
		}
		_ = inst.Attack(id, 0, model.EntityRef{})
		worldtest.Walk(inst, id, seq, sim.Input{Up: true}, 2)
		tick(10)
		kills := 0
		for _, e := range s.All() {
			if g, ok := e.(model.ExpGained); ok && g.Amount > 0 {
				kills++
			}
		}
		fresh := join(t, inst, warriorAt(5))
		snaps := worldtest.Of[model.Snapshot](fresh)
		if kills == 0 {
			t.Fatal("the dive killed nothing")
		}
		for _, v := range snaps[0].Mobs {
			if v.ID == 0 {
				t.Fatalf("the fresh join was sent a zero mob view %+v", v)
			}
		}
	})
}
