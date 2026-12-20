package instance_test

import (
	"context"
	"math"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// onStream is a player's sink whose frames go to a stream shared with others, as a node's.
type onStream struct {
	*worldtest.Sink
	stream *frames
}

func (s onStream) Stream() instance.Stream { return s.stream }

// frames records each frame's recipients.
type frames struct {
	mu   sync.Mutex
	sent [][]model.Recipient
}

func (f *frames) SendFrame(_ *model.Frame, to []model.Recipient) []kernel.CharacterID {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, slices.Clone(to))
	return nil
}

// A tick's frame goes once to each stream, naming each of its players with the last input applied for it.
func TestATicksFrameGoesOnceToEachStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer stop()
		node := &frames{}
		ayla, robin, bruno := worldtest.NewPlayer(
			"Ayla",
			x,
			z,
		), worldtest.NewPlayer(
			"Robin",
			x,
			z,
		), worldtest.NewPlayer(
			"Bruno",
			x,
			z,
		)
		ayla.Connection, robin.Connection = "c-ayla", "c-robin"
		for _, j := range []struct {
			p model.Player
			s instance.Sink
		}{{ayla, onStream{&worldtest.Sink{}, node}}, {robin, onStream{&worldtest.Sink{}, node}}, {bruno, &worldtest.Sink{}}} {
			if err := inst.Join(context.Background(), j.p, j.s); err != nil {
				t.Fatal(err)
			}
		}
		if err := inst.Input(ayla.ID, 7, sim.Input{}, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		node.mu.Lock()
		defer node.mu.Unlock()
		type named struct {
			character  kernel.CharacterID
			connection string
			ack        uint32
		}
		want := []named{{ayla.ID, "c-ayla", 7}, {robin.ID, "c-robin", 0}}
		if len(node.sent) == 0 {
			t.Fatal("no frame to the shared stream")
		}
		last := node.sent[len(node.sent)-1]
		got := make([]named, len(last))
		for k, r := range last {
			got[k] = named{r.Character, r.Connection, r.AckSeq}
		}
		if !slices.Equal(got, want) || !slices.Equal(last[0].Parts, last[1].Parts) {
			t.Fatalf(
				"frames to the shared stream %+v, want each tick's once to %+v, side by side sent the same parts",
				node.sent,
				want,
			)
		}
	})
}

func TestJoinSnapshotAndDeltas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()

		ayla, robin := worldtest.NewPlayer("Ayla", x, z), worldtest.NewPlayer("Robin", x+3, z)
		sa, sr := &worldtest.Sink{}, &worldtest.Sink{}
		if err := inst.Join(context.Background(), ayla, sa); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval) // the join is handled on the next tick
		synctest.Wait()

		{ // a joining player gets a Snapshot first, then Deltas
			events := sa.All()
			if len(events) == 0 {
				t.Fatal("no events")
			}
			snap, ok := events[0].(model.Snapshot)
			if !ok || snap.MapID != worldtest.Town(data).ID || len(snap.Players) != 1 ||
				snap.Players[0].ID != ayla.ID ||
				snap.Players[0].State.X != x {
				t.Fatalf("first event %+v", events[0])
			}
			if _, ok := events[1].(worldtest.Delta); !ok {
				t.Fatalf("second event %T", events[1])
			}
		}

		{ // deltas arrive every tick
			before := len(sa.Deltas())
			time.Sleep(10 * worldtest.TickInterval)
			synctest.Wait()
			if got := len(sa.Deltas()) - before; got != 10 {
				t.Fatalf("%d deltas in 10 ticks", got)
			}
		}

		{ // others see the join
			if err := inst.Join(context.Background(), robin, sr); err != nil {
				t.Fatal(err)
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			found := false
			for _, d := range sa.Deltas() {
				for _, p := range d.Players {
					found = found || (p.ID == robin.ID && p.Name == "Robin")
				}
			}
			if !found {
				t.Fatalf("no delta of Ayla's carries Robin: %+v", sa.Last())
			}
			snap := sr.All()[0].(model.Snapshot)
			if len(snap.Players) != 2 {
				t.Fatalf("Robin's snapshot has %d players", len(snap.Players))
			}
		}

		{ // others see the leave
			_ = inst.Leave(robin.ID, "", nil)
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			d := sa.Last()
			if len(d.Removed) != 1 || d.Removed[0] != robin.ID {
				t.Fatalf("removed %v", d.Removed)
			}
			n := len(sr.All())
			time.Sleep(3 * worldtest.TickInterval)
			synctest.Wait()
			if len(sr.All()) != n {
				t.Fatal("Robin kept receiving events after leaving")
			}
		}

		{ // a player standing still is not in the worldtest.Delta
			time.Sleep(20 * worldtest.TickInterval) // long enough to land and settle
			synctest.Wait()
			if d := sa.Last(); len(d.Players) != 0 {
				t.Fatalf("idle delta carries %d players", len(d.Players))
			}
		}
	})
}

func TestInputsApplyInSequenceOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * worldtest.TickInterval) // land and settle
		synctest.Wait()
		startX, _ := s.Own(p.ID)
		if !startX.State.OnGround {
			t.Fatalf("not on the ground: %+v", startX.State)
		}

		{ // one input per tick moves at walk speed
			_ = inst.Input(p.ID, 1, sim.Input{Right: true}, 0)
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			v, _ := s.Own(p.ID)
			want := x + 3*newPace(data).WalkSpeed*data.Movement().Dt
			if !near(v.State.X, want) {
				t.Fatalf("x = %v, want %v after one tick of walking", v.State.X, want)
			}
			if s.Last().AckSeq != 1 {
				t.Fatalf("ack_seq %d, want 1", s.Last().AckSeq)
			}
		}

		{ // two inputs in one tick apply over two ticks, in sequence order
			before, _ := s.Own(p.ID)
			_ = inst.Input(p.ID, 3, sim.Input{}, 0)            // stop
			_ = inst.Input(p.ID, 2, sim.Input{Right: true}, 0) // arrives out of order but is older
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			after, _ := s.Own(p.ID)
			want := before.State.X + 3*newPace(data).WalkSpeed*data.Movement().Dt
			if !near(after.State.X, want) || s.Last().AckSeq != 2 {
				t.Fatalf(
					"x = %v ack %d, want %v and ack 2: the older input applies first",
					after.State.X,
					s.Last().AckSeq,
					want,
				)
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			stopped, _ := s.Own(p.ID)
			if stopped.State.X != after.State.X || s.Last().AckSeq != 3 {
				t.Fatalf(
					"x %v -> %v ack %d, want a stop with ack 3 on the next tick",
					after.State.X,
					stopped.State.X,
					s.Last().AckSeq,
				)
			}
		}

		{ // old and duplicate sequence numbers are ignored
			before, _ := s.Own(p.ID)
			_ = inst.Input(p.ID, 2, sim.Input{Right: true}, 0) // old
			_ = inst.Input(p.ID, 3, sim.Input{Left: true}, 0)  // duplicate seq
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			after, _ := s.Own(p.ID)
			if after.State.X != before.State.X || s.Last().AckSeq != 3 {
				t.Fatalf("state %+v ack %d; old inputs were applied", after.State, s.Last().AckSeq)
			}
		}

		{ // one input moves one tick; with none queued the player waits
			before, _ := s.Own(p.ID)
			_ = inst.Input(p.ID, 4, sim.Input{Left: true}, 0)
			time.Sleep(3 * worldtest.TickInterval)
			synctest.Wait()
			after, _ := s.Own(p.ID)
			want := before.State.X - 3*newPace(data).WalkSpeed*data.Movement().Dt
			if !near(after.State.X, want) {
				t.Fatalf("x = %v, want %v after one tick of walking left and two of waiting", after.State.X, want)
			}
		}

		{ // inputs for an unknown player are ignored
			if inst.Input(kernel.NewCharacterID(), 1, sim.Input{Right: true}, 0) != nil {
				t.Fatal("the inbox refused")
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
		}
	})
}

// A player walks 5 m a second whatever the tick rate, as the client predicts; a new warrior's 7 AGI make that 1.01 times as far in a hunting map.
func TestWalkingSpeedDoesNotDependOnTheTickRate(t *testing.T) {
	for _, interval := range []time.Duration{50 * time.Millisecond, 100 * time.Millisecond} {
		t.Run(interval.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := worldtest.LoadData(t)
				m := arena(t, time.Hour)
				m.Spawns = nil
				inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{TickInterval: interval})
				defer stop()
				p := warriorAt(spawnZ)
				s := &worldtest.Sink{}
				if err := inst.Join(context.Background(), p, s); err != nil {
					t.Fatal(err)
				}
				time.Sleep(interval)
				synctest.Wait()
				ticks := int(time.Second / interval)
				for seq := range uint32(ticks) {
					_ = inst.Input(p.ID, seq+1, sim.Input{Right: true}, 0)
					time.Sleep(interval)
					synctest.Wait()
				}
				if v, _ := s.Own(p.ID); math.Abs(v.State.X-(arenaX+5.05)) > 1e-3 {
					t.Fatalf("x = %.3f m after a second, want %v", v.State.X, arenaX+5.05)
				}
			})
		})
	}
}

