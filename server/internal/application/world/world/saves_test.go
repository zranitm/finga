package world_test

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/pkg/panics"

	"finga/internal/application/world/world"
	"finga/internal/application/world/worldtest"
	"finga/internal/model/explore"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// db is the character module: down, a save fails; stuck, it waits out its deadline; loadErr fails every Load.
type db struct {
	mu          sync.Mutex
	chars       map[kernel.CharacterID]model.Character
	down        bool
	stuck       bool
	loadErr     error
	failing     int                                                    // the next saves to fail, as in a blip
	panicking   int                                                    // the next saves to panic, as a bug in the module would
	explored    map[kernel.CharacterID]map[string]model.ExploredRecord // what saves left of each place
	exploredErr error                                                  // fails every Explored read
	reads       int                                                    // the Explored reads made
}

func (d *db) Load(_ context.Context, id kernel.CharacterID, account kernel.AccountID) (model.Character, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.loadErr != nil {
		return model.Character{}, d.loadErr
	}
	c, ok := d.chars[id]
	if !ok || c.Account != account {
		return model.Character{}, errNotYours
	}
	return c, nil
}

func (d *db) SaveCheckpoint(ctx context.Context, cp model.Checkpoint) error {
	d.mu.Lock()
	if d.panicking > 0 {
		d.panicking--
		d.mu.Unlock()
		panic("a bug in the save")
	}
	if d.failing > 0 {
		d.failing--
		d.mu.Unlock()
		return errUnavailable
	}
	down, stuck := d.down, d.stuck
	if !down && !stuck {
		c := d.chars[cp.ID]
		c.MapID, c.X, c.Y, c.Z, c.Yaw, c.HP, c.Energy, c.Level, c.Exp, c.Points = cp.MapID, cp.X, cp.Y, cp.Z, cp.Yaw, cp.HP, cp.Energy, cp.Level, cp.Exp, cp.Points
		d.chars[cp.ID] = c
		if cp.Explored != nil {
			if d.explored == nil {
				d.explored = map[kernel.CharacterID]map[string]model.ExploredRecord{}
			}
			if d.explored[cp.ID] == nil {
				d.explored[cp.ID] = map[string]model.ExploredRecord{}
			}
			d.explored[cp.ID][cp.Explored.Place] = *cp.Explored
		}
	}
	d.mu.Unlock()
	switch {
	case stuck:
		<-ctx.Done()
		return ctx.Err()
	case down:
		return errUnavailable
	}
	return nil
}

func (*db) Retryable(error) bool { return true }
func (*db) Refused(error) bool   { return false }

func (d *db) set(down, stuck bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down, d.stuck = down, stuck
}

func (d *db) saved(id kernel.CharacterID) model.Character {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.chars[id]
}

// quiet outlasts the longest gap between a save's tries: a hung call cut off at 5 s, then a pause of at most 5 s and half again.
const quiet = 15 * time.Second

// landed waits, every map ticking, until id is saved at x, at most a minute, then for quiet, so an older save landing later shows.
func landed(d *db, id kernel.CharacterID, x float64) model.Character {
	for waited := 0; d.saved(id).X != x && waited < 60; waited++ {
		time.Sleep(time.Second)
		synctest.Wait()
	}
	time.Sleep(quiet)
	synctest.Wait()
	return d.saved(id)
}

