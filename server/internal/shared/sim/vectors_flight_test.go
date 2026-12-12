package sim_test

import "finga/internal/shared/sim"

// winged is params with movement.yaml's sprint and flight (flight.md section 4).
var winged = func() sim.Params {
	p := sprinting
	p.Flight = sim.Flight{Beats: 3, Beat: 9.9, Ceiling: 5.5, Sink: 2, Open: 4, Plunge: 25}
	return p
}()

var (
	hop         = sim.Input{Jump: true}
	hopEast     = sim.Input{Jump: true, Right: true}
	hopWest     = sim.Input{Jump: true, Left: true}
	threeBeats  = []any{hop, 1, still, 19, hop, 1, still, 15, hop, 1, still, 15, hop, 1, still, 15}
	plateauEdge = 10.0
)

// plateau is flat ground 8 m up west of x 10 and at 0 east of 11, its face the cells between, marked as the generator marks a raised cliff's.
func plateau() sim.Geometry {
	g := ground(40, 12, 1, func(x, _ float64) float64 {
		if x <= plateauEdge {
			return 8
		}
		return 0
	})
	t := &g.Terrain
	t.Face = make([]bool, t.NX*t.NZ)
	for iz := range t.NZ {
		t.Face[iz*t.NX+int(plateauEdge)] = true
		t.Face[iz*t.NX+int(plateauEdge)+1] = true
	}
	return g
}

// walled is flat ground with the ring's wall from x 14 east, a barrier at any height.
func walled() sim.Geometry {
	g := ground(30, 12, 1, func(_, _ float64) float64 { return 0 })
	t := &g.Terrain
	t.Barrier = make([]bool, t.NX*t.NZ)
	for iz := range t.NZ {
		for ix := 14; ix < t.NX; ix++ {
			t.Barrier[iz*t.NX+ix] = true
		}
	}
	return g
}

// flightScenarios are flight.md sections 2 to 4's: wingbeats in the air, the glide, the ceiling, a high place opening the wings, the ring and a cliff's face, the plunge and what folds the wings.
func flightScenarios() []vector {
	with := func(v vector) vector { v.Params = winged; return v }
	beatsThen := func(more ...any) []inputRun { return runs(append(append([]any{}, threeBeats...), more...)...) }
	return []vector{
		with(
			vector{
				Name:     "flight-three-beats",
				Notes:    "A jump, then three presses of jump in the air each at the top of the last rise, each a wingbeat of about 1.2 m, and a fourth that spends nothing: it comes down.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs:   beatsThen(hop, 1, still, 200),
			},
		),
		with(
			vector{
				Name:     "flight-press-too-early",
				Notes:    "A press while the body still rises faster than a beat lifts does nothing and spends no beat; the jump runs its arc and lands.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs:   runs(hop, 1, still, 1, hop, 1, still, 100),
			},
		),
		with(
			vector{
				Name:     "flight-held-jump",
				Notes:    "A jump key held through the rise is a hold, not a press: no wingbeat, and on landing it jumps again as it does today.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs:   runs(hop, 80, still, 20),
			},
		),
		with(
			vector{
				Name:     "flight-glide",
				Notes:    "After three beats, east held: it moves at the sprint's 8 m/s, sinks at 2 m/s at most, and lands.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs:   beatsThen(east, 200, still, 10),
			},
		),
		with(
			vector{
				Name:     "flight-ceiling",
				Notes:    "Three beats each at the top of the last rise would lift the feet to about 5.9 m: the ceiling stops them at 5.5 m over the ground they left.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs:   beatsThen(still, 200),
			},
		),
		{
			Name:        "flight-faster",
			Notes:       "The glide at 1.5 times the pace: a beat rises as high and the slope is kept, so it lands in 1/1.5 of the time.",
			Params:      winged,
			SpeedFactor: 1.5,
			Geometry:    long(),
			Start:       standing(6, 0, 6),
			Inputs:      beatsThen(east, 140, still, 10),
		},
		with(
			vector{
				Name:     "flight-off-plateau",
				Notes:    "A jump east off a plateau 8 m up: the body is above the cliff face's highest sample, so it passes into the face, the ground falls away, the wings open by themselves with no beat spent, and it sinks to the foot.",
				Geometry: plateau(),
				Start:    standing(8, 8, 6),
				Inputs:   runs(east, 6, hopEast, 1, east, 330, still, 10),
			},
		),
		with(
			vector{
				Name:     "flight-walk-off-plateau",
				Notes:    "Walking off the plateau's edge is stopped at the face as today: a body on the ground never enters it.",
				Geometry: plateau(),
				Start:    standing(8, 8, 6),
				Inputs:   runs(east, 60, still, 5),
			},
		),
		with(
			vector{
				Name:     "flight-face-shuts-from-below",
				Notes:    "A jump west at the face from the foot, its feet never at the face's highest sample: it is stopped at the face as today, and lands at its foot.",
				Geometry: plateau(),
				Start:    standing(14, 0, 6),
				Inputs:   runs(hopWest, 1, west, 90, still, 5),
			},
		),
		with(
			vector{
				Name:     "flight-ring-wall",
				Notes:    "Three beats then east at the ring's wall: it stops there at any height, and sinks to the ground at the wall's foot.",
				Geometry: walled(),
				Start:    standing(6, 0, 6),
				Inputs:   beatsThen(east, 120, still, 100),
			},
		),
		with(
			vector{
				Name:     "flight-plunge",
				Notes:    "An attack pressed in flight: the wings fold and it dives straight down at 25 m/s, the keys moving nothing, and lands.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs: append(
					beatsThen(east, 20),
					inputRun{Input: east, Repeat: 1, Plunges: true},
					inputRun{Input: east, Repeat: 30},
					inputRun{Input: still, Repeat: 5},
				),
			},
		),
		with(
			vector{
				Name:     "flight-ends-on-skill",
				Notes:    "A skill pressed in flight ends it: the body falls the rest of the way at the normal fall speed.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs: append(
					beatsThen(east, 20),
					inputRun{Input: east, Repeat: 100, EndsFlight: true},
					inputRun{Input: still, Repeat: 5},
				),
			},
		),
		with(
			vector{
				Name:     "flight-combat-folds",
				Notes:    "Entering combat folds the wings from the next sub-step: stepped with no flight, the body falls at the normal fall speed.",
				Geometry: long(),
				Start:    standing(6, 0, 6),
				Inputs: append(
					beatsThen(east, 20),
					inputRun{Input: east, Repeat: 100, Fighting: true},
					inputRun{Input: still, Repeat: 5},
				),
			},
		),
		{
			Name:     "flight-never-without-params",
			Notes:    "The zero Flight never flies: presses in the air do nothing, as in a match or a place below.",
			Params:   sprinting,
			Geometry: long(),
			Start:    standing(6, 0, 6),
			Inputs:   beatsThen(still, 200),
		},
	}
}
