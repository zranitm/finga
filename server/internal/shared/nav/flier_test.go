package nav_test

import (
	"fmt"
	"math"
	"testing"

	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/mapfile"
	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

// wings is p with the flight and the climb docs/tech/flight.md and climbing.md give: the data holds neither until these map tests are proven.
func wings(p sim.Params) sim.Params {
	p.Flight = sim.Flight{Beats: 3, Beat: 9.9, Ceiling: 5.5, Sink: 2, Open: 4, Plunge: 25}
	p.Climb = sim.Climb{Grab: 0.3, Speed: 2, Above: 2.2, Mantle: 0.4}
	return p
}

// glide is a body flying from the top of a solid at (x, z), feet at y, in way (wx, wz): three beats pressed at each rise's top, then held on that way till it lands or 40 s pass. It returns where it came down, and fails the test if it ever stands in a wall cell, deep water or the ring.
func glide(t *testing.T, g sim.Geometry, p sim.Params, x, y, z, wx, wz float64) (landed sim.State, ok bool) {
	t.Helper()
	s := sim.State{X: x, Y: y, Z: z, OnGround: true, HX: wx, HZ: wz} // standing on the top
	in := sim.Input{Right: wx > 0.1, Left: wx < -0.1, Up: wz > 0.1, Down: wz < -0.1}
	press := in
	for i := range int(40 / p.Dt) {
		jump := i%20 == 0 && i/20 <= p.Flight.Beats // a jump, then a press at each rise's top, a release between, as a player's fingers go
		press.Jump = jump
		s = sim.Step(s, press, g, p)
		if g.Terrain.Walled(s.X, s.Z) {
			t.Fatalf("a flier from (%.1f, %.1f) at %.1f m, going (%.1f, %.1f), stands in a wall cell at (%.2f, %.2f), %.2f m up", x, z, y, wx, wz, s.X, s.Z, s.Y)
		}
		if s.OnGround && i > 3 {
			return s, true
		}
	}
	return s, false
}

// faceLinks are the ways a climb adds over every face of g: from each face point, the first open ground downhill to the first open ground uphill, following the way the ground rises as the sim does, each within the climb's 9 m.
func faceLinks(g sim.Geometry) [][2]nav.Point {
	const reach = 9.0
	t := g.Terrain
	seen := map[[2]nav.Point]bool{}
	var out [][2]nav.Point
	for z := 0.25; z < g.SizeZ; z += 0.5 {
		for x := 0.25; x < g.SizeX; x += 0.5 {
			if !t.Faced(x, z) || t.Walled(x, z) {
				continue
			}
			up, upOK := followRise(t, x, z, 1, reach)
			down, downOK := followRise(t, x, z, -1, reach)
			if upOK && downOK && up != down && !seen[[2]nav.Point{down, up}] {
				seen[[2]nav.Point{down, up}] = true
				out = append(out, [2]nav.Point{down, up})
			}
		}
	}
	return out
}

// followRise is where, from (x, z), the way the ground rises (dir 1) or falls (dir -1) comes to the first cell that isn't barred, within reach metres; ok is false at a wall or past reach.
func followRise(t sim.Terrain, x, z, dir, reach float64) (nav.Point, bool) {
	ux, uz := 0.0, 0.0
	for d := 0.0; d <= reach; d += 0.25 {
		if gx, gz := gradient(t, x, z); gx != 0 || gz != 0 {
			m := math.Hypot(gx, gz)
			ux, uz = gx/m, gz/m
		} else if ux == 0 && uz == 0 {
			for _, o := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				if gx, gz := gradient(t, x+o[0]*t.Cell, z+o[1]*t.Cell); math.Hypot(gx, gz) > math.Hypot(ux, uz) {
					m := math.Hypot(gx, gz)
					ux, uz = gx/m, gz/m
				}
			}
		}
		if ux == 0 && uz == 0 || t.Walled(x, z) {
			return nav.Point{}, false
		}
		if d > 0 && !t.Barred(x, z) {
			return nav.Point{X: math.Floor(x/0.5)*0.5 + 0.25, Z: math.Floor(z/0.5)*0.5 + 0.25}, true
		}
		x, z = x+dir*ux*0.25, z+dir*uz*0.25
	}
	return nav.Point{}, false
}

