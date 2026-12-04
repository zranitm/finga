package e2e_test

import (
	"math"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
	"finga/test/e2etest"
)

// climbing.md sections 2 and 5: a player walking east into a plateau's face from its foot grabs on after 0.3 s of pushing, climbs it at 2 m/s up to its edge, and is pulled up onto the plateau over 0.4 s: judged by the world's ticks, from the first frame that shows the climb to the first that shows them standing on top.
func TestAPlayerWalkingIntoACliffsFaceClimbsItToItsTop(t *testing.T) {
	t.Parallel()
	edge := e2etest.EdgeSpotOf(t)
	s := newStack(t)
	token, id := s.CreateCharacter(t, "scaler", "Scaler", "warrior")
	s.Place(t, id, "test_region", edge.Foot, 134, 0) // out of every mob's sight
	l, _ := s.Hello(t, token, id)
	rec := l.Sights()
	east := &clientv1.Input{Right: true}
	var grabbedAt, toppedAt uint64
	l.During(40*time.Second, func(m wsconn.Message) bool {
		rec.Take(m)
		v, ok := rec.Last()
		if !ok {
			return false
		}
		if v.Cl && grabbedAt == 0 {
			grabbedAt = v.Tick
		}
		if grabbedAt != 0 && v.Standing() && v.Y > edge.Plateau-0.05 {
			toppedAt = v.Tick
		}
		return toppedAt != 0
	}, nil, func() error { return l.Input(east) })
	if grabbedAt == 0 || toppedAt == 0 {
		last, _ := rec.Last()
		t.Fatalf("grabbed at tick %d, on top at tick %d; the last frame %+v", grabbedAt, toppedAt, last)
	}
	// 5 m at 2 m/s and the pull up's 0.4 s, within a quarter and the walk's ticks
	want := (edge.Plateau-edge.Ground)/2 + 0.4
	got := float64(toppedAt-grabbedAt) / float64(l.TickHz)
	if math.Abs(got-want) > want/4+1/float64(l.TickHz) {
		t.Fatalf("from the first frame climbing to the first on top took %.2f s of ticks; want about %.2f s", got, want)
	}
	for i := 1; i < len(rec.All); i++ { // the climb never goes down while it is pushed up
		if a, b := rec.All[i-1], rec.All[i]; a.Cl && b.Cl && b.Y < a.Y-1e-9 {
			t.Fatalf("frame at tick %d is lower than the one before (%.3f m, then %.3f m) while climbing", b.Tick, a.Y, b.Y)
		}
	}
}

// flight.md sections 2 and 3: a player who walks west off a plateau's edge, jumping, passes over its face and the wings open by themselves with no beat spent; they sink to the foot instead of falling.
func TestAJumpOffAPlateausEdgeOpensTheWings(t *testing.T) {
	t.Parallel()
	edge := e2etest.EdgeSpotOf(t)
	s := newStack(t)
	token, id := s.CreateCharacter(t, "glider", "Glider", "warrior")
	s.Place(t, id, "test_region", edge.From, 134, 0)
	l, _ := s.Hello(t, token, id)
	rec := l.Sights()
	west := &clientv1.Input{Left: true, Jump: true} // a held jump key, which jumps again on landing and beats nothing in the air
	flew := 0
	l.During(40*time.Second, func(m wsconn.Message) bool {
		rec.Take(m)
		v, ok := rec.Last()
		if !ok {
			return false
		}
		if v.Flying {
			flew++
		}
		return flew > 0 && v.Standing() && v.Y < edge.Plateau-3
	}, nil, func() error { return l.Input(west) })
	last, _ := rec.Last()
	if flew < 3 || !last.Standing() || last.Y > edge.Plateau-3 {
		t.Fatalf("flying in %d frames, the last frame %+v; want it off the plateau, flying, and down at its foot", flew, last)
	}
	for _, v := range rec.All {
		if v.Flying && v.Beats != 0 {
			t.Fatalf("flying with %d beats at tick %d; want the wings opened by themselves, no beat spent", v.Beats, v.Tick)
		}
	}
}

// flight.md section 2: a jump and a press of jump in the air each at the top of the last rise beat the wings, three times; the feet never rise more than 5.5 m over the ground they left; then an attack in flight dives straight down and lands: judged by the frames' own views.
func TestWingbeatsStopAtTheCeilingAndAnAttackDives(t *testing.T) {
	t.Parallel()
	edge := e2etest.EdgeSpotOf(t)
	s := newStack(t)
	token, id := s.CreateCharacter(t, "flier", "Flier", "warrior")
	s.Place(t, id, "test_region", edge.Foot, 134, 0) // level ground out of every mob's sight
	l, _ := s.Hello(t, token, id)
	rec := l.Sights()
	frame, dove := 0, false
	l.During(40*time.Second, func(m wsconn.Message) bool {
		rec.Take(m)
		v, ok := rec.Last()
		return ok && dove && v.Standing() && v.Y < edge.Ground+0.05
	}, nil, func() error {
		frame++
		v, ok := rec.Last()
		switch {
		case ok && v.Beats >= 3 && v.Flying && !dove:
			dove = true
			return l.Attack(0)
		case ok && v.Beats >= 3:
			return l.Input(&clientv1.Input{}) // the dive moves nothing and the keys are idle
		}
		return l.Input(&clientv1.Input{Jump: frame%4 == 1}) // a press, then three frames' release: each press comes at the top of the last rise
	})
	most, beats, plunged := 0.0, int32(0), false
	for _, v := range rec.All {
		most, beats, plunged = max(most, v.Y-edge.Ground), max(beats, v.Beats), plunged || v.Plunging
	}
	last, _ := rec.Last()
	if beats != 3 || !plunged || !last.Standing() || most > 5.5+0.05 || most < 3 {
		t.Fatalf("beats %d, the highest %.2f m over the ground, dived %v, the last frame %+v; want three beats under the 5.5 m ceiling, then a dive down to standing", beats, most, plunged, last)
	}
}
