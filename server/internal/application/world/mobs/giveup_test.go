package mobs_test

import (
	"testing"

	"finga/internal/application/world/mobs"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/sim"
)

// boulder is open ground with a round rock of radius r at (20, 16), top m high.
func boulder(top, r float64) sim.Geometry {
	g := open()
	g.Cylinders = []sim.Cylinder{{X: 20, Z: 16, Radius: r, Top: top}}
	return g
}

// onTop is a player standing on the boulder, their feet at its top.
func onTop(top float64) mobs.Body {
	p := player(20, 16)
	p.Y = top
	return p
}

// hitBy is a blow from p on the mob at (x, z), too weak to kill a slime or a king, that lands at a roll of 0.5.
func hitBy(p mobs.Body, x, z float64) mobs.Strike {
	return mobs.Strike{
		By:    p.ID,
		Shape: gamedata.Shape{Kind: gamedata.AreaShape, Radius: 0.5},
		Most:  1,
		Power: model.Attacker{Damage: gamedata.Physical, PhysicalAttack: 1, Accuracy: 100},
		Aim:   model.Aim{X: x, Z: z},
	}
}

// gaveUp steps a from tick 1 with players until a mob is evading, and returns that tick, the tick it last moved before, and its view then; 0 for no give-up within limit ticks.
func gaveUp(t *testing.T, a *mobs.Arena, limit uint64, players ...mobs.Body) (at, stoppedAt uint64, v model.MobView) {
	t.Helper()
	last := a.Views()[0]
	for n := uint64(1); n <= limit; n++ {
		a.Step(n, players, nil)
		v = a.Views()[0]
		if v.Evading {
			return n, stoppedAt, v
		}
		if v.X != last.X || v.Z != last.Z {
			stoppedAt = n
		}
		last = v
	}
	return 0, 0, v
}

// A slime hit by a player on a 2.31 m boulder, which its hop doesn't reach, stands at its spot beside them; 3 s after it stops it gives up, at full HP on that tick, and walks home untouchable until it's there.
func TestAMobGivesUpOnAPlayerItCannotReachAndHealsAtOnce(t *testing.T) {
	a := newArena(t, meadow(t, boulder(2.31, 1.5), spawn("green_slime", 1, 20, 22, 0.01)), worldtest.FixedRoll{V: 0.5})
	p := onTop(2.31)
	hit, ok := one(t, a.Strike(hitBy(p, 20, 22)))
	if !ok || hit.Dealt == 0 || a.Views()[0].HP == a.Views()[0].MaxHP {
		t.Fatalf("blow %+v on %+v; want a hit that hurt it", hit, a.Views()[0])
	}
	at, stopped, v := gaveUp(t, a, 600, p)
	if at == 0 {
		t.Fatalf("the slime never gave up: %+v", a.Views()[0])
	}
	if at-stopped < 60 || at-stopped > 62 {
		t.Fatalf("it gave up at tick %d, %d after it stopped at %d; want 3 s (60 ticks) after", at, at-stopped, stopped)
	}
	if v.HP != v.MaxHP {
		t.Fatalf("it gave up at HP %d of %d; want full on that tick", v.HP, v.MaxHP)
	}
	evaded, _ := one(t, a.Strike(hitBy(p, v.X, v.Z)))
	if !evaded.Damage.Evade || evaded.Dealt != 0 || evaded.Damage.Amount != 0 || a.Views()[0].HP != v.MaxHP {
		t.Fatalf("blow %+v on its way home; want Evade, no damage", evaded)
	}
	a.Step(at+1, []mobs.Body{p}, nil)
	if w := a.Views()[0]; !w.Evading || distance(w, 20, 22) >= distance(v, 20, 22) {
		t.Fatalf("slime %+v after the Evade; want it still walking home from %+v, unprovoked", w, v)
	}
	home := uint64(0)
	for n := at + 2; n <= at+400 && home == 0; n++ {
		a.Step(n, []mobs.Body{p}, nil)
		if !a.Views()[0].Evading {
			home = n
		}
	}
	if home == 0 {
		t.Fatalf("the slime never got home: %+v", a.Views()[0])
	}
	if w := a.Views()[0]; distance(w, 20, 22) > 0.5+0.01 {
		t.Fatalf("slime %+v untouchable no more but away from its circle", w)
	}
	if again, ok := one(
		t,
		a.Strike(hitBy(p, a.Views()[0].X, a.Views()[0].Z)),
	); !ok || again.Damage.Evade ||
		again.Dealt == 0 {
		t.Fatalf("blow %+v once it's home; want it to hurt", again)
	}
}