// dbWorld runs a World over d, with no sweeps, until the test ends.
func dbWorld(t *testing.T, d *db) *worldtest.World {
	t.Helper()
	w := worldtest.NewWorld(worldtest.LoadData(t), d, worldtest.Options{Characters: d, CheckpointInterval: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return w
}

// walkAway joins Ayla, saved at the town's spawn, through c-1 and walks her right, then stops her.
func walkAway(t *testing.T, w *worldtest.World, d *db) (model.Character, *worldtest.Sink, float64) {
	t.Helper()
	p := at(t, "Ayla", "willowmere")
	ayla := model.Character{
		ID:      p.ID,
		Account: kernel.NewAccountID(),
		Name:    p.Name,
		Class:   p.Class,
		Level:   p.Level,
		Points:  p.Points,
		HP:      p.HP,
		Energy:  p.Energy,
		MapID:   "willowmere",
		X:       p.X,
		Y:       p.Y,
		Z:       p.Z,
	}
	d.mu.Lock()
	d.chars[ayla.ID] = ayla
	d.mu.Unlock()
	s := &worldtest.Sink{}
	if _, err := w.Join(context.Background(), ayla.Account, ayla.ID, "c-1", s); err != nil {
		t.Fatal(err)
	}
	for seq := uint32(1); seq <= 6; seq++ {
		in := sim.Input{Right: seq < 6}
		if err := w.Input(ayla.ID, "c-1", seq, in, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
	}
	time.Sleep(2 * worldtest.TickInterval)
	synctest.Wait()
	v, _ := s.Own(ayla.ID)
	if v.State.X <= ayla.X {
		t.Fatalf("Ayla did not move from %v", ayla.X)
	}
	return ayla, s, v.State.X
}

// A rejoin starts where the character is, not at its last save, whether that save landed, waits or is stuck.
func TestARejoinStartsFromTheNewestState(t *testing.T) {
	services := []struct {
		name        string
		down, stuck bool
	}{
		{name: "saved at once"},
		{name: "the character module down", down: true},
		{name: "the character module stuck", stuck: true},
	}
	departures := []struct {
		name   string
		conn   string // the new join's
		depart func(t *testing.T, w *world.World, id kernel.CharacterID, s *worldtest.Sink)
	}{
		{
			name:   "a login elsewhere",
			conn:   "c-2",
			depart: func(*testing.T, *world.World, kernel.CharacterID, *worldtest.Sink) {},
		},
		{
			name: "the server's stream broke",
			conn: "c-1",
			depart: func(_ *testing.T, _ *world.World, _ kernel.CharacterID, s *worldtest.Sink) {
				s.Refuse()
				time.Sleep(worldtest.TickInterval)
			},
		},
		{
			name: "a Leave, then a reconnect",
			conn: "c-2",
			depart: func(t *testing.T, w *world.World, id kernel.CharacterID, _ *worldtest.Sink) {
				if err := w.Leave(context.Background(), id, "c-1"); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, svc := range services {
		for _, dep := range departures {
			t.Run(svc.name+": "+dep.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					d := &db{chars: map[kernel.CharacterID]model.Character{}}
					w := dbWorld(t, d)
					ayla, old, x := walkAway(t, w, d)
					d.set(svc.down, svc.stuck)
					dep.depart(t, w.World, ayla.ID, old)

					s := &worldtest.Sink{}
					v, err := w.Join(context.Background(), ayla.Account, ayla.ID, dep.conn, s)
					if err != nil {
						t.Fatal(err)
					}
					if at := joinedAt(t, s, ayla.ID); at.X != x || v.MapID != "willowmere" {
						t.Fatalf("joined at %s %v, want town %v", v.MapID, at.X, x)
					}
					time.Sleep(worldtest.TickInterval)
					synctest.Wait()
					if snaps := s.Of[model.Snapshot](); len(snaps) != 1 ||
						snaps[0].Players[len(snaps[0].Players)-1].State.X != x {
						t.Fatalf("snapshots %+v", snaps)
					}

					d.set(false, false)
					if c := landed(d, ayla.ID, x); c.X != x {
						t.Fatalf("saved at %v once the character module was back, want %v", c.X, x)
					}
				})
			})
		}
	}
}

// Another account's join for a character fails, and takes it off no map.
func TestAJoinForSomeoneElsesCharacterLeavesItBe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		ayla, s, _ := walkAway(t, w, d)
		if _, err := w.Join(
			context.Background(),
			kernel.NewAccountID(),
			ayla.ID,
			"c-x",
			&worldtest.Sink{},
		); !errors.Is(
			err,
			errNotYours,
		) {
			t.Fatalf("err = %v", err)
		}
		before := len(s.Deltas())
		time.Sleep(2 * worldtest.TickInterval)
		synctest.Wait()
		if len(s.Deltas()) == before {
			t.Fatal("Ayla left her map")
		}
	})
}