func TestAFloodedInboxCarriesOverToTheNextTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		for seq := range uint32(1024) { // a tick's whole drain, for nobody
			_ = inst.Input(kernel.NewCharacterID(), seq, sim.Input{}, 0)
		}
		_ = inst.Input(p.ID, 1, sim.Input{Right: true}, 0)
		var acks []uint32
		for range 2 {
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			acks = append(acks, s.Last().AckSeq)
		}
		if acks[0] != 0 || acks[1] != 1 {
			t.Fatalf("acks %v, want [0 1]: the input waits a tick behind the flood", acks)
		}
	})
}

// A queue deeper than inputKeep runs two inputs a tick while the hold has left credit, in order and none dropped; a shorter one runs one.
func TestInputQueueAppliesInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * worldtest.TickInterval) // land and settle
		synctest.Wait()

		{ // three inputs arriving in one tick: the first two run in the next, the third in the one after
			start, _ := s.Own(p.ID)
			_ = inst.Input(p.ID, 1, sim.Input{Right: true}, 0)
			_ = inst.Input(p.ID, 2, sim.Input{Right: true}, 0)
			_ = inst.Input(p.ID, 3, sim.Input{Left: true}, 0)
			var acks []uint32
			var xs []float64
			for range 3 {
				time.Sleep(worldtest.TickInterval)
				synctest.Wait()
				acks = append(acks, s.Last().AckSeq)
				v, _ := s.Own(p.ID)
				xs = append(xs, v.State.X)
			}
			perTick := 3 * newPace(data).WalkSpeed * data.Movement().Dt
			if acks[0] != 2 || acks[1] != 3 || acks[2] != 3 {
				t.Fatalf("acks %v, want 2 3 3", acks)
			}
			if !near(xs[0], start.State.X+2*perTick) || !near(xs[1], start.State.X+perTick) ||
				!near(xs[2], start.State.X+perTick) {
				t.Fatalf("xs %v from %v: want right and right, then left", xs, start.State.X)
			}
		}

		{ // six queued inputs: two a tick while the queue is deeper than two, then one
			for seq := uint32(10); seq <= 15; seq++ {
				_ = inst.Input(p.ID, seq, sim.Input{}, 0)
			}
			var acks []uint32
			for range 3 {
				time.Sleep(worldtest.TickInterval)
				synctest.Wait()
				acks = append(acks, s.Last().AckSeq)
			}
			if acks[0] != 11 || acks[1] != 13 || acks[2] != 14 {
				t.Fatalf("acks %v, want 11 13 14: none dropped, two a tick down to a queue of two", acks)
			}
		}

		{ // a duplicate sequence number queues once
			_ = inst.Input(p.ID, 20, sim.Input{Right: true}, 0)
			_ = inst.Input(p.ID, 20, sim.Input{Left: true}, 0)
			_ = inst.Input(p.ID, 21, sim.Input{}, 0)
			time.Sleep(3 * worldtest.TickInterval)
			synctest.Wait()
			if s.Last().AckSeq != 21 {
				t.Fatalf("ack %d, want 21: the duplicate did not take a tick of its own", s.Last().AckSeq)
			}
		}
	})
}

// walkedInputs joins a player and, before each of ticks ticks, sends arrive(n) Right inputs, numbered on from the last. It returns the ack and the state the world told after each tick, and want[k], the state after the first k inputs, each stepped in order as the client predicts it.
func walkedInputs(t *testing.T, ticks int, arrive func(n int) int) (acks []uint32, got []sim.State, want []sim.State) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * worldtest.TickInterval) // land and settle
		synctest.Wait()
		start, _ := s.Own(p.ID)
		right := sim.Input{Right: true}
		var sent uint32
		for n := range ticks {
			for range arrive(n) {
				sent++
				_ = inst.Input(p.ID, sent, right, 0)
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			v, _ := s.Own(p.ID)
			acks, got = append(acks, s.Last().AckSeq), append(got, v.State)
		}
		geom, params, state := worldtest.Town(data).Geometry, newPace(data), start.State
		want = []sim.State{state}
		for range sent {
			for range 3 {
				state = sim.Step(state, right, geom, params)
			}
			want = append(want, state)
		}
	})
	return acks, got, want
}