// With another player in its sight whom it reaches, it turns to them rather than gives up, and keeps its HP as it is.
func TestAMobTurnsToAPlayerItReachesInsteadOfGivingUp(t *testing.T) {
	a := newArena(t, meadow(t, boulder(2.31, 1.5), spawn("green_slime", 1, 20, 22, 0.01)), worldtest.FixedRoll{V: 0.5})
	high, low := onTop(2.31), player(25, 25)
	a.Strike(hitBy(low, 20, 22))
	a.Strike(hitBy(high, 20, 22)) // the last blow's player is its provoker
	hurt := a.Views()[0].HP
	bit := false
	for n := uint64(1); n <= 600; n++ {
		a.Step(n, []mobs.Body{high, low}, nil)
		if v := a.Views()[0]; v.Evading || v.HP != hurt {
			t.Fatalf("tick %d: slime %+v; want it to turn to the player it reaches, at the HP %d it had", n, v, hurt)
		}
		bit = bit || bitten(a, low.ID)
	}
	if !bit {
		t.Fatalf("the slime never bit the player on the ground: %+v", a.Views()[0])
	}
}

// A player on a 1.13 m rock 1.2 m across is in its hop's reach, so it stays and fights.
func TestAMobStaysOnAPlayerOnALowRock(t *testing.T) {
	a := newArena(t, meadow(t, boulder(1.13, 0.6), spawn("green_slime", 1, 20, 22, 0.01)), worldtest.FixedRoll{V: 0.5})
	p := onTop(1.13)
	a.Strike(hitBy(p, 20, 22))
	bit := false
	for n := uint64(1); n <= 400; n++ {
		a.Step(n, []mobs.Body{p}, nil)
		if v := a.Views()[0]; v.Evading {
			t.Fatalf("tick %d: slime %+v gave up on a player on a rock it reaches", n, v)
		}
		bit = bit || bitten(a, p.ID)
	}
	if !bit {
		t.Fatalf("the slime never hopped at the player on the rock: %+v", a.Views()[0])
	}
}

// A field boss gives up the same way, at full HP: its spot beside a platform 16 m wide, which no ring about the player on it leaves.
func TestAFieldBossGivesUpTheSameWay(t *testing.T) {
	platform := sim.Box{X: 20, Z: 12, HalfW: 8, HalfD: 8, UX: 1, Top: 2.9}
	a := newArena(t, meadow(t, open(platform)), worldtest.FixedRoll{V: 0.5})
	def, _ := king(t)
	a.SpawnBoss(def, gamedata.BossSpot{Mob: def.ID, At: gamedata.Point{X: 20, Z: 22}, Radius: 0.01})
	p := player(20, 12)
	p.Y = 2.9
	if hit, ok := one(t, a.Strike(hitBy(p, 20, 22))); !ok || hit.Damage.Miss {
		t.Fatalf("blow %+v; want it to wake the king", hit)
	}
	at, _, v := gaveUp(t, a, 400, p)
	if at == 0 || v.HP != v.MaxHP {
		t.Fatalf("king %+v after %d ticks; want it given up at full HP", v, at)
	}
}

// ground40 is flat ground 40 m square, cell 1 m, whose heights are h(x, z); deep marks the samples under water too deep to wade.
func ground40(h func(x, z float64) float64, deep func(x, z float64) bool) sim.Geometry {
	const n = 41
	heights := make([]float64, 0, n*n)
	var barrier []bool
	for iz := range n {
		for ix := range n {
			heights = append(heights, h(float64(ix), float64(iz)))
			barrier = append(barrier, deep != nil && deep(float64(ix), float64(iz)))
		}
	}
	t := sim.NewTerrain(1, n, n, heights, 0.7)
	if deep != nil {
		t.Barrier = barrier
	}
	return sim.Geometry{SizeX: 40, SizeZ: 40, Terrain: t, Boxes: []sim.Box{}, Cylinders: []sim.Cylinder{}}
}

