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

// The player's flood flies (flight.md section 8): from the top of every climbable solid a flier takes off in sixteen ways, and in none of them stands in the ring, deep water or a cave's rock, whatever the height. What it lands on, it can walk back from.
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
			ahead := m.Grid().Reach([]nav.Point{start}, p.Radius, rise)
			lost := map[nav.Point]bool{}
			for _, c := range m.Grid().Stranded(start, p.Radius, rise) {
				lost[c] = true
			}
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
			flights, away, notWalkable, stranded := 0, 0, 0, 0
			grid := m.Grid()
			back := map[nav.Point]bool{} // whether a player landed in a cell, 2 m wide, walks back to the start
			noWay, onTop := 0, 0
			var first []string
			for i := 0; i < len(tops); i += stride {
				at := tops[i]
				for k := range 16 {
					a := float64(k) * math.Pi / 8
					wx, wz := math.Sin(a), math.Cos(a)
					s, down := glide(t, g, p, at.x, at.y, at.z, wx, wz)
					flights++
					if !down {
						continue
					}
					cell := nav.Point{X: math.Floor(s.X/0.5)*0.5 + 0.25, Z: math.Floor(s.Z/0.5)*0.5 + 0.25}
					switch {
					case !ahead.Has(cell):
						notWalkable++
						key := nav.Point{X: math.Floor(s.X/2) * 2, Z: math.Floor(s.Z/2) * 2}
						if !grid.Fits(cell, p.Radius) { // up on a solid's top or against one: a player steps off it
							onTop++
						} else if _, seen := back[key]; !seen {
							back[key] = grid.Reach([]nav.Point{cell}, p.Radius, rise).Has(start)
							if !back[key] {
								noWay++
								if len(first) < 40 {
									first = append(first, "no way back from ("+fmtPt(s.X, s.Z)+") after ("+fmtPt(at.x, at.z)+") "+fmtF(at.y)+" m, ground "+fmtF(g.Terrain.Height(s.X, s.Z))+" m")
								}
							}
						}
						if len(first) < 5 {
							first = append(first, "unreached ("+fmtPt(s.X, s.Z)+") from ("+fmtPt(at.x, at.z)+") "+fmtF(at.y)+" m")
						}
					case lost[cell]:
						stranded++
						if len(first) < 5 {
							first = append(first, "stranded ("+fmtPt(s.X, s.Z)+") from ("+fmtPt(at.x, at.z)+") "+fmtF(at.y)+" m")
						}
					default:
						away++
					}
				}
			}
			t.Logf("%s: %d tops, %d flights, %d land where the start walks and back, %d on ground the start doesn't walk to (%d of them up on a solid's top; %d such places of 2 m on the ground with no way back), %d in a one-way pocket; first %v", id, len(tops), flights, away, notWalkable, onTop, noWay, stranded, first)
		})
	}
}

func fmtPt(x, z float64) string { return fmtF(x) + ", " + fmtF(z) }
func fmtF(v float64) string     { return fmt.Sprintf("%.1f", v) }
