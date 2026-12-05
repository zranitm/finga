package explore_test

import (
	"testing"

	"finga/internal/shared/explore"
	"finga/internal/shared/sim"
)

// hall is a 20 by 12 m ground at a 1 m sample, flat, with a wall of rock along x 10 to 12 that has a 2 m gap at z 4 to 6, and a sealed pocket x 16 to 20 behind a wall at x 14 to 16.
func hall() sim.Geometry {
	const nx, nz = 21, 13
	t := sim.NewTerrain(1, nx, nz, make([]float64, nx*nz), 0.7)
	t.Barrier = make([]bool, nx*nz)
	wall := func(x0, x1, z0, z1 int) {
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				t.Barrier[z*nx+x] = true
			}
		}
	}
	wall(10, 11, 0, 3)
	wall(10, 11, 7, 12)
	wall(14, 15, 0, 12)
	return sim.Geometry{SizeX: 20, SizeZ: 12, Terrain: t}
}

// A cell is rock when half of its quarter points are a barrier; the open cells counted are those a flood reaches from the gates, never through rock, never the sealed pocket.
func TestAPlaceFloodsItsOpenCellsFromItsGates(t *testing.T) {
	p := explore.PlaceOf(hall(), [][2]float64{{2, 2}})
	if p.Rock.W() != 10 || p.Rock.H() != 6 {
		t.Fatalf("grid %d by %d; want 10 by 6", p.Rock.W(), p.Rock.H())
	}
	for _, c := range [][3]int{{5, 0, 1}, {5, 1, 1}, {5, 2, 0}, {5, 5, 1}, {7, 0, 1}, {7, 3, 1}, {7, 5, 1}, {8, 3, 0}, {1, 1, 0}} { // x, z, rock
		if p.Rock.Has(c[0], c[1]) != (c[2] == 1) {
			t.Errorf("cell (%d, %d) rock %v; want %v", c[0], c[1], p.Rock.Has(c[0], c[1]), c[2] == 1)
		}
	}
	if !p.Reachable.Has(0, 0) || !p.Reachable.Has(5, 2) {
		t.Error("the hall, through its gap, isn't reached")
	}
	if !p.Reachable.Has(4, 5) && !p.Reachable.Has(6, 5) {
		t.Error("the far side of the wall, past the gap, isn't reached")
	}
	if p.Reachable.Has(8, 3) || p.Reachable.Has(9, 5) {
		t.Error("the sealed pocket is reached")
	}
	if p.Reachable.Has(5, 0) || p.Reachable.Has(5, 5) {
		t.Error("rock is counted as reachable")
	}
	if p.Total != p.Reachable.Count() || p.Total == 0 {
		t.Errorf("total %d, reachable cells %d", p.Total, p.Reachable.Count())
	}
	if none := explore.PlaceOf(hall(), [][2]float64{{11, 1}, {-5, 3}, {100, 100}}); none.Total != 0 {
		t.Errorf("starts in rock or off the grid reached %d cells", none.Total)
	}
	if both := explore.PlaceOf(hall(), [][2]float64{{2, 2}, {17, 5}}); both.Total <= p.Total {
		t.Error("a second gate in the pocket reaches no more")
	}
}

// What a character has uncovered counts only where a player can go: rock cells uncovered for a wall's drawing, and cells nothing reaches, aren't in the percentage, so 100% is always within reach.
func TestExploredCountsOnlyTheReachableCellsUncovered(t *testing.T) {
	p := explore.PlaceOf(hall(), [][2]float64{{2, 2}})
	seen := explore.New(p.Rock.W(), p.Rock.H())
	if p.Explored(seen) != 0 {
		t.Fatal("an empty map is explored")
	}
	explore.Reveal(p.Rock, seen, 0, 0)
	got := p.Explored(seen)
	if got == 0 || got > p.Total || got > seen.Count() {
		t.Fatalf("explored %d after one reveal, uncovered %d, total %d", got, seen.Count(), p.Total)
	}
	for z := range p.Rock.H() {
		for x := range p.Rock.W() {
			seen.Set(x, z) // every cell uncovered, the pocket and the rock too
		}
	}
	if p.Explored(seen) != p.Total {
		t.Fatalf("everything uncovered is %d; want the total %d", p.Explored(seen), p.Total)
	}
}