// everyAckedInputIsStepped checks that after each tick the world's state is the one stepping the inputs up to its ack, in order, gives: none of the inputs the client predicted was dropped.
func everyAckedInputIsStepped(t *testing.T, acks []uint32, got, want []sim.State) {
	t.Helper()
	for n, ack := range acks {
		if got[n] != want[ack] {
			t.Fatalf("tick %d, ack %d (acks %v): state %+v, want %+v", n, ack, acks, got[n], want[ack])
		}
	}
}

// A stutter's gap, then the burst of inputs it held back, then steady input: the world holds the player still through the gap, then runs two inputs a tick till it has caught up. Each ack's state is the client's, and nothing is dropped, though the queue stays deeper than inputKeep for over a second.
func TestABurstAfterAGapIsCaughtUpInOrder(t *testing.T) {
	acks, got, want := walkedInputs(t, 60, func(n int) int {
		switch {
		case n >= 6 && n < 10:
			return 0
		case n == 10:
			return 4
		}
		return 1
	})
	everyAckedInputIsStepped(t, acks, got, want)
	if last, ack := len(want)-1, int(acks[len(acks)-1]); last-ack > 2 { // inputKeep: 100 ms
		t.Fatalf("ack %d at the end of %d inputs: the world did not catch up", ack, last)
	}
	caught := false
	for n := 11; n < len(acks); n++ {
		caught = caught || acks[n] == acks[n-1]+2
	}
	if !caught {
		t.Fatalf("acks %v: the burst was stepped one a tick, not caught up", acks)
	}
}

// Input that comes steadily, or in a jitter, never loses an input: every ack's state is the client's.
func TestSteadyOrJitteryInputIsNeverDropped(t *testing.T) {
	for _, c := range []struct {
		name   string
		arrive func(n int) int
	}{
		{"one a tick", func(int) int { return 1 }},
		{"one a tick, two ahead", func(n int) int { return map[bool]int{true: 2, false: 1}[n == 0] }},
		{"none, then two", func(n int) int { return 2 * (n % 2) }},
		{"three, then none twice", func(n int) int { return map[bool]int{true: 3, false: 0}[n%3 == 0] }},
		{"four ahead, then steady", func(n int) int { return map[bool]int{true: 5, false: 1}[n == 0] }},
	} {
		t.Run(c.name, func(t *testing.T) {
			acks, got, want := walkedInputs(t, 100, c.arrive)
			everyAckedInputIsStepped(t, acks, got, want)
		})
	}
}

// A client that sends two inputs a tick for two seconds walks no farther than one a tick plus the credit its hold earned: the extra ones queue, and the queue past a second is cut.
func TestTwoInputsATickGainNoSpeed(t *testing.T) {
	const ticks = 40
	_, got, want := walkedInputs(t, ticks, func(int) int { return 2 })
	reach := func(s sim.State) float64 { return math.Hypot(s.X-want[0].X, s.Z-want[0].Z) }
	earned := ticks + int(250*time.Millisecond/worldtest.TickInterval) // the hold: five ticks of credit
	if over, allowed := reach(got[ticks-1]), reach(want[earned]); over > allowed+1e-9 {
		t.Fatalf("walked %.3f m in %d ticks, more than the %.3f m of %d inputs", over, ticks, allowed, earned)
	}
	if moved := reach(got[ticks-1]); moved < reach(want[ticks/2]) {
		t.Fatalf("walked %.3f m, less than half the %d ticks' worth: the player did not move on", moved, ticks)
	}
}

// The hold and the backlog are spans of time, so at 60 Hz a 200 ms gap still holds the player, as at 20 Hz.
func TestTheInputHoldLastsAsLongAtAnyRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		interval := time.Second / 60
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{TickInterval: interval})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(75 * interval) // land and settle
		synctest.Wait()
		_ = inst.Input(p.ID, 1, sim.Input{Right: true}, 0)
		time.Sleep(interval)
		synctest.Wait()
		before, _ := s.Own(p.ID)
		for n := range 12 {
			time.Sleep(interval)
			synctest.Wait()
			if v, _ := s.Own(p.ID); v.State != before.State {
				t.Fatalf("starved tick %d moved the player; a 200 ms gap holds them", n+1)
			}
		}
	})
}

func TestInputGapHoldsThePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * worldtest.TickInterval) // land and settle
		synctest.Wait()
		start, _ := s.Own(p.ID)
		state := start.State
		geom := worldtest.Town(data).Geometry
		params := newPace(data)
		tick := func(in *sim.Input, seq uint32) model.PlayerView {
			if in != nil {
				_ = inst.Input(p.ID, seq, *in, 0)
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			v, _ := s.Own(p.ID)
			return v
		}
		right := sim.Input{Right: true}

		{ // a one-tick gap: the player waits, ack_seq repeats, and the next input lands exactly
			for seq := uint32(1); seq <= 3; seq++ {
				tick(&right, seq)
				for range 3 {
					state = sim.Step(state, right, geom, params)
				}
			}
			held := tick(nil, 0)
			if held.State != state || s.Last().AckSeq != 3 {
				t.Fatalf(
					"during the gap: state %+v ack %d, want unmoved %+v and ack 3",
					held.State,
					s.Last().AckSeq,
					state,
				)
			}
			after := tick(&right, 4)
			for range 3 {
				state = sim.Step(state, right, geom, params)
			}
			if after.State != state || s.Last().AckSeq != 4 {
				t.Fatalf(
					"after the gap: state %+v ack %d, want the exact sim state %+v and ack 4",
					after.State,
					s.Last().AckSeq,
					state,
				)
			}
		}

		{ // a six-tick gap: five ticks held, then the last keys are simulated
			var moved []bool
			for range 6 {
				v := tick(nil, 0)
				moved = append(moved, v.State != state)
				if s.Last().AckSeq != 4 {
					t.Fatalf("ack %d while starved, want 4 repeated", s.Last().AckSeq)
				}
			}
			want := []bool{false, false, false, false, false, true}
			for n := range want {
				if moved[n] != want[n] {
					t.Fatalf("moved per starved tick %v, want %v", moved, want)
				}
			}
			for range 3 {
				state = sim.Step(state, right, geom, params)
			}
			if v, _ := s.Own(p.ID); v.State != state {
				t.Fatalf("after the hold: %+v, want one tick of the held keys %+v", v.State, state)
			}
			// the next input is applied as usual and the counter starts over
			stop := sim.Input{}
			v := tick(&stop, 5)
			for range 3 {
				state = sim.Step(state, stop, geom, params)
			}
			if v.State != state || s.Last().AckSeq != 5 {
				t.Fatalf("after the stall: %+v ack %d, want %+v ack 5", v.State, s.Last().AckSeq, state)
			}
			if held := tick(nil, 0); held.State != state {
				t.Fatalf("one tick without input after the stall moved the player: %+v", held.State)
			}
		}
	})
}

func TestServerStateMatchesSimStepExactly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * worldtest.TickInterval) // land and settle
		synctest.Wait()
		start, _ := s.Own(p.ID)
		state := start.State

		inputs := []sim.Input{
			{Right: true}, {Right: true}, {Right: true, Jump: true}, {Right: true}, {Right: true},
			{}, {}, {Left: true}, {Left: true, Jump: true}, {Left: true}, {Left: true}, {},
			{Right: true}, {Right: true}, {Right: true}, {}, {}, {}, {}, {},
		}
		geom := worldtest.Town(data).Geometry
		params := newPace(data)
		for n, in := range inputs {
			_ = inst.Input(p.ID, uint32(n+1), in, 0)
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			for range 3 {
				state = sim.Step(state, in, geom, params)
			}
			got, _ := s.Own(p.ID)
			if got.State != state { // == like the movement vectors: an exact match
				t.Fatalf("tick %d: server %+v, sim %+v", n+1, got.State, state)
			}
			if s.Last().AckSeq != uint32(n+1) {
				t.Fatalf("tick %d: ack %d", n+1, s.Last().AckSeq)
			}
		}
	})
}

func TestTickObserver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		obs := &worldtest.Observer{}
		_, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{Observer: obs})
		defer cancel()
		time.Sleep(5 * worldtest.TickInterval)
		synctest.Wait()
		if n := obs.Ticks(); n != 5 {
			t.Fatalf("%d observations in 5 ticks", n)
		}
	})
}

