package explore

import (
	"math"

	"finga/internal/shared/sim"
)

// Place is a place's exploration grid: which cells are rock, which open cells a player reaches from the place's gates, and how many those are, the count a percentage is of.
type Place struct {
	Rock      *Cells
	Reachable *Cells
	Total     int
}

// PlaceOf cuts a place's ground into cells, a cell being rock when at least two of four points a half-cell in from its corners are a barrier (deep water, a cave's rock), and floods the open cells 4-ways from each of starts, the places a player comes in at, metres from the corner. A start in rock, or off the grid, floods nothing.
func PlaceOf(g sim.Geometry, starts [][2]float64) Place {
	w, h := int(math.Ceil(g.SizeX/CellM)), int(math.Ceil(g.SizeZ/CellM))
	rock := New(w, h)
	const q = float64(CellM) / 4
	for cz := range h {
		for cx := range w {
			x0, z0 := float64(cx*CellM), float64(cz*CellM)
			n := 0
			for _, o := range [4][2]float64{{q, q}, {3 * q, q}, {q, 3 * q}, {3 * q, 3 * q}} {
				if g.Terrain.Walled(x0+o[0], z0+o[1]) {
					n++
				}
			}
			if n >= 2 {
				rock.Set(cx, cz)
			}
		}
	}
	reach := New(w, h)
	var queue [][2]int
	for _, s := range starts {
		cx, cz := CellOf(s[0], s[1])
		if reach.in(cx, cz) && !rock.Has(cx, cz) && reach.Set(cx, cz) {
			queue = append(queue, [2]int{cx, cz})
		}
	}
	for head := 0; head < len(queue); head++ {
		c := queue[head]
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, z := c[0]+d[0], c[1]+d[1]
			if reach.in(x, z) && !rock.Has(x, z) && reach.Set(x, z) {
				queue = append(queue, [2]int{x, z})
			}
		}
	}
	return Place{Rock: rock, Reachable: reach, Total: reach.Count()}
}

// Explored is how many of a set's cells are reachable ones: the numerator of a percentage, which never passes the Place's Total.
func (p Place) Explored(seen *Cells) int {
	n := 0
	for i, b := range seen.bits {
		if b == 0 {
			continue
		}
		for k := range 8 {
			if b&(1<<k) != 0 && p.Reachable.bit(i*8+k) {
				n++
			}
		}
	}
	return n
}