// homeFrom is whether a player landed at (x, z), feet at y, walks, jumps, falls or climbs home to the flood's start: on the ground, from its cell; up on a solid, from the ground round it, which a climb down or a step off leads to.
func homeFrom(g sim.Geometry, grid *nav.Grid, back nav.Reached, p sim.Params, x, y, z float64) (home, onTop bool) {
	cell := nav.Point{X: math.Floor(x/0.5)*0.5 + 0.25, Z: math.Floor(z/0.5)*0.5 + 0.25}
	fits := grid.Fits(cell, p.Radius)
	if fits && back.Has(cell) {
		return true, false
	}
	for _, r := range []float64{1, 2, 3, 4.5} { // rings round where it stands: the ground round a solid it stands on, or a cell the grid's clearances leave to itself beside a trunk
		for k := range 16 {
			a := float64(k) * math.Pi / 8
			c := nav.Point{X: math.Floor((x+r*math.Sin(a))/0.5)*0.5 + 0.25, Z: math.Floor((z+r*math.Cos(a))/0.5)*0.5 + 0.25}
			if grid.Fits(c, p.Radius) && back.Has(c) {
				return true, !fits
			}
		}
	}
	return false, !fits
}

// The player's flood flies and climbs (flight.md section 8, climbing.md section 8): from the top of every climbable solid a flier takes off in sixteen ways, and in none of them stands in the ring, deep water or a cave's rock, whatever the height. What it lands on, up on a solid or on the ground, it walks, jumps, falls or climbs home from: the climb adds a way down every face within its reach and off every climbable top.
func TestNoFlierReachesARegionsRingOrDeepWater(t *testing.T) {
	data := gamedatatest.Full(t)
	p := wings(shipped(t).params)
	rise := fastRise(data, p)
	for id, plan := range shippedRegions(t) {
		if plan.Under != "" {
			continue
		}
		t.Run(id, func(t *testing.T) {
			m, _ := data.Map(id)
			g := m.Geometry
			start := mapfile.Point(plan.Start.At)
			grid := m.Grid()
			links := grid.LinksBetween(faceLinks(g))
			back := grid.BackTo(start, p.Radius, rise, links)
			type top struct{ x, y, z float64 }
			var tops []top
			for _, b := range g.Boxes {
				if b.Climb && b.Top >= 3 && !g.Terrain.Walled(b.X, b.Z) {
					tops = append(tops, top{b.X, b.Top, b.Z})
				}
			}
			for _, c := range g.Cylinders {
				if c.Climb && c.Top >= 3 && !g.Terrain.Walled(c.X, c.Z) { // a solid standing in a wall cell has no top a player gets to
					tops = append(tops, top{c.X, c.Top, c.Z})
				}
			}
			stride := max(1, len(tops)/300)
			flights, ground, aloft, lost := 0, 0, 0, 0
			var first []string
			for i := 0; i < len(tops); i += stride {
				at := tops[i]
				for k := range 16 {
					a := float64(k) * math.Pi / 8
					s, down := glide(t, g, p, at.x, at.y, at.z, math.Sin(a), math.Cos(a))
					flights++
					if !down {
						continue
					}
					switch home, onTop := homeFrom(g, grid, back, p, s.X, s.Y, s.Z); {
					case home && onTop:
						aloft++
					case home:
						ground++
					default:
						lost++
						if len(first) < 8 {
							first = append(first, fmt.Sprintf("(%.1f, %.1f), %.1f m up, after (%.1f, %.1f) %.1f m", s.X, s.Z, s.Y, at.x, at.z, at.y))
						}
					}
				}
			}
			t.Logf("%s: %d tops, %d flights: %d land on the ground and %d up on a solid, each with a way home, %d with none", id, len(tops), flights, ground, aloft, lost)
			if lost > 0 {
				t.Errorf("%d landings with no way home, such as %v", lost, first)
			}
		})
	}
}

