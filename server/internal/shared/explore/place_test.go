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
	if beyond := explore.PlaceOf(
		longHall(),
		[][2]float64{{3, 9}},
	); !beyond.Reachable.Has(15, 5) ||
		beyond.Reachable.Has(25, 5) {
		t.Error(
			"past the gap is reached, and past the second wall is not",
		) // the hall's wall is too thin a place for this: its rock is three cells thick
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

// longHall is a 60 by 24 m ground at a 1 m sample, flat: a wall along x 20 to 22 with a 4 m gap at z 8 to 12, and a wall along x 44 to 46 whole, sealing the pocket behind it.
func longHall() sim.Geometry {
	const nx, nz = 61, 25
	t := sim.NewTerrain(1, nx, nz, make([]float64, nx*nz), 0.7)
	t.Barrier = make([]bool, nx*nz)
	for z := range nz {
		for x := range nx {
			gap := z >= 8 && z <= 12
			t.Barrier[z*nx+x] = x >= 44 && x <= 45 || x >= 20 && x <= 21 && !gap
		}
	}
	return sim.Geometry{SizeX: 60, SizeZ: 24, Terrain: t}
}

// placeVector is a place's ground, its rock and reachable count as PlaceOf cuts them, and a walk with what it uncovers after each step: the client reads the same barrier marks into the same rock and runs the same reveal on its own moves (web/src/state/explored.test.ts replays it).
type placeVector struct {
	Name     string       `json:"name"`
	Notes    string       `json:"notes"`
	Cell     float64      `json:"cell"`
	NX       int          `json:"nx"`
	NZ       int          `json:"nz"`
	Barrier  []string     `json:"barrier"` // a row of samples a z, from z = 0: '#' a barrier
	Starts   [][2]float64 `json:"starts"`
	Rock     []string     `json:"rock"` // '#' rock, '.' open, a row a cell row from z = 0
	Total    int          `json:"total"`
	Walk     [][2]float64 `json:"walk"`     // where the body stands at each step, metres
	Explored []int        `json:"explored"` // the reachable cells uncovered after each step
	Seen     []string     `json:"seen"`     // after the last step: '~' dark, '.' open uncovered, '#' rock uncovered
}

func TestAWalkOnAPlaceUncoversWhatTheClientWillUncover(t *testing.T) {
	g := longHall()
	var barrier []string
	for z := range g.Terrain.NZ {
		row := make([]byte, g.Terrain.NX)
		for x := range row {
			row[x] = '.'
			if g.Terrain.Barrier[z*g.Terrain.NX+x] {
				row[x] = '#'
			}
		}
		barrier = append(barrier, string(row))
	}
	starts := [][2]float64{{3, 9}}
	p := explore.PlaceOf(g, starts)
	rock := make([]string, p.Rock.H())
	for z := range rock {
		row := make([]byte, p.Rock.W())
		for x := range row {
			row[x] = '.'
			if p.Rock.Has(x, z) {
				row[x] = '#'
			}
		}
		rock[z] = string(row)
	}
	walk := [][2]float64{
		{3, 9},
		{3.4, 9.2},
		{5, 9.5},
		{8, 10},
		{8, 10},
		{12, 10},
		{16, 9.5},
		{19, 9.5},
		{22.5, 9.5},
		{26, 10},
		{30, 10},
		{34, 9.5},
		{38, 10},
		{41, 9.5},
	}
	seen := explore.New(p.Rock.W(), p.Rock.H())
	var counts []int
	for _, at := range walk {
		cx, cz := explore.CellOf(at[0], at[1])
		explore.Reveal(p.Rock, seen, cx, cz)
		counts = append(counts, p.Explored(seen))
	}
	if counts[len(counts)-1] <= counts[0] || counts[len(counts)-1] > p.Total {
		t.Fatalf(
			"explored %v of %d: a walk through the gap should uncover more as it goes, never past the total",
			counts,
			p.Total,
		)
	}
	v := placeVector{
		Name:     "long-hall",
		Notes:    "A 60 by 24 m place: a wall with a 4 m gap at z 8 to 12 and, past it, a second wall that seals a pocket. A walk from the gate through the gap uncovers what the rule says, the wall as it goes; the pocket stays dark.",
		Cell:     g.Terrain.Cell,
		NX:       g.Terrain.NX,
		NZ:       g.Terrain.NZ,
		Barrier:  barrier,
		Starts:   starts,
		Rock:     rock,
		Total:    p.Total,
		Walk:     walk,
		Explored: counts,
		Seen:     drawn(p.Rock, seen),
	}
	writeOrCompare(t, "place-long-hall", v)
}

// A cell is rock when two of the four points a half-cell in from its corners are a barrier: a wall whose samples sit at x 20 and 21 makes rock of the two columns of cells it reaches into, 9 (x 18 to 20, its inner points at 18.5 and 19.5, the second in the wall's sample cell) and 10, and no more.
func TestAWallsSamplesMakeRockOfEveryCellTwoOfFourPointsReach(t *testing.T) {
	p := explore.PlaceOf(longHall(), [][2]float64{{3, 9}})
	for _, c := range [][3]int{{8, 0, 0}, {9, 0, 1}, {10, 0, 1}, {11, 0, 0}, {9, 4, 0}, {10, 5, 0}} { // x, z, rock; rows 4 and 5 are the gap's
		if p.Rock.Has(c[0], c[1]) != (c[2] == 1) {
			t.Errorf("cell (%d, %d) rock %v; want %v", c[0], c[1], p.Rock.Has(c[0], c[1]), c[2] == 1)
		}
	}
}
