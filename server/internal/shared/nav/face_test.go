package nav_test

import (
	"math"
	"testing"

	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/sim"
)

// gradient is the way the ground rises at (x, z), from the rise a half cell either side; zero on flat ground.
func gradient(t sim.Terrain, x, z float64) (gx, gz float64) {
	h := t.Cell / 2
	return t.Height(x+h, z) - t.Height(x-h, z), t.Height(x, z+h) - t.Height(x, z-h)
}

// faceRun is how far a climb from (x, z) in a face cell goes before open ground, following the way the ground rises at each step as the sim does (and looking on to where it rises, where a marked cell is flat), and how it ended: onto open ground, or onto a wall.
func faceRun(t sim.Terrain, x, z float64) (run float64, open bool) {
	ux, uz := 0.0, 0.0
	for d := 0.0; d < 60; d += 0.25 {
		if gx, gz := gradient(t, x, z); gx != 0 || gz != 0 {
			m := math.Hypot(gx, gz)
			ux, uz = gx/m, gz/m
		} else if ux == 0 && uz == 0 { // no rise here: feel for it, a cell out each way
			for _, o := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				if gx, gz := gradient(t, x+o[0]*t.Cell, z+o[1]*t.Cell); math.Hypot(gx, gz) > math.Hypot(ux, uz) {
					m := math.Hypot(gx, gz)
					ux, uz = gx/m, gz/m
				}
			}
		}
		if ux == 0 && uz == 0 {
			return d, false
		}
		if !t.Barred(x, z) {
			return d, true
		}
		if t.Walled(x, z) {
			return d, false
		}
		x, z = x+ux*0.25, z+uz*0.25
	}
	return 60, false
}

// Every shipped cliff's face can be climbed: from any of its cells the way up reaches open ground within the sim's reach, 9 m (climbing.md section 3). The faces that end on the ring, a wall, are no cliff to climb.
func TestEveryShippedFaceIsWithinAClimbsReach(t *testing.T) {
	data := gamedatatest.Full(t)
	const reach = 9.0 // the sim's faceSteps × faceReach
	for id := range shippedRegions(t) {
		t.Run(id, func(t *testing.T) {
			m, _ := data.Map(id)
			tr := m.Geometry.Terrain
			deepest, at, points, ended := 0.0, [2]float64{}, 0, 0
			for z := 0.25; z < m.Geometry.SizeZ; z += 0.5 {
				for x := 0.25; x < m.Geometry.SizeX; x += 0.5 {
					if !tr.Faced(x, z) || tr.Walled(x, z) {
						continue
					}
					points++
					run, open := faceRun(tr, x, z)
					switch {
					case !open && run < 60:
						ended++ // onto a wall
					case run > deepest:
						deepest, at = run, [2]float64{x, z}
					}
				}
			}
			t.Logf(
				"%s: %d face points, the deepest run %.2f m at (%.1f, %.1f); %d end on a wall",
				id,
				points,
				deepest,
				at[0],
				at[1],
				ended,
			)
			if deepest > reach {
				t.Errorf("a face %.2f m deep at (%.1f, %.1f); a climb reaches %.1f m", deepest, at[0], at[1], reach)
			}
		})
	}
}