// Leave returns once the character is off its map, its last checkpoint queued.
func TestLeaveWaitsForTheMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		ayla, _, x := walkAway(t, w, d)
		if err := w.Leave(context.Background(), ayla.ID, "c-1"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait() // the save, with no tick between
		if c := d.saved(ayla.ID); c.X != x {
			t.Fatalf("saved at %v when Leave returned, want %v", c.X, x)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := w.Leave(ctx, ayla.ID, "c-1"); err != nil {
			t.Fatalf("a second Leave: %v", err)
		}
	})
}

// Two joins of one character at once each wait for the other's take-off, so neither starts from an older save.
func TestTwoJoinsAtOnceStartFromTheLiveState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		ayla, _, x := walkAway(t, w, d)
		d.set(true, false)
		type joined struct {
			s   *worldtest.Sink
			err error
		}
		out := make(chan joined, 2)
		for _, conn := range []string{"c-2", "c-3"} {
			go func() {
				s := &worldtest.Sink{}
				_, err := w.Join(context.Background(), ayla.Account, ayla.ID, conn, s)
				out <- joined{s, err}
			}()
		}
		for range 2 {
			j := <-out
			if j.err != nil {
				t.Fatal(j.err)
			}
			if at := joinedAt(t, j.s, ayla.ID); at.X != x {
				t.Fatalf("a join started at %v, want the live %v", at.X, x)
			}
		}
		d.set(false, false)
		if got := landed(d, ayla.ID, x).X; got != x {
			t.Fatalf("saved at %v, want %v", got, x)
		}
	})
}

// A login elsewhere that fails after the take-off detaches the older connection, so the server joins it again.
func TestAFailedLoginElsewhereDetachesTheOlderConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		ayla, old, x := walkAway(t, w, d)
		d.mu.Lock()
		d.loadErr = errUnavailable // the character module fails this one Load
		d.mu.Unlock()
		if _, err := w.Join(
			context.Background(),
			ayla.Account,
			ayla.ID,
			"c-2",
			&worldtest.Sink{},
		); !errors.Is(
			err,
			errUnavailable,
		) {
			t.Fatalf("join: %v", err)
		}
		d.mu.Lock()
		d.loadErr = nil
		d.mu.Unlock()
		if n := detached(old); n != 1 {
			t.Fatalf("%d Detached events to the older connection, want one", n)
		}
		s := &worldtest.Sink{}
		if _, err := w.Join(context.Background(), ayla.Account, ayla.ID, "c-1", s); err != nil {
			t.Fatalf("the server's rejoin of c-1: %v", err)
		}
		if at := joinedAt(t, s, ayla.ID); at.X != x {
			t.Fatalf("the server's rejoin of c-1 at %+v; want x %v", at, x)
		}
	})
}

// Saves go on, whatever the process's context, until the maps have stopped, so the checkpoint each map puts as it stops is saved.
func TestSavesFlushOnlyAfterTheMapsStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := worldtest.NewWorld(
			worldtest.LoadData(t),
			d,
			worldtest.Options{Characters: d, CheckpointInterval: time.Hour},
		)
		stoppingCtx, stop := context.WithCancel(context.Background())
		stop() // the process is already shutting down
		saved := make(chan error, 1)
		go func() { saved <- w.Save(stoppingCtx) }()
		ctx, cancel := context.WithCancel(context.Background())
		ran := make(chan error, 1)
		go func() { ran <- w.World.Run(ctx) }()
		ayla, _, x := walkAway(t, w, d)
		select {
		case err := <-saved:
			t.Fatalf("Save returned %v while the maps still ran", err)
		default:
		}
		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}
		if err := <-saved; err != nil {
			t.Fatal(err)
		}
		if c := d.saved(ayla.ID); c.X != x {
			t.Fatalf("saved at %v, want the checkpoint the town put as it stopped, at %v", c.X, x)
		}
	})
}

