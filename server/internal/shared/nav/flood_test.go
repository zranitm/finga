package nav_test

import (
	"testing"

	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

// A flood covers the ground a body walks to within the leash, and no cell past deep water or the leash's circle.
func TestAFloodCoversWhatABodyWalksTo(t *testing.T) {
	const n = 41
	heights := make([]float64, n*n)
	deep := make([]bool, n*n)
	for iz := range n {
		for ix := 10; ix <= 14; ix++ {
			heights[iz*n+ix], deep[iz*n+ix] = -1.5, true
		}
	}
	terrain := sim.NewTerrain(1, n, n, heights, 0.7)
	terrain.Barrier = deep
	g := sim.Geometry{SizeX: 40, SizeZ: 40, Terrain: terrain, Boxes: []sim.Box{}, Cylinders: []sim.Cylinder{}}
	grid := nav.New(g, 0.3)
	var f nav.Finder
	home := nav.Point{X: 5, Z: 20}
	f.Flood(grid, home, 0.375, home, 30)
	for _, tt := range []struct {
		name string
		at   nav.Point
		want bool
	}{
		{"where it stands", nav.Point{X: 5, Z: 20}, true},
		{"along its bank", nav.Point{X: 8, Z: 30}, true},
		{"in the water", nav.Point{X: 12, Z: 20}, false},
		{"across it", nav.Point{X: 18, Z: 20}, false},
		{"off the map", nav.Point{X: -3, Z: 20}, false},
	} {
		if got := f.Reached(grid, tt.at); got != tt.want {
			t.Errorf("%s at %v: reached %t, want %t", tt.name, tt.at, got, tt.want)
		}
	}
	f.Flood(grid, home, 0.375, home, 8)
	if f.Reached(grid, nav.Point{X: 5, Z: 30}) {
		t.Error("a point past the leash was reached")
	}
}
