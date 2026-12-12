package instance_test

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/explore"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/sim"
)

// delveRun is Greyfang Cave with the checkpoints its map puts, and a player at its gate.
func delveRun(
	t *testing.T,
	o worldtest.Options,
) (*instance.Instance, *gamedata.Map, *worldtest.Checkpoints, model.Player) {
	t.Helper()
	data := worldtest.LoadData(t)
	m, _ := data.Map("greyfang_cave")
	if m == nil || m.Explore == nil {
		t.Fatal("Greyfang Cave has no exploration grid")
	}
	cps := &worldtest.Checkpoints{}
	o.ItemCalls = runningPool(t)
	inst, stop := worldtest.RunMap(t, data, m, cps, o)
	t.Cleanup(stop)
	p := worldtest.NewPlayer("Delver", m.PlayerSpawn.X, m.PlayerSpawn.Z)
	p.Connection = "c1"
	return inst, m, cps, p
}

// told is the Explored a player heard, decoded.
func told(t *testing.T, m *gamedata.Map, s *worldtest.Sink) (*explore.Cells, model.Explored) {
	t.Helper()
	all := eventsOf[model.Explored](s)
	if len(all) != 1 {
		t.Fatalf("%d Explored events; want the one at the join", len(all))
	}
	cells, err := explore.Decode(all[0].Cells, m.Explore.Rock.W(), m.Explore.Rock.H())
	if err != nil {
		t.Fatal(err)
	}
	return cells, all[0]
}

// A player entering a place below hears what they have uncovered of it, once: an empty map gets the open ground round the gate, counted against the cells a player can reach, and the rock it touches; nothing is sent as they walk.
func TestEnteringAPlaceBelowTellsWhatIsUncovered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, m, _, p := delveRun(t, worldtest.Options{CheckpointInterval: time.Hour})
		s := join(t, inst, p)
		cells, e := told(t, m, s)
		cx, cz := explore.CellOf(p.X, p.Z)
		if e.Place != "greyfang_cave" || e.Reachable != m.Explore.Total || !cells.Has(cx, cz) {
			t.Fatalf(
				"told %+v; want the place, its %d reachable cells, and the gate's cell uncovered",
				e,
				m.Explore.Total,
			)
		}
		if got := m.Explore.Explored(cells); got != e.Explored || got == 0 || got >= e.Reachable {
			t.Fatalf("explored %d, the cells hold %d of %d; want a part", e.Explored, got, e.Reachable)
		}
		tick(20)
		if n := len(eventsOf[model.Explored](s)); n != 1 {
			t.Fatalf("%d Explored events after standing 20 ticks", n)
		}
	})
}

// What a character stored is what they open the place with, kept whole and only added to; a map that can't be read starts again.
func TestAStoredMapIsKeptAndAddedTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, m, _, p := delveRun(t, worldtest.Options{CheckpointInterval: time.Hour})
		stored := explore.New(m.Explore.Rock.W(), m.Explore.Rock.H())
		far := [2]int{-1, -1}
		for z := range stored.H() { // a far open cell, uncovered on an earlier visit
			for x := range stored.W() {
				if m.Explore.Reachable.Has(x, z) && math.Hypot(float64(x*2)-p.X, float64(z*2)-p.Z) > 60 && far[0] < 0 {
					far = [2]int{x, z}
				}
			}
		}
		if far[0] < 0 {
			t.Fatal("no open cell 60 m from the gate")
		}
		stored.Set(far[0], far[1])
		p.Explored = &model.ExploredRecord{Place: "greyfang_cave", Cells: explore.Encode(stored), Count: 1}
		cells, e := told(t, m, join(t, inst, p))
		if !cells.Has(far[0], far[1]) {
			t.Fatal("the stored cell was lost")
		}
		if e.Explored <= 1 {
			t.Fatalf("explored %d; want the gate's ground added to the stored cell", e.Explored)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		inst, m, _, p := delveRun(t, worldtest.Options{CheckpointInterval: time.Hour})
		p.Explored = &model.ExploredRecord{Place: "greyfang_cave", Cells: []byte{9, 9, 9}, Count: 5}
		cells, e := told(t, m, join(t, inst, p))
		cx, cz := explore.CellOf(p.X, p.Z)
		if !cells.Has(cx, cz) || e.Explored == 5 {
			t.Fatalf("an unreadable map: %+v; want it started again at the gate", e)
		}
	})
}

// walkOut walks p in the first direction that takes it 8 m from where it stood, and returns the input counter.
func walkOut(t *testing.T, inst *instance.Instance, s *worldtest.Sink, p model.Player) uint32 {
	t.Helper()
	seq := uint32(0)
	for _, in := range []sim.Input{{Right: true}, {Left: true}, {Up: true}, {Down: true}} {
		for range 60 {
			seq = worldtest.Walk(inst, p.ID, seq, in, 1)
			if own, ok := s.Own(p.ID); ok && math.Hypot(own.State.X-p.X, own.State.Z-p.Z) >= 8 {
				return worldtest.Walk(inst, p.ID, seq, sim.Input{}, 1)
			}
		}
		seq = worldtest.Walk(inst, p.ID, seq, sim.Input{}, 1)
	}
	t.Fatal("the player can't walk 8 m from the gate")
	return seq
}