// A store blip while the process winds down: the saves retry until the maps have stopped and the last checkpoint has landed.
func TestTheLastCheckpointLandsThroughABlipAtShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := worldtest.NewWorld(
			worldtest.LoadData(t),
			d,
			worldtest.Options{Characters: d, CheckpointInterval: time.Hour},
		)
		ctx, cancel := context.WithCancel(context.Background())
		ran := make(chan error, 1)
		go func() { ran <- w.Run(ctx) }()
		ayla, _, x := walkAway(t, w, d)
		d.mu.Lock()
		d.failing = 4
		d.mu.Unlock()
		cancel()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}
		if c := d.saved(ayla.ID); c.X != x {
			t.Fatalf("saved at %v, want the checkpoint the town put as it stopped, at %v", c.X, x)
		}
	})
}

// A save that panics in the character module fails like any other, is retried and lands, and stops nothing: the persistence is a vital task.
func TestASavePanicIsRetriedAndStopsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		recorded := &flowCount{}
		w := worldtest.NewWorld(
			worldtest.LoadData(t),
			d,
			worldtest.Options{
				Characters:         d,
				CheckpointInterval: time.Hour,
				Panics:             panics.NewRecorder(slog.New(slog.DiscardHandler), recorded),
			},
		)
		ctx, cancel := context.WithCancel(context.Background())
		ran := make(chan error, 1)
		go func() { ran <- w.Run(ctx) }()
		ayla, _, x := walkAway(t, w, d)
		d.mu.Lock()
		d.panicking = 3
		d.mu.Unlock()
		cancel()
		if err := <-ran; err != nil {
			t.Fatalf("a panic in a save stopped the world: %v", err)
		}
		if c := d.saved(ayla.ID); c.X != x {
			t.Fatalf("saved at %v, want the checkpoint the town put as it stopped, at %v", c.X, x)
		}
		if got := recorded.count(panics.FlowJob); got != 3 {
			t.Fatalf("%d save panics recorded as jobs, want 3", got)
		}
	})
}

// flowCount counts the panics recorded, by flow.
type flowCount struct {
	mu    sync.Mutex
	flows map[string]int
}

func (f *flowCount) Inc(flow string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.flows == nil {
		f.flows = map[string]int{}
	}
	f.flows[flow]++
}

func (f *flowCount) count(flow string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flows[flow]
}

// Offline runs nothing while the character is on a map or its last save is pending, then runs with the character held: a join waits until it returns.
func TestOfflineWaitsOutTheLastSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		ayla, _, x := walkAway(t, w, d)
		ctx := context.Background()
		runs := 0
		count := func(context.Context) error { runs++; return nil }
		if ran, err := w.Offline(ctx, ayla.ID, count); ran || err != nil {
			t.Fatalf("on a map: ran %v (%v)", ran, err)
		}
		d.set(true, false) // the character module down: the leave's save stays pending
		if err := w.Leave(ctx, ayla.ID, "c-1"); err != nil {
			t.Fatal(err)
		}
		if ran, err := w.Offline(ctx, ayla.ID, count); ran || err != nil {
			t.Fatalf("with the last save pending: ran %v (%v)", ran, err)
		}
		d.set(false, false)
		landed(d, ayla.ID, x)
		joined := make(chan error, 1)
		ran, err := w.Offline(ctx, ayla.ID, func(context.Context) error {
			runs++
			go func() {
				_, err := w.Join(ctx, ayla.Account, ayla.ID, "c-2", &worldtest.Sink{})
				joined <- err
			}()
			synctest.Wait()
			if len(joined) > 0 {
				t.Error("a join ran while Offline held the character")
			}
			return nil
		})
		if !ran || err != nil || runs != 1 {
			t.Fatalf("once saved: ran %v (%v), %d runs; want one", ran, err, runs)
		}
		if err := <-joined; err != nil {
			t.Fatalf("the join after Offline: %v", err)
		}
	})
}

// Explored is what the saves left of a place, or the failure a test set.
func (d *db) Explored(_ context.Context, id kernel.CharacterID, place string) (model.ExploredRecord, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reads++
	if d.exploredErr != nil {
		return model.ExploredRecord{}, false, d.exploredErr
	}
	e, ok := d.explored[id][place]
	return e, ok, nil
}