func TestCheckpoints(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		cps := &worldtest.Checkpoints{}
		inst, cancel := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			cps,
			worldtest.Options{CheckpointInterval: 30 * time.Second},
		)
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		p.Exp, p.Energy = 12, 6
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		_ = inst.Input(p.ID, 1, sim.Input{Right: true}, 0)

		collect := cps.Drain

		{ // nothing before the interval
			time.Sleep(29 * time.Second)
			synctest.Wait()
			if got := collect(); len(got) != 0 {
				t.Fatalf("%d checkpoints before 30 s", len(got))
			}
		}
		{ // one checkpoint per player at the interval, with the live state and the energy it holds
			time.Sleep(2 * time.Second)
			synctest.Wait()
			got := collect()
			if len(got) != 1 {
				t.Fatalf("%d checkpoints at 30 s, want 1", len(got))
			}
			cp := got[0]
			if cp.ID != p.ID || cp.MapID != worldtest.Town(data).ID || cp.X <= x || cp.Yaw != model.YawOf(1, 0) ||
				cp.Exp != 12 ||
				cp.HP != 144 ||
				cp.Energy != 6 ||
				cp.Level != 1 ||
				cp.Points != p.Points {
				t.Fatalf("checkpoint %+v", cp)
			}
		}
		{ // and again at the next interval
			time.Sleep(30 * time.Second)
			synctest.Wait()
			if got := collect(); len(got) != 1 {
				t.Fatalf("%d checkpoints at 60 s, want 1", len(got))
			}
		}
		{ // on leave, right away
			_ = inst.Leave(p.ID, "", nil)
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			got := collect()
			if len(got) != 1 || got[0].ID != p.ID {
				t.Fatalf("checkpoints on leave %+v", got)
			}
		}
		{ // on shutdown, players still on the map
			q := worldtest.NewPlayer("Robin", x, z)
			if err := inst.Join(context.Background(), q, &worldtest.Sink{}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			cancel()
			synctest.Wait()
			got := collect()
			if len(got) != 1 || got[0].ID != q.ID {
				t.Fatalf("checkpoints on shutdown %+v", got)
			}
		}
	})
}

// A character joins facing the way its saved yaw turns, and leaves saving the yaw it faces.
func TestASavedYawTurnsThePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		cps := &worldtest.Checkpoints{}
		inst, cancel := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			cps,
			worldtest.Options{CheckpointInterval: time.Hour},
		)
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		p.Yaw = -2 // south-west
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		if v, _ := s.Own(p.ID); model.YawOf(v.State.HX, v.State.HZ) != -2 {
			t.Fatalf("view %+v, want it facing its saved yaw", v)
		}
		_ = inst.Leave(p.ID, "", nil)
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		if got := cps.Drain(); len(got) != 1 || got[0].Yaw != -2 {
			t.Fatalf("checkpoints %+v, want one at the saved yaw", got)
		}
	})
}

// A player arrives through a portal at the target portal's centre, facing from it toward the target map's middle.
func TestAPortalArrivalFacesIntoTheMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		tr := &transferRecorder{}
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{Transfer: tr})
		defer stop()
		portal := worldtest.Town(data).Portals[0]
		p := worldtest.NewPlayer("Ayla", portal.At.X, portal.At.Z)
		p.Connection = "c1"
		s := join(t, inst, p)
		_ = inst.EnterPortal(context.Background(), p.ID, 0)
		tick(1)
		target, _ := data.Map(portal.TargetMap)
		k := slices.IndexFunc(target.Portals, func(q gamedata.Portal) bool { return q.Name == portal.TargetPortal })
		at := target.Portals[k].At
		into := model.YawOf(target.Geometry.SizeX/2-at.X, target.Geometry.SizeZ/2-at.Z)
		tel := s.Of[model.Teleport]()
		if len(tel) != 1 || tel[0].MapID != target.ID || tel[0].X != at.X || tel[0].Z != at.Z || tel[0].Yaw != into {
			t.Fatalf("teleports %+v, want one to %s's portal at (%v, %v) facing %v", tel, target.ID, at.X, at.Z, into)
		}
		tr.mu.Lock()
		moved := slices.Clone(tr.moved)
		tr.mu.Unlock()
		if len(moved) != 1 {
			t.Fatalf("moved %+v, want the player handed off", moved)
		}
		next, stopNext := worldtest.RunMap(t, data, target, nil, worldtest.Options{})
		defer stopNext()
		if v, _ := join(
			t,
			next,
			moved[0],
		).Own(p.ID); math.Abs(
			float64(model.YawOf(v.State.HX, v.State.HZ)-into),
		) > 1e-6 {
			t.Fatalf("view on %s %+v, want it arriving facing %v", target.ID, v, into)
		}
	})
}

