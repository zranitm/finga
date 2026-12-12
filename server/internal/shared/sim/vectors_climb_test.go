package sim_test

import (
	"math"
	"testing"

	"finga/internal/shared/sim"
)

// climbing is params with movement.yaml's sprint and climb (climbing.md section 5).
var climbing = func() sim.Params {
	p := sprinting
	p.Climb = sim.Climb{Grab: 0.3, Speed: 2, Above: 2.2, Mantle: 0.4}
	return p
}()

// rocks is flat ground with a climbable pillar at (6, 6), a climbable box 2 m square at (9, 6), a low rock a jump clears, and a tree trunk that isn't climbable, each 4 m but the rock.
func rocks() sim.Geometry {
	g := ground(16, 12, 4, func(_, _ float64) float64 { return 0 })
	g.Cylinders = []sim.Cylinder{
		{X: 6, Z: 6, Radius: 0.5, Top: 4, Climb: true},
		{X: 2, Z: 6, Radius: 0.5, Top: 1.5, Climb: true},
		{X: 13, Z: 6, Radius: 0.5, Top: 4},
	}
	g.Boxes = []sim.Box{{X: 9, Z: 6, HalfW: 1, HalfD: 1, UX: 1, Top: 4, Climb: true}}
	return g
}

var intoPillar = standing(6, 0, 4.5)

// sloped is a face that rises 8 m over 6 m, a rise of 1.3 a metre, from x 16 to x 10, its cells marked.
func sloped() sim.Geometry {
	g := ground(30, 12, 1, func(x, _ float64) float64 { return 8 * max(0, min((16-x)/6, 1)) })
	t := &g.Terrain
	t.Face = make([]bool, t.NX*t.NZ)
	for iz := range t.NZ {
		for ix := 10; ix <= 16; ix++ {
			t.Face[iz*t.NX+ix] = true
		}
	}
	return g
}

// lipped is a slope that keeps rising past the last cell its face marks: 8 m over 6 m from x 12 to 6, the cells from x 9 to 12 marked, so the climber meets the face's end before the ground's top.
func lipped() sim.Geometry {
	g := ground(30, 12, 1, func(x, _ float64) float64 { return 8 * max(0, min((12-x)/6, 1)) })
	t := &g.Terrain
	t.Face = make([]bool, t.NX*t.NZ)
	for iz := range t.NZ {
		for ix := 10; ix <= 11; ix++ {
			t.Face[iz*t.NX+ix] = true
		}
	}
	return g
}

// shortMarked is a slope that reaches its top a metre past the last cell its face marks: 8 m over 6 m from x 20 to 14, the cells from x 15 to 20 marked, so a long sub-step carries the climber past the marks before its feet are up.
func shortMarked() sim.Geometry {
	g := ground(40, 12, 1, func(x, _ float64) float64 { return 8 * max(0, min((20-x)/6, 1)) })
	t := &g.Terrain
	t.Face = make([]bool, t.NX*t.NZ)
	for iz := range t.NZ {
		for ix := 15; ix <= 20; ix++ {
			t.Face[iz*t.NX+ix] = true
		}
	}
	return g
}

// house is a climbable box 6 m long and 4 m across at (9, 6), its walls 3 m tall and a gable rising to a ridge along its length at 5 m.
func house() sim.Geometry {
	g := ground(16, 12, 4, func(_, _ float64) float64 { return 0 })
	g.Boxes = []sim.Box{{X: 9, Z: 6, HalfW: 3, HalfD: 2, UX: 1, Top: 5, Eaves: 3, Roof: true, Climb: true}}
	return g
}

// raisedHouse is house on ground 5 m up: its top and eaves are heights over the sea as the bake writes them, the ridge at 10 m and the walls ending at 8.
func raisedHouse() sim.Geometry {
	g := ground(16, 12, 4, func(_, _ float64) float64 { return 5 })
	g.Boxes = []sim.Box{{X: 9, Z: 6, HalfW: 3, HalfD: 2, UX: 1, Top: 10, Eaves: 8, Roof: true, Climb: true}}
	return g
}

// sunkenHouse is house on ground 6 m below the sea: its ridge at -1 and its eaves at -3, both under 0, so a roof is told from a flat top by its flag and not by its eaves' value.
func sunkenHouse() sim.Geometry {
	g := ground(16, 12, 4, func(_, _ float64) float64 { return -6 })
	g.Boxes = []sim.Box{{X: 9, Z: 6, HalfW: 3, HalfD: 2, UX: 1, Top: -1, Eaves: -3, Roof: true, Climb: true}}
	return g
}