// Walking into new cells uncovers more, and a changed map is queued to be saved: the first change within a tick of its time, then no more often than every 10 s, however long they walk; the regular checkpoint carries it too, and one taken as they leave.
func TestWalkingUncoversAndTheMapIsSavedAtMostEveryTenSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, m, cps, p := delveRun(t, worldtest.Options{CheckpointInterval: time.Hour})
		s := join(t, inst, p)
		_, start := told(t, m, s)
		cps.Drain()
		seq := walkOut(t, inst, s, p)
		var saved []model.Checkpoint
		first := time.Now()
		for time.Since(first) < 25*time.Second { // keep walking back and forth, uncovering as they go
			for _, in := range []sim.Input{{Left: true}, {Right: true}, {Up: true}, {Down: true}} {
				seq = worldtest.Walk(inst, p.ID, seq, in, 12)
			}
			saved = append(saved, cps.Drain()...)
		}
		var withMap []model.Checkpoint
		for _, cp := range saved {
			if cp.Explored != nil {
				withMap = append(withMap, cp)
			}
		}
		if len(withMap) == 0 || len(withMap) > 4 {
			t.Fatalf("%d checkpoints carried the map in 25 s; want one at most every 10 s", len(withMap))
		}
		last := withMap[len(withMap)-1].Explored
		cells, err := explore.Decode(last.Cells, m.Explore.Rock.W(), m.Explore.Rock.H())
		if err != nil || last.Place != "greyfang_cave" || last.Count != m.Explore.Explored(cells) ||
			last.Count <= start.Explored {
			t.Fatalf(
				"saved %+v (%v); want more than the %d at the join, counted from its cells",
				last,
				err,
				start.Explored,
			)
		}
		walkOut(t, inst, s, p)
		cps.Drain()
		done := make(chan struct{})
		if err := inst.Leave(p.ID, "c1", done); err != nil {
			t.Fatal(err)
		}
		tick(3)
		var final *model.ExploredRecord
		for _, cp := range cps.Drain() {
			if cp.Explored != nil {
				final = cp.Explored
			}
		}
		if final == nil || final.Count < last.Count {
			t.Fatalf("the checkpoint taken as they left carried %+v; want the map, no smaller than before", final)
		}
	})
}

// A map that stopped changing isn't written again: the regular checkpoints carry it for two intervals, so a newer one replacing an unsaved one never loses it, and then no more.
func TestAMapThatStoppedChangingStopsBeingWritten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, _, cps, p := delveRun(t, worldtest.Options{CheckpointInterval: 5 * time.Second})
		s := join(t, inst, p)
		walkOut(t, inst, s, p)
		cps.Drain()
		time.Sleep(30 * time.Second)
		synctest.Wait()
		cps.Drain()
		time.Sleep(20 * time.Second) // well past two checkpoint intervals with nothing changing
		synctest.Wait()
		for _, cp := range cps.Drain() {
			if cp.Explored != nil {
				t.Fatal("a checkpoint wrote a map that hadn't changed in half a minute")
			}
		}
	})
}

// Each character explores for themselves: a second player in the place has a map of their own, which the first one's walking doesn't change; and a region never keeps one.
func TestEachCharacterKeepsAMapOfTheirOwnAndARegionNeverDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, m, cps, a := delveRun(t, worldtest.Options{CheckpointInterval: time.Hour})
		b := worldtest.NewPlayer("Second", a.X, a.Z)
		b.Connection = "c2"
		sa, sb := join(t, inst, a), join(t, inst, b)
		_, told2 := told(t, m, sb)
		cps.Drain()
		walkOut(t, inst, sa, a)
		time.Sleep(12 * time.Second)
		synctest.Wait()
		for _, cp := range cps.Drain() {
			if cp.Explored != nil && cp.ID == b.ID {
				t.Fatal("the second player's map was written though they didn't move")
			}
		}
		if got := len(eventsOf[model.Explored](sb)); got != 1 || told2.Explored == 0 {
			t.Fatalf("second player's events %d, explored %d", got, told2.Explored)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		cps := &worldtest.Checkpoints{}
		inst, stop := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			cps,
			worldtest.Options{CheckpointInterval: time.Second},
		)
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection = "c1"
		s := join(t, inst, p)
		tick(60)
		if len(eventsOf[model.Explored](s)) != 0 {
			t.Fatal("a region told a player what they uncovered")
		}
		for _, cp := range cps.Drain() {
			if cp.Explored != nil {
				t.Fatal("a region wrote a map")
			}
		}
	})
}