// A player who climbs down a face or off a top, as well as walks, jumps and falls, still comes home from every cell the start walks to: the climb only adds ways out, so the one-way pockets of the walk-only test (TestNoRegionHasAOneWayPocket, which stays as it is) stay no worse.
func TestEveryCellTheStartWalksToLeadsHomeWithTheClimbToo(t *testing.T) {
	data := gamedatatest.Full(t)
	p := wings(shipped(t).params)
	rise := fastRise(data, p)
	for id, plan := range shippedRegions(t) {
		t.Run(id, func(t *testing.T) {
			m, _ := data.Map(id)
			start, grid := mapfile.Point(plan.Start.At), m.Grid()
			back := grid.BackTo(start, p.Radius, rise, grid.LinksBetween(faceLinks(m.Geometry)))
			for _, c := range grid.Stranded(start, p.Radius, rise) {
				if !back.Has(c) {
					t.Fatalf("(%.1f, %.1f) is reached from the start and leads back by no steps or climbs", c.X, c.Z)
				}
			}
		})
	}
}

// A face's pull up ends on open ground: from the foot of a sample of each shipped region's faces, a body pushing up the face that is pulled up stands with its middle outside the face's cells, so fighting it cannot walk back off the edge (flight.md section 3).
func TestEveryFacePullUpEndsOutsideTheFacesCells(t *testing.T) {
	data := gamedatatest.Full(t)
	p := wings(shipped(t).params)
	for id, plan := range shippedRegions(t) {
		if plan.Under != "" {
			continue
		}
		t.Run(id, func(t *testing.T) {
			m, _ := data.Map(id)
			g := m.Geometry
			links := faceLinks(g)
			ended := 0
			for i := 0; i < len(links); i += 3 {
				down, up := links[i][0], links[i][1]
				wx, wz := up.X-down.X, up.Z-down.Z
				in := sim.Input{Right: wx > 0.3*math.Hypot(wx, wz), Left: wx < -0.3*math.Hypot(wx, wz), Up: wz > 0.3*math.Hypot(wx, wz), Down: wz < -0.3*math.Hypot(wx, wz)}
				y0 := g.Terrain.Height(down.X, down.Z)
				s := sim.State{X: down.X, Y: y0, Z: down.Z, OnGround: true, HX: wx, HZ: wz}
				climbed, mantled := false, false
				for range int(12 / p.Dt) {
					s = sim.Step(s, in, g, p)
					climbed = climbed || s.Climb.Kind == 3
					mantled = mantled || s.Climb.Mantle > 0
					if climbed && s.Climb.Kind == 0 && s.OnGround {
						break
					}
				}
				if !mantled || s.Climb.Kind != 0 || !s.OnGround || s.Y < y0+1.5 {
					continue // not pulled up: a face this push does not climb, or one with no room above to be pulled onto
				}
				ended++
				if g.Terrain.Barred(s.X, s.Z) {
					t.Errorf("a climb from the foot (%.2f, %.2f) is pulled up to (%.3f, %.3f), %.2f m up, in a barred cell", down.X, down.Z, s.X, s.Z, s.Y)
				}
			}
			if id == "sunreach" && ended < 5 {
				t.Fatalf("%d faces and %d pull ups; the check has nothing to hold", len(links), ended)
			}
		})
	}
}

// The Icefall's face in Hoarfell, climbed from (610, 315) with the up key held: the body ends the climb standing on the ground above it, out of the face's cells, so it cannot walk back down it (flight.md section 3).
func TestTheIcefallClimbEndsOnTheGroundAboveOutOfItsFace(t *testing.T) {
	data := gamedatatest.Full(t)
	p := wings(shipped(t).params)
	m, _ := data.Map("hoarfell")
	g := m.Geometry
	s := sim.State{X: 610, Y: g.Terrain.Height(610, 315), Z: 315, OnGround: true, HZ: 1}
	for range int(20 / p.Dt) {
		s = sim.Step(s, sim.Input{Up: true}, g, p)
	}
	if g.Terrain.Barred(s.X, s.Z) {
		t.Fatalf("the climb ended at (%.3f, %.3f), %.2f m up, standing in a barred cell; want it on the ground above, out of the face", s.X, s.Z, s.Y)
	}
	if !s.OnGround || s.Climb.Kind != 0 || s.Y < g.Terrain.Height(610, 315)+8 {
		t.Fatalf("the climb ended %+v; want it standing high above the foot", s)
	}
}