// inCave is a character saved at the gate of Greyfang Cave, joined through c-<n>.
func inCave(t *testing.T, d *db) model.Character {
	t.Helper()
	m, _ := worldtest.LoadData(t).Map("greyfang_cave")
	p := worldtest.NewPlayer("Delver", m.PlayerSpawn.X, m.PlayerSpawn.Z)
	c := model.Character{
		ID:      p.ID,
		Account: kernel.NewAccountID(),
		Name:    p.Name,
		Class:   p.Class,
		Level:   p.Level,
		Points:  p.Points,
		HP:      p.HP,
		Energy:  p.Energy,
		MapID:   "greyfang_cave",
		X:       p.X,
		Y:       p.Y,
		Z:       p.Z,
	}
	d.mu.Lock()
	d.chars[c.ID] = c
	d.mu.Unlock()
	return c
}

func exploredHeard(s *worldtest.Sink) []model.Explored {
	var out []model.Explored
	for _, e := range s.All() {
		if x, ok := e.(model.Explored); ok {
			out = append(out, x)
		}
	}
	return out
}

// A character joining a place below opens it with what they stored of it, read as they enter; a region reads nothing; a read that fails fails the join, so the player is never started over to write their map smaller.
func TestJoiningAPlaceBelowOpensTheStoredMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		c := inCave(t, d)
		m, _ := worldtest.LoadData(t).Map("greyfang_cave")
		stored := explore.New(m.Explore.Rock.W(), m.Explore.Rock.H())
		far := [2]int{-1, -1}
		for z := range stored.H() {
			for x := range stored.W() {
				if far[0] < 0 && m.Explore.Reachable.Has(x, z) && math.Hypot(float64(x*2)-c.X, float64(z*2)-c.Z) > 60 {
					far = [2]int{x, z}
				}
			}
		}
		stored.Set(far[0], far[1])
		d.explored = map[kernel.CharacterID]map[string]model.ExploredRecord{
			c.ID: {"greyfang_cave": {Place: "greyfang_cave", Cells: explore.Encode(stored), Count: 1}},
		}

		d.exploredErr = errUnavailable
		if _, err := w.Join(context.Background(), c.Account, c.ID, "c-0", &worldtest.Sink{}); err == nil {
			t.Fatal("a join whose stored map couldn't be read went through")
		}
		d.exploredErr = nil
		s := &worldtest.Sink{}
		if _, err := w.Join(context.Background(), c.Account, c.ID, "c-1", s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		heard := exploredHeard(s)
		if len(heard) != 1 {
			t.Fatalf("%d Explored events", len(heard))
		}
		cells, err := explore.Decode(heard[0].Cells, stored.W(), stored.H())
		if err != nil || !cells.Has(far[0], far[1]) {
			t.Fatalf("the stored cell is missing from what was told (%v)", err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		_, s, _ := walkAway(t, w, d)
		if d.reads != 0 || len(exploredHeard(s)) != 0 {
			t.Fatalf("a region read %d maps and told %d", d.reads, len(exploredHeard(s)))
		}
	})
}

// A save still waiting is newer than the row: a character who leaves a place with the character module down and joins again gets the map they had, not the stored one.
func TestAPendingSavesMapIsOpenedBeforeTheStoredOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &db{chars: map[kernel.CharacterID]model.Character{}}
		w := dbWorld(t, d)
		c := inCave(t, d)
		s := &worldtest.Sink{}
		if _, err := w.Join(context.Background(), c.Account, c.ID, "c-1", s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		joined := exploredHeard(s)[0]
		d.set(true, false) // the character module down: what the leave saves stays pending
		for seq := uint32(1); seq < 40; seq++ {
			if err := w.Input(c.ID, "c-1", seq, sim.Input{Right: seq < 38}, 0); err != nil {
				t.Fatal(err)
			}
			time.Sleep(worldtest.TickInterval)
		}
		if err := w.Leave(context.Background(), c.ID, "c-1"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		reads := d.reads
		s2 := &worldtest.Sink{}
		if _, err := w.Join(context.Background(), c.Account, c.ID, "c-2", s2); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		again := exploredHeard(s2)
		if len(again) != 1 || again[0].Explored <= joined.Explored || d.reads != reads {
			t.Fatalf(
				"rejoined with %+v after %+v, %d stored reads; want the pending save's larger map, with no read of the row",
				again,
				joined,
				d.reads-reads,
			)
		}
	})
}