// Players joining together are checkpointed on different ticks, each once an interval.
func TestCheckpointSweepsAreStaggered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		cps := &worldtest.Checkpoints{}
		inst, cancel := worldtest.RunMap(
			t,
			data,
			worldtest.Town(data),
			cps,
			worldtest.Options{CheckpointInterval: 4 * worldtest.TickInterval},
		)
		defer cancel()
		drain := func() []kernel.CharacterID {
			var out []kernel.CharacterID
			for _, cp := range cps.Drain() {
				out = append(out, cp.ID)
			}
			return out
		}
		saves := map[kernel.CharacterID]int{}
		var joins sync.WaitGroup
		for _, name := range []string{"Ayla", "Robin", "Kai", "Mira"} {
			p := worldtest.NewPlayer(name, x, z)
			saves[p.ID] = 0
			joins.Go(func() {
				if err := inst.Join(context.Background(), p, &worldtest.Sink{}); err != nil {
					t.Error(err)
				}
			})
		}
		joins.Wait()
		synctest.Wait() // the tick that took the joins has finished
		drain()
		for tick := range 8 {
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			got := drain()
			if len(got) != 1 {
				t.Fatalf("tick %d: %d checkpoints, want one player's", tick, len(got))
			}
			saves[got[0]]++
		}
		for id, n := range saves {
			if n != 2 {
				t.Fatalf("%v checkpointed %d times in two intervals", id, n)
			}
		}
	})
}

func TestSlowConsumerIsRemoved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		tr := &transferRecorder{}
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{Transfer: tr})
		defer cancel()
		ayla, robin := worldtest.NewPlayer("Ayla", x, z), worldtest.NewPlayer("Robin", x, z)
		robin.Connection = "c-robin"
		sa, sr := &worldtest.Sink{}, &worldtest.Sink{}
		if err := inst.Join(context.Background(), ayla, sa); err != nil {
			t.Fatal(err)
		}
		if err := inst.Join(context.Background(), robin, sr); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		sr.Refuse()
		time.Sleep(2 * worldtest.TickInterval)
		synctest.Wait()
		found := false
		for _, d := range sa.Deltas() {
			for _, id := range d.Removed {
				found = found || id == robin.ID
			}
		}
		if !found {
			t.Fatal("Ayla was never told that Robin (a slow consumer) left")
		}
		tr.mu.Lock()
		dropped := slices.Clone(tr.dropped)
		tr.mu.Unlock()
		if len(dropped) != 1 || dropped[0] != robin.ID.String()+" c-robin" {
			t.Fatalf("the world heard of drops %v, want Robin's through c-robin, so it forgets the presence", dropped)
		}
		if err := inst.Join(context.Background(), robin, worldtest.Refusing()); err == nil {
			t.Fatal("a join whose sink refuses the snapshot succeeded")
		}
	})
}

