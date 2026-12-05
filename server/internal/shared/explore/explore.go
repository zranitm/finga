// Package explore is the dungeon maps' reveal rule (dungeon-maps.md section 3): a place's ground is cut into 2 m cells, and a body that moves into a cell uncovers every cell it can reach from there within 16 m, never through cave rock, with the rock cells that touch them to draw the walls. The server runs it to keep each character's record and the client runs the same rule, in web/src/sim/explore.ts, to draw the map as they walk; testdata/explore holds the vectors both replay.
package explore

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
)

const (
	// CellM is how many metres a cell is across.
	CellM = 2
	// ReachM is how far a body uncovers round it, in a straight line from the cell it stands in.
	ReachM = 16

	reach   = ReachM / CellM // cells
	reachSq = reach * reach
)

// Cells is a set of cells of a place's grid, W cells across and H down; a cell is (x, z) at index z*W + x, and out of the grid is never in the set.
type Cells struct {
	w, h int
	bits []byte // cell i is bit i%8 of byte i/8
}

// New is the empty set over a grid of w by h cells.
func New(w, h int) *Cells {
	return &Cells{w: w, h: h, bits: make([]byte, (w*h+7)/8)}
}

// W is the grid's width in cells; H its depth.
func (c *Cells) W() int { return c.w }

// H is the grid's depth in cells.
func (c *Cells) H() int { return c.h }

func (c *Cells) in(x, z int) bool { return x >= 0 && x < c.w && z >= 0 && z < c.h }

// Has is whether (x, z) is in the set.
func (c *Cells) Has(x, z int) bool {
	if !c.in(x, z) {
		return false
	}
	i := z*c.w + x
	return c.bits[i/8]&(1<<(i%8)) != 0
}

// Set puts (x, z) in the set, and says whether it wasn't there; a cell off the grid is ignored.
func (c *Cells) Set(x, z int) bool {
	if !c.in(x, z) || c.Has(x, z) {
		return false
	}
	i := z*c.w + x
	c.bits[i/8] |= 1 << (i % 8)
	return true
}

// Count is how many cells are in the set.
func (c *Cells) Count() int {
	n := 0
	for _, b := range c.bits {
		n += bits.OnesCount8(b)
	}
	return n
}

// CellOf is the cell a point (x, z) metres from the place's corner stands in.
func CellOf(x, z float64) (cx, cz int) {
	return int(math.Floor(x / CellM)), int(math.Floor(z / CellM))
}

// Reveal uncovers, in seen, what a body standing in cell (cx, cz) sees: the cells it can walk to from there within ReachM in a straight line, over cells that aren't rock, and the rock cells that touch them. It returns the cells it added as indices z*W + x, in ascending order, none when everything was already uncovered, so a body re-entering a cell adds nothing. The body's own cell counts as open whatever the grid says, so a point on a wall's edge still starts a flood. Rock and seen are over the same grid.
func Reveal(rock, seen *Cells, cx, cz int) []int {
	if !seen.in(cx, cz) {
		return nil
	}
	const span = 2*reach + 1
	var near [span * span]bool // the flood's window, round the start
	at := func(x, z int) *bool { return &near[(z-cz+reach)*span+x-cx+reach] }
	queue := [][2]int{{cx, cz}}
	*at(cx, cz) = true
	var open [][2]int
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		open = append(open, c)
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, z := c[0]+d[0], c[1]+d[1]
			dx, dz := x-cx, z-cz
			if !seen.in(x, z) || dx*dx+dz*dz > reachSq || *at(x, z) || rock.Has(x, z) {
				continue
			}
			*at(x, z) = true
			queue = append(queue, [2]int{x, z})
		}
	}
	var added []int
	add := func(x, z int) {
		if seen.Set(x, z) {
			added = append(added, z*seen.w+x)
		}
	}
	for _, c := range open {
		add(c[0], c[1])
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if x, z := c[0]+dx, c[1]+dz; rock.Has(x, z) {
					add(x, z)
				}
			}
		}
	}
	slices.Sort(added)
	return added
}

// The encoding's formats, its first byte.
const (
	formatRaw  = 0 // the bits, 8 to a byte, cell 0 the lowest bit of byte 0
	formatRuns = 1 // alternating run lengths as uvarints, a run of unset cells first, which may be 0
)

// Encode is the set as the wire carries it (Explored.cells): the smaller of the raw bits and the run lengths, behind a byte naming which; the grid's size isn't in it, as both ends know the place's.
func Encode(c *Cells) []byte {
	raw := append([]byte{formatRaw}, c.bits...)
	runs := []byte{formatRuns}
	bit, run := false, 0
	for i := range c.w * c.h {
		if c.bit(i) == bit {
			run++
			continue
		}
		runs = binary.AppendUvarint(runs, uint64(run))
		bit, run = !bit, 1
	}
	runs = binary.AppendUvarint(runs, uint64(run))
	if len(runs) < len(raw) {
		return runs
	}
	return raw
}

func (c *Cells) bit(i int) bool { return c.bits[i/8]&(1<<(i%8)) != 0 }

// ErrEncoding is a byte string Decode can't read as a set over its grid.
var ErrEncoding = errors.New("explore: bad cell set encoding")

// Decode reads what Encode wrote, over a grid of w by h cells; anything else, including padding bits set or runs that don't add up to the grid, is an error.
func Decode(b []byte, w, h int) (*Cells, error) {
	c := New(w, h)
	total := w * h
	if len(b) == 0 {
		return nil, fmt.Errorf("%w: empty", ErrEncoding)
	}
	switch b[0] {
	case formatRaw:
		if len(b)-1 != len(c.bits) {
			return nil, fmt.Errorf("%w: %d bytes for %d cells", ErrEncoding, len(b)-1, total)
		}
		copy(c.bits, b[1:])
		if tail := total % 8; tail != 0 && c.bits[len(c.bits)-1]>>tail != 0 {
			return nil, fmt.Errorf("%w: cells set past the grid", ErrEncoding)
		}
	case formatRuns:
		i, bit, rest := 0, false, b[1:]
		for len(rest) > 0 {
			run, n := binary.Uvarint(rest)
			if n <= 0 || run > uint64(total-i) {
				return nil, fmt.Errorf("%w: run out of range", ErrEncoding)
			}
			rest = rest[n:]
			if bit {
				for k := 0; k < int(run); k++ {
					c.bits[(i+k)/8] |= 1 << ((i + k) % 8)
				}
			}
			i += int(run)
			bit = !bit
		}
		if i != total {
			return nil, fmt.Errorf("%w: runs cover %d of %d cells", ErrEncoding, i, total)
		}
	default:
		return nil, fmt.Errorf("%w: format %d", ErrEncoding, b[0])
	}
	return c, nil
}