// ringWall is a terrace's steep side marked as the ring is: a wall at any height, no face.
func ringWall() sim.Geometry {
	g := terrace(8, 0, 12)
	g.Terrain.Barrier, g.Terrain.Face = g.Terrain.Face, nil
	return g
}

// terrace is a plateau up to the west of x 10 and at 0 east of 11, height up, its face the cells between marked from z zFrom to zTo, where a cliff's face is.
func terrace(height, zFrom, zTo float64) sim.Geometry {
	g := ground(30, 12, 1, func(x, _ float64) float64 {
		if x <= 10 {
			return height
		}
		return 0
	})
	t := &g.Terrain
	t.Face = make([]bool, t.NX*t.NZ)
	for iz := int(zFrom); iz <= int(zTo); iz++ {
		t.Face[iz*t.NX+10] = true
		t.Face[iz*t.NX+11] = true
	}
	return g
}

// abutting is rocks with a second box standing out in front of the first's south face, a body's width off it.
func abutting() sim.Geometry {
	g := rocks()
	g.Boxes = append(g.Boxes, sim.Box{X: 11.5, Z: 4.5, HalfW: 1, HalfD: 0.5, UX: 1, Top: 4, Climb: true})
	return g
}

// shore is a pillar at (5.5, 6) with deep water from x 6 east.
func shore() sim.Geometry {
	g := ground(16, 12, 1, func(_, _ float64) float64 { return 0 })
	g.Terrain.Barrier = make([]bool, g.Terrain.NX*g.Terrain.NZ)
	for iz := range g.Terrain.NZ {
		for ix := 7; ix < g.Terrain.NX; ix++ {
			g.Terrain.Barrier[iz*g.Terrain.NX+ix] = true
		}
	}
	g.Cylinders = []sim.Cylinder{{X: 5.5, Z: 6, Radius: 0.5, Top: 4, Climb: true}}
	return g
}

// overWater is a climbable box 4 m long whose top reaches over deep water from x 6: its west face is on dry ground, and a pull up onto it would end in a wall cell.
func overWater() sim.Geometry {
	g := ground(16, 12, 1, func(_, _ float64) float64 { return 0 })
	g.Terrain.Barrier = make([]bool, g.Terrain.NX*g.Terrain.NZ)
	for iz := range g.Terrain.NZ {
		for ix := 6; ix < g.Terrain.NX; ix++ {
			g.Terrain.Barrier[iz*g.Terrain.NX+ix] = true
		}
	}
	g.Boxes = []sim.Box{{X: 7, Z: 6, HalfW: 2, HalfD: 2, UX: 1, Top: 4, Climb: true}}
	return g
}

// crated is a box with a crate standing on its top where a pull up would end.
func crated() sim.Geometry {
	g := rocks()
	g.Boxes = append(g.Boxes, sim.Box{X: 9, Z: 5.6, HalfW: 0.3, HalfD: 0.3, UX: 1, Top: 5})
	return g
}

// climbingWinged is climbing with flight's wings, which a push off may open.
var climbingWinged = func() sim.Params {
	p := climbing
	p.Flight = sim.Flight{Beats: 3, Beat: 9.9, Ceiling: 5.5, Sink: 2, Open: 4, Plunge: 25}
	return p
}()