// A player on a terrace's top within the slime's leash, which no road leads up to, is out of its reach as a rock too high for its hop is: it gives up, healed, not the stuck give-up that leaves it hurt to be provoked again.
func TestAMobGivesUpOnAPlayerOnATerraceItCannotWalkUp(t *testing.T) {
	terrace := ground40(func(x, z float64) float64 {
		if x >= 14 && x <= 26 && z >= 8 && z <= 20 {
			return 2
		}
		return 0
	}, nil)
	a := newArena(t, meadow(t, terrace, spawn("green_slime", 1, 20, 24, 0.01)), worldtest.FixedRoll{V: 0.5})
	p := player(20, 14)
	p.Y = 2
	if _, ok := one(t, a.Strike(hitBy(p, 20, 24))); !ok {
		t.Fatal("the blow reached nothing")
	}
	at, _, v := gaveUp(t, a, 400, p)
	if at == 0 || v.HP != v.MaxHP {
		t.Fatalf("slime %+v after %d ticks; want it given up at full HP", v, at)
	}
}

// A player across deep water within the leash is out of reach too: no spot by them is one the slime walks to.
func TestAMobGivesUpOnAPlayerAcrossDeepWater(t *testing.T) {
	river := ground40(func(x, _ float64) float64 {
		if x >= 10 && x <= 14 {
			return -1.5
		}
		return 0
	}, func(x, _ float64) bool { return x >= 10 && x <= 14 })
	a := newArena(t, meadow(t, river, spawn("green_slime", 1, 5, 20, 0.01)), worldtest.FixedRoll{V: 0.5})
	p := player(18, 20)
	if _, ok := one(t, a.Strike(hitBy(p, 5, 20))); !ok {
		t.Fatal("the blow reached nothing")
	}
	at, _, v := gaveUp(t, a, 400, p)
	if at == 0 || v.HP != v.MaxHP {
		t.Fatalf("slime %+v after %d ticks; want it given up at full HP", v, at)
	}
}

// atFullHPAndUntouchable is whether v walks home healed: its HP full and the Evading mark up.
func atFullHPAndUntouchable(v model.MobView) bool { return v.HP == v.MaxHP && v.Evading }

// Every give-up heals: one past its leash, as a player kites it out, leaves it at full HP at once, untouchable on the way home (a blow shows Evade, gives no damage), and awake and hurtable once it's there.
func TestAMobKitedPastItsLeashGivesUpHealedAndUntouchable(t *testing.T) {
	a := alone(t, "green_slime")
	home := a.Views()[0]
	p := player(20, 39) // 19 m from its circle, past its leash of 16
	hit, ok := one(t, a.Strike(hitBy(p, home.X, home.Z)))
	if !ok || hit.Dealt == 0 || a.Views()[0].HP == a.Views()[0].MaxHP {
		t.Fatalf("blow %+v; want a hit that hurt it", hit)
	}
	var v model.MobView
	for n := uint64(1); n <= 10 && !v.Evading; n++ { // the blow's flinch holds it a few ticks first
		a.Step(n, []mobs.Body{p}, nil)
		v = a.Views()[0]
	}
	if !atFullHPAndUntouchable(v) {
		t.Fatalf("slime %+v after the kite; want it at full HP, untouchable", v)
	}
	evaded, _ := one(t, a.Strike(hitBy(p, v.X, v.Z)))
	if !evaded.Damage.Evade || evaded.Dealt != 0 || a.Views()[0].HP != v.MaxHP {
		t.Fatalf("blow %+v on its way home; want Evade, no damage", evaded)
	}
	for n := uint64(12); n < 300 && a.Views()[0].Evading; n++ {
		a.Step(n, []mobs.Body{p}, nil)
		if bitten(a, p.ID) {
			t.Fatalf("tick %d: the slime that gave up bit a player", n)
		}
	}
	if v := a.Views()[0]; v.Evading || v.HP != v.MaxHP {
		t.Fatalf("slime %+v after getting home; want it hurtable at full HP", v)
	}
	if again, _ := one(t, a.Strike(hitBy(p, a.Views()[0].X, a.Views()[0].Z))); again.Damage.Evade || again.Dealt == 0 {
		t.Fatalf("blow %+v once it's home; want it to hurt", again)
	}
}