func TestReplayMatchesSim(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		p := worldtest.NewPlayer("Ayla", x, z)
		s := &worldtest.Sink{}
		if err := inst.Join(context.Background(), p, s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		snap := s.All()[0].(model.Snapshot)
		state := snap.Players[0].State
		for range 3 { // the join tick itself ran 3 sub-steps with no input
			state = sim.Step(state, sim.Input{}, worldtest.Town(data).Geometry, newPace(data))
		}
		recorded := []sim.Input{
			{
				Right: true,
			},
			{Right: true},
			{Right: true, Jump: true},
			{Right: true},
			{Right: true},
			{},
			{},
			{Left: true},
			{Left: true, Jump: true},
			{Left: true},
			{},
			{},
			{},
			{},
			{},
			{Up: true},
			{},
			{Right: true},
			{Right: true},
			{},
		}
		for i, in := range recorded {
			_ = inst.Input(p.ID, uint32(i+1), in, 0) //nolint:gosec // small test index
			time.Sleep(worldtest.TickInterval)
			synctest.Wait()
			for range 3 {
				state = sim.Step(state, in, worldtest.Town(data).Geometry, newPace(data))
			}
			got, ok := s.Own(p.ID)
			if !ok {
				t.Fatalf("tick %d: no view", i+1)
			}
			if got.State != state {
				t.Fatalf("tick %d: instance %+v, sim %+v", i+1, got.State, state)
			}
			if s.Last().AckSeq != uint32(i+1) { //nolint:gosec // small test index
				t.Fatalf("tick %d: ack %d", i+1, s.Last().AckSeq)
			}
		}
	})
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// One who joins and leaves in the tick another joins is never left on the joiner's screen, on the town, sent whole, or on a region, cut into cells: whoever the joiner is shown, they're told went (from a module test's flake, where a whole map's snapshot showed her and no frame took her off).
func TestOneWhoLeavesInTheTickAnotherJoinsIsntLeftOnTheirScreen(t *testing.T) {
	data := worldtest.LoadData(t)
	region, _ := data.Map("test_region")
	for _, m := range []*gamedata.Map{worldtest.Town(data), region} {
		t.Run(m.ID, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x, z := 124.0, 80.0
				if m != region {
					x, z = worldtest.TownSpawn(t, data)
				}
				inst, cancel := worldtest.RunMap(t, data, m, nil, worldtest.Options{})
				defer cancel()
				ayla, robin := worldtest.NewPlayer("Ayla", x, z), worldtest.NewPlayer("Robin", x+3, z)
				ayla.Connection = "c-1"
				sr := &worldtest.Sink{}
				joins := make(chan error, 2)
				go func() { joins <- inst.Join(context.Background(), ayla, &worldtest.Sink{}) }()
				synctest.Wait()
				go func() { joins <- inst.Join(context.Background(), robin, sr) }()
				synctest.Wait()
				_ = inst.Leave(ayla.ID, "c-1", nil) // all three in the next tick's inbox
				time.Sleep(3 * worldtest.TickInterval)
				synctest.Wait()
				for range 2 {
					if err := <-joins; err != nil {
						t.Fatal(err)
					}
				}
				isAyla := func(v model.PlayerView) bool { return v.ID == ayla.ID }
				shown, gone := false, false
				for _, e := range sr.All() {
					switch e := e.(type) {
					case model.Snapshot:
						shown = shown || slices.ContainsFunc(e.Players, isAyla)
					case worldtest.Delta:
						shown = shown || slices.ContainsFunc(e.Players, isAyla)
						gone = gone || slices.Contains(e.Removed, ayla.ID)
					}
				}
				if shown && !gone {
					t.Fatal("Robin was shown Ayla, who left in the tick he joined, and never told she went")
				}
			})
		})
	}
}

// A Leave and a rejoin in one tick leave the player on everyone's screen: the Delta lists them, not as removed.
func TestALeaveAndARejoinInOneTickKeepThePlayerShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		x, z := worldtest.TownSpawn(t, data)
		inst, cancel := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{})
		defer cancel()
		ayla, robin := worldtest.NewPlayer("Ayla", x, z), worldtest.NewPlayer("Robin", x+3, z)
		ayla.Connection = "c-1"
		join(t, inst, ayla)
		sr := join(t, inst, robin)
		before := len(sr.All())
		_ = inst.Leave(ayla.ID, "c-1", nil)
		ayla.Connection = "c-2"
		joined := make(chan error, 1)
		go func() { joined <- inst.Join(context.Background(), ayla, &worldtest.Sink{}) }()
		synctest.Wait()
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		if err := <-joined; err != nil {
			t.Fatal(err)
		}
		shown := false
		for _, e := range sr.All()[before:] {
			d, ok := e.(worldtest.Delta)
			if !ok {
				continue
			}
			if slices.Contains(d.Removed, ayla.ID) {
				t.Fatalf("Robin was told Ayla left: %+v", d)
			}
			shown = shown || slices.ContainsFunc(d.Players, func(v model.PlayerView) bool { return v.ID == ayla.ID })
		}
		if !shown {
			t.Fatal("Robin was not shown Ayla after the rejoin")
		}
	})
}

// newPace is the movement of a new warrior, whose 7 AGI walks 1.01 times the sheet's pace.
func newPace(data *gamedata.Data) sim.Params { return data.Movement().Faster(sim.SpeedFactor(0.01)) }
