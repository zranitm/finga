package explore_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"finga/internal/shared/explore"
)

// The vectors in testdata/explore are made here from the scenarios below and replayed exactly by web/src/sim/explore.test.ts; -update rewrites them.
var update = flag.Bool("update", false, "rewrite testdata/explore from the scenarios")

const vectorsDir = "../../../testdata/explore"

// Rows draw a grid: in a rock set '#' is rock and '.' open; in an explored map '~' is dark, '.' open ground uncovered and '#' rock uncovered.
type rows = []string

func rockOf(r rows) *explore.Cells {
	c := explore.New(len(r[0]), len(r))
	for z, row := range r {
		for x, ch := range row {
			if ch == '#' {
				c.Set(x, z)
			}
		}
	}
	return c
}

func drawn(rock, seen *explore.Cells) rows {
	out := make(rows, seen.H())
	for z := range out {
		var b strings.Builder
		for x := range seen.W() {
			switch {
			case !seen.Has(x, z):
				b.WriteByte('~')
			case rock.Has(x, z):
				b.WriteByte('#')
			default:
				b.WriteByte('.')
			}
		}
		out[z] = b.String()
	}
	return out
}

// visit is a body entering a cell, the cells it added, and the map after.
type visit struct {
	Cell     [2]int `json:"cell"`
	Added    int    `json:"added"`
	Explored rows   `json:"explored"`
}

type revealVector struct {
	Name   string  `json:"name"`
	Notes  string  `json:"notes"`
	Rock   rows    `json:"rock"`
	Visits []visit `json:"visits"`
}

func flat(w, h int, rock ...[2]int) rows {
	out := make(rows, h)
	for z := range out {
		out[z] = strings.Repeat(".", w)
	}
	for _, r := range rock {
		out[r[1]] = out[r[1]][:r[0]] + "#" + out[r[1]][r[0]+1:]
	}
	return out
}

// walled is a w by h grid of rock with open cells where open says.
func walled(w, h int, open func(x, z int) bool) rows {
	out := make(rows, h)
	for z := range out {
		var b strings.Builder
		for x := range w {
			if open(x, z) {
				b.WriteByte('.')
			} else {
				b.WriteByte('#')
			}
		}
		out[z] = b.String()
	}
	return out
}

func revealScenarios() []revealVector {
	diagonal := walled(9, 9, func(x, z int) bool { return x+z != 8 })
	return []revealVector{
		{
			Name:   "open-hall",
			Notes:  "A body in the middle of an open hall uncovers a circle of 8 cells (16 m) round its cell: every cell whose offset from it is within 8 cells in a straight line.",
			Rock:   flat(41, 41),
			Visits: []visit{{Cell: [2]int{20, 20}}},
		},
		{
			Name:   "wall-hides-tunnel",
			Notes:  "A hall and a tunnel behind a wall one cell thick: the wall's cells that touch the hall's uncovered ground are drawn, and the tunnel past it stays dark, even from the cell beside the wall.",
			Rock:   walled(30, 9, func(x, z int) bool { return x < 10 || x > 10 && z >= 3 && z <= 5 }),
			Visits: []visit{{Cell: [2]int{6, 4}}, {Cell: [2]int{9, 4}}},
		},
		{
			Name:   "bend",
			Notes:  "A one-wide corridor that bends: the flood turns the corner and follows the arm up while it stays within 8 cells in a straight line of the body, so the arm's last two cells stay dark until the body stands at the corner.",
			Rock:   walled(18, 16, func(x, z int) bool { return z == 8 && x >= 2 && x <= 14 || x == 14 && z <= 8 }),
			Visits: []visit{{Cell: [2]int{9, 8}}, {Cell: [2]int{14, 8}}},
		},
		{
			Name:   "corridor-reach",
			Notes:  "A straight one-wide corridor of 30 cells: standing at its end uncovers the 9 cells within 16 m, the corridor's walls beside them, and nothing further.",
			Rock:   walled(30, 3, func(x, z int) bool { return z == 1 }),
			Visits: []visit{{Cell: [2]int{0, 1}}},
		},
		{
			Name:  "re-entering",
			Notes: "Entering a cell again adds nothing; stepping to the next adds only the sliver at the circle's new edge.",
			Rock:  flat(21, 21),
			Visits: []visit{
				{Cell: [2]int{10, 10}},
				{Cell: [2]int{10, 10}},
				{Cell: [2]int{11, 10}},
				{Cell: [2]int{10, 10}},
			},
		},
		{
			Name:   "diagonal-wall",
			Notes:  "A wall of cells touching only at their corners: the flood moves by the four sides of a cell, so it doesn't squeeze between them, and the far side stays dark but for the wall itself.",
			Rock:   diagonal,
			Visits: []visit{{Cell: [2]int{2, 2}}},
		},
		{
			Name:   "body-in-rock",
			Notes:  "A body whose cell is a rock cell, as one standing on a wall's edge can be: its own cell counts as open, so the flood starts there.",
			Rock:   flat(15, 15, [2]int{7, 7}),
			Visits: []visit{{Cell: [2]int{7, 7}}},
		},
		{
			Name:   "grid-edge",
			Notes:  "A body at the grid's corner uncovers the quarter circle that is on the grid; one off the grid uncovers nothing.",
			Rock:   flat(12, 12),
			Visits: []visit{{Cell: [2]int{0, 0}}, {Cell: [2]int{-1, 3}}},
		},
	}
}

