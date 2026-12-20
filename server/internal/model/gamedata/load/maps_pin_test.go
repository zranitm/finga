package load_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"finga/internal/model/explore"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/regiongen"
	"finga/internal/model/sim"
)

// mapsGolden is each shipped map's digest, as loadedMapsPin writes it.
const mapsGolden = "../../../../testdata/maps/loaded.sha256"

// pinned is everything the loader makes of a map and of its plan: every field of gamedata.Map but the two walk grids, which are built from the geometry at the first call.
type pinned struct {
	ID          string
	Name        string
	Kind        gamedata.MapKind
	Start       bool
	Look        gamedata.Look
	Place       *gamedata.Point
	Geometry    sim.Geometry
	Portals     []gamedata.Portal
	Spawns      []gamedata.Spawn
	PlayerSpawn gamedata.Point
	SpawnYaw    float64
	NPCs        []gamedata.Placement
	Sides       [2][]gamedata.Spot
	Walled      sim.Geometry
	Bases       [2]gamedata.Circle
	Points      []gamedata.CapturePoint
	Kept        [2]sim.Geometry
	Bake        string
	Areas       []gamedata.Area
	AreaGrid    regiongen.AreaGrid
	Waypoints   []gamedata.Waypoint
	Under       string
	Explore     *exploreOf
}

// exploreOf is a place below's grid as its cells: the rock and the reachable ones, each as the bytes of its set cells.
type exploreOf struct {
	Rock, Reachable []int
	Total           int
}

func cells(c *explore.Cells) []int {
	var out []int
	for z := range c.H() {
		for x := range c.W() {
			if c.Has(x, z) {
				out = append(out, z*c.W()+x)
			}
		}
	}
	return out
}

// pin is m's canonical serialization: its fields in one fixed order, each slice in the order the loader made it, and each map sorted by key, so no iteration order moves it.
func pin(m *gamedata.Map) ([]byte, error) {
	p := pinned{
		ID: m.ID, Name: m.Name, Kind: m.Kind, Start: m.Start, Look: m.Look, Place: m.Place, Geometry: m.Geometry,
		Portals: m.Portals, Spawns: m.Spawns, PlayerSpawn: m.PlayerSpawn, SpawnYaw: m.SpawnYaw, NPCs: m.NPCs,
		Sides: m.Sides, Walled: m.Walled, Bases: m.Bases, Points: m.Points, Kept: m.Kept, Bake: m.Bake,
		Areas: m.Areas, AreaGrid: m.AreaGrid, Waypoints: m.Waypoints, Under: m.Under,
	}
	if e := m.Explore; e != nil {
		p.Explore = &exploreOf{Rock: cells(e.Rock), Reachable: cells(e.Reachable), Total: e.Total}
	}
	return json.Marshal(p)
}

// The loaded game data's every map, pinned to a digest each: the loader's output, whatever way it gets from a region's plan to a map, must come out the same. go test ./internal/model/gamedata/load -run TestLoadedMapsArePinned -update after a change meant to move it.
func TestLoadedMapsArePinned(t *testing.T) {
	d, err := load.Dir("../../../../data")
	if err != nil {
		t.Fatal(err)
	}
	maps := slices.Clone(d.Maps())
	slices.SortFunc(maps, func(a, b *gamedata.Map) int { return strings.Compare(a.ID, b.ID) })
	var out bytes.Buffer
	for _, m := range maps {
		raw, err := pin(m)
		if err != nil {
			t.Fatalf("%s: %v", m.ID, err)
		}
		fmt.Fprintf(&out, "%s %x\n", m.ID, sha256.Sum256(raw))
	}
	if *update {
		if err := os.WriteFile(mapsGolden, out.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(mapsGolden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf(
			"the loaded maps differ from %s (rerun with -update if the change is meant)\ngot:\n%swant:\n%s",
			mapsGolden,
			out.Bytes(),
			want,
		)
	}
}

// A field added to gamedata.Map must be pinned too: every one but the walk grids, which are built from the geometry, is in pinned.
func TestEveryMapFieldIsPinned(t *testing.T) {
	var in []string
	for f := range reflect.TypeFor[pinned]().Fields() {
		in = append(in, f.Name)
	}
	for f := range reflect.TypeFor[gamedata.Map]().Fields() {
		if f.Type.Kind() == reflect.Func {
			continue
		}
		if !slices.Contains(in, f.Name) {
			t.Errorf("gamedata.Map.%s is not in pinned", f.Name)
		}
	}
}