// climbScenarios are climbing.md section 8's: the grab after 0.3 s of pushing and not before, what is not climbed, up, down and along, the pull up, the push off, and what lets go.
func climbScenarios() []vector {
	with := func(v vector) vector { v.Params = climbing; return v }
	up, down := sim.Input{Up: true}, sim.Input{Down: true}
	return []vector{
		with(
			vector{
				Name:     "climb-grab-cylinder",
				Notes:    "Walking north into a pillar 4 m tall: after 0.3 s of pushing the body grabs on, faces it, and climbs at 2 m/s while the key is held.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   runs(up, 90, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-brush-past",
				Notes:    "A push into the pillar of 10 sub-steps, then a step away: under the grab's 0.3 s, so no grab.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   runs(up, 14, down, 20, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-push-just-short",
				Notes:    "Touching the pillar and pushing 17 sub-steps, a sub-step under the grab's 0.3 s: no grab.",
				Geometry: rocks(),
				Start:    standing(6, 0, 5.125),
				Inputs:   runs(up, 17, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-push-just-enough",
				Notes:    "Touching the pillar and pushing 18 sub-steps, the grab's 0.3 s: it grabs on.",
				Geometry: rocks(),
				Start:    standing(6, 0, 5.125),
				Inputs:   runs(up, 18, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-along-into-box",
				Notes:    "Along a box's south face into a second box standing out in front of it: the body stops at the touch, and stays on the wall.",
				Geometry: abutting(),
				Start:    standing(9, 0, 4.625),
				Inputs:   runs(up, 78, sim.Input{Right: true}, 120, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-along-toward-water",
				Notes:    "Along a pillar toward deep water: the body stops where the next step would stand in a wall cell, and stays on the wall.",
				Geometry: shore(),
				Start:    standing(5.5, 0, 4.5),
				Inputs:   runs(up, 78, sim.Input{Right: true}, 30, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-mantle-into-wall",
				Notes:    "Up a box's west face to its top, which reaches over deep water: the pull up would end in a wall cell, so it is refused and the body stays at the edge, hanging.",
				Geometry: overWater(),
				Start:    standing(4.625, 0, 6),
				Inputs:   runs(sim.Input{Right: true}, 160, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-mantle-blocked",
				Notes:    "Up a box to its top where a crate stands on the spot a pull up ends: no room, so the body stays at the edge, hanging.",
				Geometry: crated(),
				Start:    standing(9, 0, 4.625),
				Inputs:   runs(up, 150, still, 40),
			},
		),
		{
			Name:     "climb-push-off-beats",
			Notes:    "A push off the wall, then three presses of jump in the air: the beats stop at the ceiling counted from the height it pushed off at.",
			Params:   climbingWinged,
			Geometry: rocks(),
			Start:    intoPillar,
			Inputs: runs(
				up,
				60,
				sim.Input{Jump: true},
				1,
				still,
				6,
				sim.Input{Jump: true},
				1,
				still,
				14,
				sim.Input{Jump: true},
				1,
				still,
				14,
				sim.Input{Jump: true},
				1,
				still,
				100,
			),
		},
		with(
			vector{
				Name:  "climb-face-up",
				Notes: "Walking west into a terrace's face 8 m high: after 0.3 s of pushing the body grabs on, climbs the face at 2 m/s, is pulled up over its edge, and stands on the terrace 0.6 m in from it.",
				Geometry: terrace(
					8,
					0,
					12,
				),
				Start:  standing(14, 0, 6),
				Inputs: runs(sim.Input{Left: true}, 296, still, 40),
			},
		),
		with(
			vector{
				Name:  "climb-face-back-terrace",
				Notes: "Up a terrace's face and pulled up, then the body fights and pushes back toward the face for a second: it stays on top, the pull up having ended clear of the face's cells.",
				Geometry: terrace(
					8,
					0,
					12,
				),
				Start: standing(14, 0, 6),
				Inputs: []inputRun{
					{Input: sim.Input{Left: true}, Repeat: 296},
					{Input: still, Repeat: 40},
					{Input: sim.Input{Right: true}, Repeat: 90, Fighting: true},
				},
			},
		),
		with(
			vector{
				Name:     "climb-face-back-slope",
				Notes:    "The same up a face that rises 8 m over 6 m: the pull up ends clear of every cell the face marks, and a body pushing back toward it, fighting, stays on top.",
				Geometry: sloped(),
				Start:    standing(17, 0, 6),
				Inputs: []inputRun{
					{Input: sim.Input{Left: true}, Repeat: 300},
					{Input: still, Repeat: 40},
					{Input: sim.Input{Right: true}, Repeat: 90, Fighting: true},
				},
			},
		),
		with(
			vector{
				Name:     "climb-face-lip",
				Notes:    "A slope that keeps rising past the last cell its face marks: the climber, over the face's last cell with the ground still below the top, goes on up past the cells before it lets go, never let go standing in a face cell.",
				Geometry: lipped(),
				Start:    standing(14, 0, 6),
				Inputs:   runs(sim.Input{Left: true}, 330, still, 40),
			},
		),
		with(
			vector{
				Name:  "climb-face-walk-up",
				Notes: "A body standing in a face's cell, let go mid-face and in combat, walks into the face for two seconds: the face is steeper than a walk climbs, so it never gets up onto the top.",
				Geometry: terrace(
					8,
					0,
					12,
				),
				Start:  standing(10.9, 3, 6),
				Inputs: []inputRun{{Input: sim.Input{Left: true}, Repeat: 120, Fighting: true}},
			},
		),
		with(
			vector{
				Name:     "climb-face-ring",
				Notes:    "Steep ground marked as a wall, as the ring or a river bank is, carries no face mark: pushing into it never grabs.",
				Geometry: ringWall(),
				Start:    standing(14, 0, 6),
				Inputs:   runs(sim.Input{Left: true}, 90, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-face-slope",
				Notes:    "A face that rises 8 m over 6 m: the climber follows the slope, its feet on the ground all the way up, and is pulled up over the edge from there.",
				Geometry: sloped(),
				Start:    standing(17, 0, 6),
				Inputs:   runs(sim.Input{Left: true}, 300, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-roof-long-side",
				Notes:    "Up a house's long side to its ridge: the climb is a wall up to the 5 m ridge, and the pull up comes out on the ridge line across the roof, standing.",
				Geometry: house(),
				Start:    standing(9, 0, 3.625),
				Inputs:   runs(up, 169, still, 40),
			},
		),
		{
			Name:        "climb-roof-pace-ridge",
			Notes:       "Up a house's long side at 1.09 times the pace: the sub-step that reaches the ridge ends the climb standing on the ridge line at the ridge's height, as at any pace, and the keys let go there.",
			Params:      climbing,
			SpeedFactor: 1.09,
			Geometry:    house(),
			Start:       standing(9, 0, 3.625),
			Inputs:      runs(sim.Input{Up: true}, 169, still, 40),
		},
		with(
			vector{
				Name:     "climb-roof-raised",
				Notes:    "A house on ground 5 m up, its eaves and ridge measured from sea level as the bake writes them: pushing into the long wall stops at it and grabs, the climb keeps the feet on the roof, and the pull up ends standing on the ridge at 10 m.",
				Geometry: raisedHouse(),
				Start:    standing(9, 5, 3.625),
				Inputs:   runs(up, 169, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-roof-sunken",
				Notes:    "A house on ground 6 m below the sea, its eaves at -3 and ridge at -1: the roof is a roof though its eaves are under 0, and the climb up the long wall ends standing on the ridge.",
				Geometry: sunkenHouse(),
				Start:    standing(9, -6, 3.625),
				Inputs:   runs(up, 169, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-roof-gable-end",
				Notes:    "Up a house's gable end: the pull up comes out 0.6 m in from the end, on the ridge.",
				Geometry: house(),
				Start:    standing(5.625, 0, 6),
				Inputs:   runs(sim.Input{Right: true}, 170, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-roof-gable-end-off-centre",
				Notes:    "Up a house's gable end a metre off its middle: the wall's top there is the gable's edge, and from it the climber follows the edge in toward the ridge, never above the triangle, and is pulled up onto the ridge.",
				Geometry: house(),
				Start:    standing(5.625, 0, 7),
				Inputs:   runs(sim.Input{Right: true}, 200, still, 50),
			},
		),
		with(
			vector{
				Name:     "climb-roof-ridge-walk",
				Notes:    "Walking east along the ridge: the ground on a roof follows its top, flat along the ridge, so the body stays on it.",
				Geometry: house(),
				Start:    standing(9, 0, 3.625),
				Inputs:   runs(up, 169, still, 30, sim.Input{Right: true}, 20, still, 10),
			},
		),
		with(
			vector{
				Name:     "climb-roof-fall-off",
				Notes:    "Walking south off the ridge onto the roof's slope, steeper than a walk climbs: the body falls and slides down it, never glued to it, and walking back up it is refused.",
				Geometry: house(),
				Start:    standing(9, 0, 3.625),
				Inputs:   runs(up, 169, still, 30, down, 40, up, 20, still, 40),
			},
		),
		{
			Name:        "climb-face-pace-lip",
			Notes:       "A slope whose face marks end a metre short of its top, climbed at 1.09 times the pace: a long sub-step carries the body past the last mark with its feet at the top, and the climb ends in the pull up, onto ground with room, as at any pace.",
			Params:      climbing,
			SpeedFactor: 1.09,
			Geometry:    shortMarked(),
			Start:       standing(21, 0, 6),
			Inputs:      runs(sim.Input{Left: true}, 400, still, 40),
		},
		with(
			vector{
				Name:  "climb-face-low",
				Notes: "A terrace's face 2 m tall, under the 2.2 m a jump reaches: pushing into it never grabs.",
				Geometry: terrace(
					2,
					0,
					12,
				),
				Start:  standing(14, 0, 6),
				Inputs: runs(sim.Input{Left: true}, 90, still, 5),
			},
		),
		with(
			vector{
				Name:  "climb-face-along",
				Notes: "Up the face, then north along it: along the contour to where the face's marks end, and no farther.",
				Geometry: terrace(
					8,
					2,
					8,
				),
				Start:  standing(14, 0, 5),
				Inputs: runs(sim.Input{Left: true}, 90, up, 200, still, 5),
			},
		),
		with(
			vector{
				Name:  "climb-face-down",
				Notes: "Up the face for a second, then the key away from it climbs down, and the ground ends the climb.",
				Geometry: terrace(
					8,
					0,
					12,
				),
				Start:  standing(14, 0, 6),
				Inputs: runs(sim.Input{Left: true}, 90, sim.Input{Right: true}, 200, still, 5),
			},
		),
		with(
			vector{
				Name:  "climb-face-push-off",
				Notes: "A press of jump on the face pushes off downhill with a jump's rise.",
				Geometry: terrace(
					8,
					0,
					12,
				),
				Start:  standing(14, 0, 6),
				Inputs: runs(sim.Input{Left: true}, 90, sim.Input{Jump: true}, 1, still, 60),
			},
		),
		with(vector{
			Name:  "climb-face-combat",
			Notes: "A body in combat never grabs a face.",
			Geometry: terrace(
				8,
				0,
				12,
			),
			Start:  standing(14, 0, 6),
			Inputs: []inputRun{{Input: sim.Input{Left: true}, Repeat: 90, Fighting: true}},
		}),
		with(
			vector{
				Name:     "climb-low-top",
				Notes:    "A rock 1.5 m tall, under the 2.2 m a jump reaches: pushing into it never grabs.",
				Geometry: rocks(),
				Start:    standing(2, 0, 4.5),
				Inputs:   runs(up, 60, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-not-climbable",
				Notes:    "A tall solid the kit marks not climbable, as a trunk: pushing into it never grabs.",
				Geometry: rocks(),
				Start:    standing(13, 0, 4.5),
				Inputs:   runs(up, 60, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-down",
				Notes:    "Climbing 1 s up the pillar, then the key away from it climbs down at the same speed, and the foot ends the climb on the ground.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   runs(up, 78, down, 100, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-along-box",
				Notes:    "Up the box's south face, then right: east along the face, round the corner onto the east side, the body kept a radius off it.",
				Geometry: rocks(),
				Start:    standing(9, 0, 4.625),
				Inputs:   runs(up, 78, sim.Input{Right: true}, 120, still, 5),
			},
		),
		with(
			vector{
				Name:     "climb-mantle-box",
				Notes:    "Up the box's south face to its top: the feet reach 4 m, and over 0.4 s the body is pulled up onto it, 0.6 m in from its edge, standing.",
				Geometry: rocks(),
				Start:    standing(9, 0, 4.625),
				Inputs:   runs(up, 150, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-mantle-cylinder",
				Notes:    "Up the pillar to its top: a pillar half a metre across is pulled onto its middle, standing on it.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   runs(up, 160, still, 40),
			},
		),
		with(
			vector{
				Name:     "climb-push-off",
				Notes:    "A press of jump on the wall pushes off: away from it at the walk speed for 0.2 s, with a jump's rise, and the body falls.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   runs(up, 78, sim.Input{Jump: true}, 1, still, 60),
			},
		),
		with(
			vector{
				Name:     "climb-held-lets-go",
				Notes:    "A status holding the body on the wall lets go: it falls to the ground.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs: append(
					runs(up, 78),
					inputRun{Input: up, Repeat: 5, Held: 20},
					inputRun{Input: still, Repeat: 60},
				),
			},
		),
		with(
			vector{
				Name:     "climb-ends-on-press",
				Notes:    "An attack or skill pressed lets go from the next input, and the body falls from the wall.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   append(runs(up, 78), inputRun{Input: up, Repeat: 60, EndsClimb: true}),
			},
		),
		with(
			vector{
				Name:     "climb-combat",
				Notes:    "A body in combat steps with no climb: pushing into the pillar never grabs.",
				Geometry: rocks(),
				Start:    intoPillar,
				Inputs:   []inputRun{{Input: up, Repeat: 60, Fighting: true}},
			},
		),
		{
			Name:        "climb-faster",
			Notes:       "The climb at 1.5 times the pace: the grab and the pull up take 1/1.5 as long, the climb goes 1.5 times as fast.",
			Params:      climbing,
			SpeedFactor: 1.5,
			Geometry:    rocks(),
			Start:       intoPillar,
			Inputs:      runs(up, 150, still, 5),
		},
		{
			Name:     "climb-never-without-params",
			Notes:    "The zero Climb never climbs: pushing into the pillar only stops at it.",
			Params:   sprinting,
			Geometry: rocks(),
			Start:    intoPillar,
			Inputs:   runs(up, 90, still, 5),
		},
	}
}

// A climber on a sloped face keeps its feet on the ground under it all the way up, and a pull up from there stays a short step.
func TestAClimberFollowsASlopedFace(t *testing.T) {
	var slope vector
	for _, v := range climbScenarios() {
		if v.Name == "climb-face-slope" {
			slope = v
		}
	}
	states, g := replay(slope), slope.Geometry
	climbing, highest, touched := 0, 0.0, false
	for i, s := range states {
		if s.Climb.Kind == 3 && s.Climb.Mantle == 0 {
			climbing++
			highest = max(highest, s.Y)
			off := math.Abs(s.Y - g.Terrain.Height(s.X, s.Z))
			touched = touched ||
				s.X < 16 && off <= 0.1 // it closes on the slope from the flat run in front of it, at the climb's pace
			if touched && off > 0.1 {
				t.Fatalf(
					"sub-step %d: feet at %.3f over ground at %.3f, %.3f off",
					i+1,
					s.Y,
					g.Terrain.Height(s.X, s.Z),
					off,
				)
			}
		}
		if i > 0 && math.Hypot(s.X-states[i-1].X, s.Z-states[i-1].Z) > 0.2 {
			t.Fatalf(
				"sub-step %d moved %.3f m: more than a climb's step",
				i+1,
				math.Hypot(s.X-states[i-1].X, s.Z-states[i-1].Z),
			)
		}
	}
	if climbing == 0 || highest < 7 {
		t.Fatalf("climbed %d sub-steps, to %.2f m; want it up the face", climbing, highest)
	}
}

// scenario is the climb scenario named name.
func scenario(t *testing.T, name string) vector {
	t.Helper()
	for _, v := range climbScenarios() {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("no scenario %s", name)
	return vector{}
}

// A climber on a face moves along its contour, as far as the marks go: from z 5 at least 3 m north while on the face, and never past the marks' end at z 9.
func TestAClimberMovesAlongAFaceToWhereItEnds(t *testing.T) {
	states := replay(scenario(t, "climb-face-along"))
	most, least := 0.0, math.Inf(1)
	for _, s := range states {
		if s.Climb.Kind == 3 {
			most, least = max(most, s.Z), min(least, s.Z)
		}
	}
	if most-5 < 3 || most > 9.01 {
		t.Fatalf(
			"along the face from z 5 it reached z %.3f (and %.3f); want at least 3 m along it, no farther than the marks' end at 9",
			most,
			least,
		)
	}
}

// Going down a face, a climber reaches the ground and lets go.
func TestAClimberDownAFaceReachesTheGroundAndLetsGo(t *testing.T) {
	states := replay(scenario(t, "climb-face-down"))
	onFace := false
	for _, s := range states {
		onFace = onFace || s.Climb.Kind == 3
	}
	last := states[len(states)-1]
	if !onFace || !last.OnGround || last.Climb.Kind != 0 || last.Y != 0 {
		t.Fatalf("on the face %v, then %+v; want down to the ground, let go", onFace, last)
	}
}

// After a face's pull up the body stands on top, clear of every cell the face marks, and fighting it cannot walk back off the edge.
func TestAPulledUpBodyIsClearOfTheFaceAndCannotWalkBackOff(t *testing.T) {
	for _, c := range []struct {
		name string
		g    sim.Geometry
	}{{"climb-face-back-terrace", terrace(8, 0, 12)}, {"climb-face-back-slope", sloped()}} {
		states := replay(scenario(t, c.name))
		top := 0.0
		for _, s := range states {
			top = max(top, s.Y)
		}
		last := states[len(states)-1]
		if top < 7.9 || !last.OnGround || last.Y < top-1e-9 {
			t.Fatalf("%s: highest %.2f, ended %+v; want it on top where it was pulled up", c.name, top, last)
		}
		for i, s := range states {
			if s.Climb.Mantle == 0 && i > 0 && states[i-1].Climb.Mantle == 1 && !clearFootprint(c.g, s.X, s.Z) {
				t.Fatalf("%s: pulled up to (%.3f, %.3f), a barred cell under its footprint", c.name, s.X, s.Z)
			}
		}
	}
}

// Over a face's last cell with the ground still rising, the climber goes on past the cells before it lets go: it never stands in a face's cell, from where fighting it could walk back off.
func TestAClimberOverTheFacesLipIsNeverLetGoInItsCells(t *testing.T) {
	g := lipped()
	states := replay(scenario(t, "climb-face-lip"))
	climbed := false
	for _, s := range states {
		climbed = climbed || s.Climb.Kind == 3
	}
	last := states[len(states)-1]
	if !climbed || !last.OnGround || last.Climb.Kind != 0 || g.Terrain.Barred(last.X, last.Z) || last.Y < 3 {
		t.Fatalf("climbed %v, ended %+v; want it let go on open ground high up the slope", climbed, last)
	}
}

// A body let go mid-face cannot walk up out of the face's cells onto the top: the way past "no room above" is closed.
func TestABodyInAFaceCellCannotWalkUpOntoTheTop(t *testing.T) {
	states := replay(scenario(t, "climb-face-walk-up"))
	most := 0.0
	for _, s := range states {
		most = max(most, s.Y)
	}
	if most > 4 {
		t.Fatalf(
			"walked up to %.2f m from 3 m; want it never higher than where it stood plus what a step reaches",
			most,
		)
	}
}

// clearFootprint is whether no cell under a body of the climbing params' radius at (x, z) is barred: its middle and its edge's eight points.
func clearFootprint(g sim.Geometry, x, z float64) bool {
	r := climbing.Radius
	d := r * math.Sqrt2 / 2
	for _, o := range [...][2]float64{{0, 0}, {r, 0}, {-r, 0}, {0, r}, {0, -r}, {d, d}, {d, -d}, {-d, d}, {-d, -d}} {
		if g.Terrain.Barred(x+o[0], z+o[1]) {
			return false
		}
	}
	return true
}

// ridgeLine is the roof of house(), seen from the test: the box and its roof's height where a body at (x, z) is.
func houseBox() sim.Box { return house().Boxes[0] }

// edgeHeight is the box's roof height at the nearest point of its footprint to (x, z): the wall's top where a body stands off it.
func edgeHeight(b sim.Box, x, z float64) float64 {
	dx, dz := x-b.X, z-b.Z
	u, v := dx*b.UX+dz*b.UZ, dz*b.UX-dx*b.UZ
	qu, qv := max(-b.HalfW, min(u, b.HalfW)), max(-b.HalfD, min(v, b.HalfD))
	return b.RoofAt(b.X+qu*b.UX-qv*b.UZ, b.Z+qu*b.UZ+qv*b.UX)
}

// Up a house's long side, the climber is on the roof: from the eaves up its feet stay on the roof under it, and the pull up onto the ridge is a short step, never a glide across.
func TestAClimberUpALongSideFollowsTheRoof(t *testing.T) {
	b := houseBox()
	states := replay(scenario(t, "climb-roof-long-side"))
	on, touched := 0, false
	for i, s := range states {
		if s.Climb.Kind == 1 && s.Y > b.Eaves+0.3 {
			on++
			off := math.Abs(s.Y - b.RoofAt(s.X, s.Z))
			touched = touched || off <= 0.1
			if touched && off > 0.1 {
				t.Fatalf(
					"sub-step %d: feet at %.3f over the roof at %.3f under the body (%.3f, %.3f)",
					i+1,
					s.Y,
					b.RoofAt(s.X, s.Z),
					s.X,
					s.Z,
				)
			}
		}
		if i > 0 && s.Climb.Mantle > 0 && states[i-1].Climb.Mantle > 0 {
			if d := math.Hypot(s.X-states[i-1].X, s.Z-states[i-1].Z) * float64(s.Climb.Mantle); d > 1 {
				t.Fatalf("sub-step %d: the pull up has %.2f m to go", i+1, d)
			}
		}
	}
	last := states[len(states)-1]
	if on == 0 || !touched || !last.OnGround || last.Y != b.Top {
		t.Fatalf(
			"%d sub-steps on the roof, touched %v, ended %+v; want it up the roof and standing on the ridge",
			on,
			touched,
			last,
		)
	}
}

// A house on raised ground: the wall stops a body walking into it and the climb follows the roof over the sea-level heights, ending standing on the ridge.
func TestAClimberUpAHouseOnRaisedGroundFollowsItsRoof(t *testing.T) {
	b := raisedHouse().Boxes[0]
	states := replay(scenario(t, "climb-roof-raised"))
	grabbed, on := false, 0
	for i, s := range states {
		if s.Climb.Kind == 1 {
			if !grabbed && math.Abs(s.Z-(b.Z-b.HalfD-0.375)) > 1e-3 {
				t.Fatalf("sub-step %d: grabbed at z %.3f; want it stopped at the wall", i+1, s.Z)
			}
			grabbed = true
		}
		if s.Climb.Kind == 1 && s.Y > b.Eaves+0.3 {
			on++
			if off := math.Abs(s.Y - b.RoofAt(s.X, s.Z)); off > 0.1 && s.Climb.Mantle == 0 {
				t.Fatalf("sub-step %d: feet at %.3f over the roof at %.3f", i+1, s.Y, b.RoofAt(s.X, s.Z))
			}
		}
	}
	last := states[len(states)-1]
	if !grabbed || on == 0 || !last.OnGround || last.Y != b.Top {
		t.Fatalf(
			"grabbed %v, %d sub-steps on the roof, ended %+v; want it up the roof and standing on the ridge at %.1f",
			grabbed,
			on,
			last,
			b.Top,
		)
	}
}

// A house whose eaves come out under 0 is still a roof: its gable slopes from the eaves to the ridge and the climb ends standing on the ridge.
func TestAClimberUpAHouseWithEavesUnderZeroFollowsItsRoof(t *testing.T) {
	b := sunkenHouse().Boxes[0]
	if b.RoofAt(b.X, b.Z+b.HalfD) != b.Eaves || b.RoofAt(b.X, b.Z) != b.Top {
		t.Fatalf(
			"roof at the eaves %.2f and the ridge %.2f; want %.2f and %.2f",
			b.RoofAt(b.X, b.Z+b.HalfD),
			b.RoofAt(b.X, b.Z),
			b.Eaves,
			b.Top,
		)
	}
	states := replay(scenario(t, "climb-roof-sunken"))
	last := states[len(states)-1]
	if !last.OnGround || last.Y != b.Top {
		t.Fatalf("ended %+v; want it standing on the ridge at %.1f", last, b.Top)
	}
}

// Up a house's gable end off-centre, the climber never rises over the gable's edge at its place, and ends standing on the ridge.
func TestAClimberUpAnOffCentreGableEndFollowsItsEdge(t *testing.T) {
	b := houseBox()
	v := scenario(t, "climb-roof-gable-end-off-centre")
	states := replay(v)
	for i, s := range states {
		if s.Climb.Kind == 1 && s.Climb.Mantle == 0 {
			if over := s.Y - edgeHeight(b, s.X, s.Z); over > 0.1 {
				t.Fatalf(
					"sub-step %d: feet at %.3f, %.3f over the gable's edge there (%.3f, %.3f)",
					i+1,
					s.Y,
					over,
					s.X,
					s.Z,
				)
			}
		}
	}
	last := states[len(states)-1]
	if !last.OnGround || last.Y != b.Top {
		t.Fatalf("ended %+v; want it standing on the ridge at %.1f", last, b.Top)
	}
}

// No climber ever stands in a wall cell, whatever it climbs: a pull up onto a top over deep water is refused.
func TestAClimberNeverEndsInAWallCell(t *testing.T) {
	v := scenario(t, "climb-mantle-into-wall")
	states := replay(v)
	for i, s := range states {
		if v.Geometry.Terrain.Walled(s.X, s.Z) {
			t.Fatalf("sub-step %d: the climber is in a wall cell at (%.2f, %.2f), %.2f m up", i+1, s.X, s.Z, s.Y)
		}
	}
	if last := states[len(states)-1]; last.Y < 3.9 {
		t.Fatalf("ended %+v; want it up at the top's edge, hanging", last)
	}
}

// A face climb that reaches the top ends in the pull up whatever the pace: the climber is never let go short of it onto the ground with no pull up, though its sub-steps reach past the face's last mark.
func TestAFaceClimbToTheTopEndsInThePullUpAtAnyPace(t *testing.T) {
	var base vector
	for _, v := range climbScenarios() {
		if v.Name == "climb-face-pace-lip" {
			base = v
		}
	}
	for f := 1.0; f <= 1.6; f += 0.01 {
		v := base
		v.SpeedFactor = f
		mantled := false
		for _, s := range replay(v) {
			mantled = mantled || s.Climb.Mantle > 0
		}
		if !mantled {
			t.Errorf("at %.2f times the pace the climb ended with no pull up", f)
		}
	}
}

// A climb up a house's long side ends, in the very sub-step it reaches the ridge, standing on the ridge line at the ridge's height, whatever the pace, though the key stays held: the body walks on from there as any does, and a climber who holds the key past the ridge goes down the far side, which is the player's to stop.
func TestAHouseClimbEndsStandingOnTheRidgeAtAnyPace(t *testing.T) {
	for f := 1.0; f <= 1.6; f += 0.01 {
		v := vector{
			Name:        "x",
			Params:      climbing,
			SpeedFactor: f,
			Geometry:    house(),
			Start:       standing(9, 0, 3.625),
			Inputs:      runs(sim.Input{Up: true}, 260),
		}
		var prev sim.State
		ended := false
		for _, s := range replay(v) {
			if prev.Climb.Kind != 0 && s.Climb.Kind == 0 && s.Climb.Mantle == 0 {
				ended = true
				if !s.OnGround || math.Abs(s.Y-5) > 1e-9 || math.Abs(s.Z-6) > 1e-9 {
					t.Errorf(
						"at %.2f times the pace the climb ended at z %.4f y %.4f on ground %v; want standing on the ridge line (z 6) at 5 m",
						f,
						s.Z,
						s.Y,
						s.OnGround,
					)
				}
				break
			}
			prev = s
		}
		if !ended {
			t.Errorf("at %.2f times the pace the climb never ended", f)
		}
	}
}