func (v *revealVector) run() {
	rock := rockOf(v.Rock)
	seen := explore.New(rock.W(), rock.H())
	for i := range v.Visits {
		added := explore.Reveal(rock, seen, v.Visits[i].Cell[0], v.Visits[i].Cell[1])
		v.Visits[i].Added = len(added)
		v.Visits[i].Explored = drawn(rock, seen)
	}
}

// cellsVector is a set as its rows (a cell uncovered is '#'), the encoding's format and the bytes, base64.
type cellsVector struct {
	Name   string `json:"name"`
	Notes  string `json:"notes"`
	Rows   rows   `json:"rows"`
	Format string `json:"format"`
	Data   string `json:"data"`
}

type invalidVector struct {
	Name  string       `json:"name"`
	Notes string       `json:"notes"`
	W     int          `json:"w"`
	H     int          `json:"h"`
	Bad   []badEncoded `json:"bad"`
}

type badEncoded struct {
	Why  string `json:"why"`
	Data string `json:"data"`
}

func setOf(r rows) *explore.Cells {
	c := explore.New(len(r[0]), len(r))
	for z, row := range r {
		for x, ch := range row {
			if ch == '#' {
				c.Set(x, z)
			}
		}
	}
	return c
}

func rowsOf(c *explore.Cells) rows {
	out := make(rows, c.H())
	for z := range out {
		var b strings.Builder
		for x := range c.W() {
			if c.Has(x, z) {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		out[z] = b.String()
	}
	return out
}

func cellsScenarios() []cellsVector {
	hall := revealScenarios()[0]
	hall.run()
	checker := make(rows, 16)
	for z := range checker {
		checker[z] = strings.Repeat("#.", 8)
		if z%2 == 1 {
			checker[z] = strings.Repeat(".#", 8)
		}
	}
	single := flat(64, 64)
	single[10] = single[10][:20] + "#" + single[10][21:]
	odd := flat(13, 7)
	odd[0] = "#" + odd[0][1:]
	odd[6] = odd[6][:12] + "#"
	top := make(rows, 5)
	for z := range top {
		top[z] = strings.Repeat("#", 7)
	}
	var blob rows
	for _, row := range hall.Visits[0].Explored {
		blob = append(blob, strings.NewReplacer("~", ".", "#", "#").Replace(strings.ReplaceAll(row, ".", "#")))
	}
	return []cellsVector{
		{Name: "empty", Notes: "Nothing uncovered: one run of unset cells.", Rows: flat(24, 16)},
		{Name: "full", Notes: "Everything uncovered: a run of none, then one of all.", Rows: top},
		{Name: "one-cell", Notes: "A single cell in a 64 by 64 grid.", Rows: single},
		{
			Name:  "odd-size",
			Notes: "A grid whose cells don't fill the last byte, with the first and the last cell set.",
			Rows:  odd,
		},
		{
			Name:  "circle",
			Notes: "The open hall's circle: a blob, which the runs hold in far fewer bytes than the raw bits.",
			Rows:  blob,
		},
		{
			Name:  "tie",
			Notes: "Eight empty cells: the raw bits and the runs are two bytes each, and a tie goes to the raw bits.",
			Rows:  flat(8, 1),
		},
		{
			Name:  "checkerboard",
			Notes: "Alternate cells: every run is one cell, so the raw bits are far the smaller.",
			Rows:  checker,
		},
	}
}

func (v *cellsVector) run() {
	enc := explore.Encode(setOf(v.Rows))
	v.Format = map[byte]string{0: "raw", 1: "runs"}[enc[0]]
	v.Data = base64.StdEncoding.EncodeToString(enc)
}

func invalidScenario() invalidVector {
	b := func(b ...byte) string { return base64.StdEncoding.EncodeToString(b) }
	return invalidVector{
		Name:  "invalid",
		Notes: "Byte strings a 5 by 3 grid (15 cells) can't read: each must be refused.",
		W:     5,
		H:     3,
		Bad: []badEncoded{
			{Why: "empty", Data: b()},
			{Why: "an unknown format", Data: b(2, 0, 0)},
			{Why: "raw bits of the wrong length", Data: b(0, 1)},
			{Why: "raw bits with a cell set past the grid", Data: b(0, 0, 0x80)},
			{Why: "runs that cover fewer cells than the grid", Data: b(1, 14)},
			{Why: "runs that cover more cells than the grid", Data: b(1, 16)},
			{Why: "a run that doesn't end", Data: b(1, 0x80)},
			{Why: "a run past the grid", Data: b(1, 3, 20)},
		},
	}
}

func writeOrCompare(t *testing.T, name string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := filepath.Join(vectorsDir, name+".json")
	if *update {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	have, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v (run with -update)", path, err)
	}
	if !bytes.Equal(have, data) {
		t.Errorf("%s is not what the scenario makes: run with -update and read the diff", path)
	}
}

func TestRevealVectors(t *testing.T) {
	t.Parallel()
	for _, v := range revealScenarios() {
		t.Run(v.Name, func(t *testing.T) {
			v.run()
			writeOrCompare(t, "reveal-"+v.Name, v)
		})
	}
}

func TestCellSetVectors(t *testing.T) {
	t.Parallel()
	for _, v := range cellsScenarios() {
		t.Run(v.Name, func(t *testing.T) {
			v.run()
			writeOrCompare(t, "cells-"+v.Name, v)
			got, err := explore.Decode(mustDecode(t, v.Data), len(v.Rows[0]), len(v.Rows))
			if err != nil || !slices.Equal(rowsOf(got), v.Rows) {
				t.Fatalf("round trip gave %v (%v)", rowsOf(got), err)
			}
		})
	}
	v := invalidScenario()
	writeOrCompare(t, "cells-invalid", v)
	for _, bad := range v.Bad {
		if _, err := explore.Decode(mustDecode(t, bad.Data), v.W, v.H); !errors.Is(err, explore.ErrEncoding) {
			t.Errorf("%s: err = %v, want ErrEncoding", bad.Why, err)
		}
	}
}

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// What the vectors' drawings claim, checked in numbers: the circle's cell count, the corridor's reach, and that a body adds only what is new.
func TestTheRulesNumbers(t *testing.T) {
	t.Parallel()
	hall := rockOf(flat(41, 41))
	seen := explore.New(41, 41)
	added := explore.Reveal(hall, seen, 20, 20)
	if len(added) != 197 || seen.Count() != 197 { // the lattice points within a radius of 8
		t.Fatalf("a circle of 8 cells added %d cells (%d uncovered), want 197", len(added), seen.Count())
	}
	if !slices.IsSorted(added) {
		t.Fatal("added cells aren't in ascending order")
	}
	if again := explore.Reveal(hall, seen, 20, 20); again != nil {
		t.Fatalf("re-entering added %d cells", len(again))
	}
	if next := explore.Reveal(hall, seen, 21, 20); len(next) != 17 { // the new edge of a circle moved one cell
		t.Fatalf("a step added %d cells, want 17", len(next))
	}
	if cx, cz := explore.CellOf(5.99, 6.0); cx != 2 || cz != 3 {
		t.Fatalf("CellOf(5.99, 6) = (%d, %d), want (2, 3)", cx, cz)
	}
	if cx, _ := explore.CellOf(-0.1, 0); cx != -1 {
		t.Fatalf("CellOf(-0.1, 0) = %d, want -1: a point left of the place is off it", cx)
	}
}
