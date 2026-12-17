package load_test

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/nav"
	"finga/internal/model/regiongen"
	"finga/internal/model/sim"
)

// vale is a 128 m region of the fixture's mobs, a hamlet south of a meadow, with a gate to the fixture's region and back.
const vale = `
name: Vale
size: [128, 128]
cell: 2
seed: 3
look: {sky: day}
ground: {noise: {scale: 60, amplitude: 1, octaves: 2}}
edge: {width: 16, height: [6, 9], biome: meadow}
colour: {slope: 0.25, high: 20}
areas:
  - {id: hamlet, name: Hamlet, area: [[16, 16], [112, 16], [112, 48], [16, 48]], biome: meadow, kind: town}
  - {id: meadow, name: Meadow, area: [[16, 48], [112, 48], [112, 112], [16, 112]], levels: [1, 5], biome: meadow, kind: hunting,
     boss: {at: [90, 90], radius: 4, mob: slime_lord}}
camps:
  - {area: meadow, name: slimes, at: [40, 80], radius: 5, mob: green_slime, max: 3, respawn: 5s}
waypoints:
  - {id: hamlet, name: Hamlet, at: [64, 32]}
pieces:
  - {house: {area: [80, 24, 6, 6], height: 4, model: house_small}}
gates:
  - {name: west, at: [24, 64], radius: 1.6, to: {region: town, gate: to_vale}}
start: {at: [64, 28], yaw: 90}
biomes:
  meadow:
    colours: {flat: grass, slope: dirt, steep: stone, high: snow}
`

// regioned is the fixture with Vale, and the town's gate to Vale's.
func regioned(t *testing.T) map[string]string {
	t.Helper()
	files := fixture()
	files["regions/vale.yaml"] = vale
	files["world.yaml"] = strings.Replace(
		files["world.yaml"],
		"  town: [40, 50]\n",
		"  town: [40, 50]\n  vale: [70, 50]\n",
		1,
	)
	files["regions/town.yaml"] = strings.Replace(
		files["regions/town.yaml"],
		"beginning: true\n",
		"gates:\n  - {name: to_vale, at: [24, 64], radius: 1.6, to: {region: vale, gate: west}}\nbeginning: true\n",
		1,
	)
	return files
}

// Loads of one plan, kit and slope share its ground, so stacks in one process generate a region once; a plan changed by its seed gets its own.
func TestLoadsOfOnePlanShareItsGround(t *testing.T) {
	files := regioned(t)
	ground := func(files map[string]string) (sim.Geometry, string) {
		d, err := load.Dir(write(t, files))
		if err != nil {
			t.Fatal(err)
		}
		m, _ := d.Map("vale")
		return m.Geometry, m.Bake
	}
	a, aBake := ground(files)
	b, bBake := ground(files)
	if &a.Terrain.Heights[0] != &b.Terrain.Heights[0] || aBake != bBake {
		t.Error("two loads of one plan generated it twice")
	}
	files["regions/vale.yaml"] = strings.Replace(vale, "seed: 3\n", "seed: 4\n", 1)
	c, cBake := ground(files)
	if &c.Terrain.Heights[0] == &a.Terrain.Heights[0] || cBake == aBake ||
		reflect.DeepEqual(c.Terrain.Heights, a.Terrain.Heights) {
		t.Error("another seed read the first plan's ground")
	}
}

// A region on the land that gates lead to has a place on the world chart, as Willowmere does, and two places can't be on the same spot; no map is refused one that no chart shows.
func TestALandRegionHasAPlaceOnTheChart(t *testing.T) {
	files := regioned(t)
	if _, err := load.Dir(write(t, files)); err != nil {
		t.Fatal(err)
	}
	unplaced := strings.Replace(files["world.yaml"], "  vale: [70, 50]\n", "", 1)
	files["world.yaml"] = unplaced
	if _, err := load.Dir(
		write(t, files),
	); err == nil || !strings.Contains(err.Error(), "vale") ||
		!strings.Contains(err.Error(), "no place on the chart") {
		t.Fatalf("a linked region with no place: error %v", err)
	}
	files["world.yaml"] = strings.Replace(unplaced, "  town: [40, 50]\n", "  town: [40, 50]\n  vale: [44, 53]\n", 1)
	if _, err := load.Dir(write(t, files)); err == nil || !strings.Contains(err.Error(), "closer") {
		t.Fatalf("two regions on the same spot: error %v", err)
	}
}

// A region with beginning: true is where new characters start; two of them are refused.
func TestARegionMayBeWhereNewCharactersStart(t *testing.T) {
	files := regioned(t)
	files["regions/vale.yaml"] = strings.Replace(vale, "start:", "beginning: true\nstart:", 1)
	if _, err := load.Dir(write(t, files)); err == nil || !strings.Contains(err.Error(), "start is for the one") {
		t.Fatalf("two regions both start: error %v", err)
	}
	files["regions/town.yaml"] = strings.Replace(files["regions/town.yaml"], "beginning: true\n", "", 1)
	d, err := load.Dir(write(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.StartTown(); got == nil || got.ID != "vale" {
		t.Fatalf("new characters start in %+v; want vale", got)
	}
}

// Beginning is for a region with a town: a place below, which has none, or a region of hunting areas alone, is refused it.
func TestOnlyARegionOnTheLandWithATownMayBeWhereNewCharactersStart(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files func() map[string]string
	}{
		{"a place below", func() map[string]string {
			files := deep(t)
			files["regions/hollow.yaml"] = strings.Replace(hollow, "start:", "beginning: true\nstart:", 1)
			return files
		}},
		{"a region with no town", func() map[string]string {
			files := regioned(t)
			files["mobs.yaml"] = strings.Replace(files["mobs.yaml"], "  - id: slime_lord\n", "  - {id: slime_king, name: Slime King, boss: true, level: 5, hp: 900, attack: 12, damage: physical, physical_defense: 3, magic_defense: 2, accuracy: 8, evasion: 2, exp: 200, speed: 0.9375, radius: 1.5, height: 2.625, behavior: patrol, attacks: [{use: hop}], look: {model: green_blob}}\n  - id: slime_lord\n", 1)
			files["regions/vale.yaml"] = strings.Replace(strings.Replace(vale, "kind: town}", "levels: [1, 5], kind: hunting,\n     boss: {at: [40, 30], radius: 4, mob: slime_king}}", 1), "start:", "beginning: true\nstart:", 1)
			return files
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := tt.files()
			files["regions/town.yaml"] = strings.Replace(files["regions/town.yaml"], "beginning: true\n", "", 1)
			if _, err := load.Dir(
				write(t, files),
			); err == nil ||
				!strings.Contains(err.Error(), "beginning is for a region with a town") {
				t.Fatalf("error %v; want it refused as a start", err)
			}
		})
	}
}

func TestARegionLoadsAsAMapOfItsPlan(t *testing.T) {
	files := regioned(t)
	files["regions/town.yaml"] = strings.Replace(
		files["regions/town.yaml"],
		"  - {id: hunter, at: [90, 30], yaw: 180}\n",
		"",
		1,
	)
	files["regions/vale.yaml"] = strings.Replace(
		vale,
		"start:",
		"npcs:\n  - {id: hunter, at: [70, 40], yaw: 180}\nstart:",
		1,
	)
	d, err := load.Dir(write(t, files))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := d.Map("vale")
	if !ok {
		t.Fatal("no vale")
	}
	t.Run(
		"its spots are its plan's: camps as spawns, gates as portals, the start as the player spawn; and it's its own town",
		func(t *testing.T) {
			if m.Kind != gamedata.Region || m.Name != "Vale" || m.Start {
				t.Fatalf("vale %+v", m)
			}
			if m.PlayerSpawn != (gamedata.Point{X: 64, Z: 28}) || m.SpawnYaw != math.Pi/2 {
				t.Errorf("player spawn %v facing %v", m.PlayerSpawn, m.SpawnYaw)
			}
			if want := []gamedata.Spawn{
				{Mob: "green_slime", Max: 3, Respawn: 5 * time.Second, At: gamedata.Point{X: 40, Z: 80}, Radius: 5},
			}; !reflect.DeepEqual(
				m.Spawns,
				want,
			) {
				t.Errorf("spawns %+v", m.Spawns)
			}
			if want := []gamedata.Portal{
				{
					Name:         "west",
					At:           gamedata.Point{X: 24, Z: 64},
					Radius:       1.6,
					TargetMap:    "town",
					TargetPortal: "to_vale",
				},
			}; !reflect.DeepEqual(
				m.Portals,
				want,
			) {
				t.Errorf("portals %+v", m.Portals)
			}
			if want := []gamedata.Placement{
				{NPC: "hunter", At: gamedata.Point{X: 70, Z: 40}, Yaw: math.Pi},
			}; !reflect.DeepEqual(
				m.NPCs,
				want,
			) {
				t.Errorf("npcs %+v", m.NPCs)
			}
			if n, _ := d.NPC("hunter"); n.MapID != "vale" || n.At != (gamedata.Point{X: 70, Z: 40}) {
				t.Errorf("the hunter stands on %s at %v", n.MapID, n.At)
			}
		},
	)
	t.Run(
		"its ground is the generator's, its walk grid built over it, and its bake named by the bake's folder",
		func(t *testing.T) {
			p, err := regiongen.Decode([]byte(files["regions/vale.yaml"]))
			if err != nil {
				t.Fatal(err)
			}
			k, err := regiongen.DecodeKit([]byte(files["kit.yaml"]))
			if err != nil {
				t.Fatal(err)
			}
			r, err := regiongen.Generate(p, k, d.Movement())
			if err != nil {
				t.Fatal(err)
			}
			b, err := r.Bake()
			if err != nil {
				t.Fatal(err)
			}
			if m.Bake != b.Folder() || len(m.Bake) != 16 {
				t.Errorf("bake %q; want %q", m.Bake, b.Folder())
			}
			if !reflect.DeepEqual(m.Geometry, r.Geometry) {
				t.Error("its geometry isn't the generator's")
			}
			if !m.Grid().Fits(nav.Point{X: 64, Z: 28}, d.Movement().Radius) ||
				m.Grid().Fits(nav.Point{X: 83, Z: 27}, d.Movement().Radius) {
				t.Error("its walk grid has no room at the start, or room inside the house")
			}
		},
	)
	t.Run(
		"its areas and waypoints are its plan's, and a spot's area and safety are read from them",
		func(t *testing.T) {
			want := []gamedata.Area{
				{
					ID:      "hamlet",
					Name:    "Hamlet",
					Kind:    gamedata.Town,
					Corners: []gamedata.Point{{X: 16, Z: 16}, {X: 112, Z: 16}, {X: 112, Z: 48}, {X: 16, Z: 48}},
				},
				{
					ID:       "meadow",
					Name:     "Meadow",
					Kind:     gamedata.Hunting,
					MinLevel: 1,
					MaxLevel: 5,
					Boss:     &gamedata.BossSpot{Mob: "slime_lord", At: gamedata.Point{X: 90, Z: 90}, Radius: 4},
					Corners:  []gamedata.Point{{X: 16, Z: 48}, {X: 112, Z: 48}, {X: 112, Z: 112}, {X: 16, Z: 112}},
				},
			}
			if !reflect.DeepEqual(m.Areas, want) {
				t.Errorf("areas %+v", m.Areas)
			}
			// The start stands in Hamlet, so it's the main town; south of the stone is clear, so one arrives there facing north.
			if want := []gamedata.Waypoint{
				{
					ID:     "hamlet",
					Name:   "Hamlet",
					At:     gamedata.Point{X: 64, Z: 32},
					Arrive: gamedata.Point{X: 64, Z: 30},
					Main:   true,
				},
			}; !reflect.DeepEqual(
				m.Waypoints,
				want,
			) {
				t.Errorf("waypoints %+v", m.Waypoints)
			}
			for _, c := range []struct {
				x, z float64
				area int
				town bool
			}{{64, 32, 0, true}, {64, 47.9, 0, true}, {64, 48, 1, false}, {100, 100, 1, false}, {8, 64, -1, false}, {120, 120, -1, false}} {
				if a, town := m.AreaAt(c.x, c.z), m.TownAt(c.x, c.z); a != c.area || town != c.town {
					t.Errorf("at (%g, %g) area %d, town %v; want %d, %v", c.x, c.z, a, town, c.area, c.town)
				}
			}
		},
	)
	t.Run("a match's map has no bake and no areas, and is safe nowhere", func(t *testing.T) {
		pit, _ := d.Map("pit")
		if pit.Bake != "" || pit.Areas != nil || pit.Waypoints != nil || pit.AreaAt(10, 10) != -1 ||
			pit.TownAt(10, 10) {
			t.Errorf(
				"pit's bake %q, areas %v, waypoints %v, safe %v",
				pit.Bake,
				pit.Areas,
				pit.Waypoints,
				pit.TownAt(10, 10),
			)
		}
	})
}

// boxedIn are four houses 1.5 m round Vale's waypoint stone: the stone's spot fits a player, and no spot 2 m round it does.
const boxedIn = `  - {house: {area: [58, 33.5, 12, 3.5], height: 4, model: house_small}}
  - {house: {area: [58, 29, 12, 1.5], height: 4, model: house_small}}
  - {house: {area: [65.5, 30.5, 3.5, 3], height: 4, model: house_small}}
  - {house: {area: [59, 30.5, 3.5, 3], height: 4, model: house_small}}
`

// One arrives beside a stone at the first spot round it that a player fits on in the stone's area, facing north: south first, then the south diagonals, east and west, the north diagonals, and north last, as the camera looks north, and from the waypoints' live pass, a stone between it and the player hid them.
func TestAWaypointsArrivalIsTheFirstSpotRoundItThatFits(t *testing.T) {
	for _, tt := range []struct {
		name, old, replace string
		want               gamedata.Point
	}{
		{"south, on open ground", "", "", gamedata.Point{X: 64, Z: 30}},
		{"past a house filling the south and its diagonals", "pieces:\n", "pieces:\n  - {house: {area: [59, 29, 10, 2], height: 4, model: house_small}}\n", gamedata.Point{X: 66, Z: 32}},
		{"past the south and its diagonals, in the ring under the edge at z 16", "at: [64, 32]}", "at: [64, 17]}", gamedata.Point{X: 66, Z: 17}},
		{"north last, past houses round every other side", "pieces:\n", "pieces:\n  - {house: {area: [62.6, 29, 2.8, 2], height: 4, model: house_small}}\n  - {house: {area: [65.5, 28, 3, 8], height: 4, model: house_small}}\n  - {house: {area: [59.5, 28, 3, 8], height: 4, model: house_small}}\n", gamedata.Point{X: 64, Z: 34}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := regioned(t)
			files["regions/vale.yaml"] = strings.Replace(vale, tt.old, tt.replace, 1)
			d, err := load.Dir(write(t, files))
			if err != nil {
				t.Fatal(err)
			}
			m, _ := d.Map("vale")
			if w := m.Waypoints[0]; w.Arrive != tt.want || w.Yaw != 0 {
				t.Errorf("arrives at %+v facing %g; want %+v facing north", w.Arrive, w.Yaw, tt.want)
			}
		})
	}
}

func TestRegionRejections(t *testing.T) {
	const file = "regions/vale.yaml"
	tests := []struct {
		name    string
		file    string
		old     string
		replace string
		wantAll []string
	}{
		{"no name", file, "name: Vale", "name: ''", []string{file, "name"}},
		{"a key the plan doesn't have", file, "seed: 3", "seed: 3\nlevels: [1, 5]", []string{file, "levels"}},
		{"a plan the generator refuses", file, "cell: 2", "cell: 3", []string{file, "cell 3"}},

		// The areas.
		{
			"a square inside the edge in no area",
			file,
			"[[16, 16], [112, 16], [112, 48], [16, 48]]",
			"[[16, 16], [100, 16], [100, 48], [16, 48]]",
			[]string{file, "square at [100 16]", "no area"},
		},
		{
			"two areas over one square",
			file,
			"[[16, 16], [112, 16], [112, 48], [16, 48]]",
			"[[16, 16], [112, 16], [112, 52], [16, 52]]",
			[]string{file, "hamlet and meadow", "square at [16 48]"},
		},
		{"two areas of one id", file, "id: meadow", "id: hamlet", []string{file, "two areas are hamlet"}},
		{
			"an area's straight edge off the squares' lines",
			file,
			"[112, 48], [16, 48]], biome: meadow, kind: town}\n  - {id: meadow, name: Meadow, area: [[16, 48], [112, 48]",
			"[112, 50], [16, 50]], biome: meadow, kind: town}\n  - {id: meadow, name: Meadow, area: [[16, 50], [112, 50]",
			[]string{file, "area hamlet", "from [112 50] to [16 50]", "4 m lines"},
		},
		{
			"a start in no town of a region with one",
			file,
			"start: {at: [64, 28]",
			"start: {at: [64, 60]",
			[]string{file, "start at [64 60]", "no town"},
		},
		{
			"a waypoint with no room beside it",
			file,
			"pieces:\n",
			"pieces:\n" + boxedIn,
			[]string{file, "waypoint hamlet", "no spot 2 m round it"},
		},
		{"an area without a name", file, "name: Meadow", "name: ''", []string{file, "area meadow", "name"}},
		{
			"a hunting area's levels out of order",
			file,
			"levels: [1, 5]",
			"levels: [5, 1]",
			[]string{file, "area meadow", "1 <= lowest <= highest"},
		},
		{
			"a hunting area without a boss",
			file,
			", kind: hunting,\n     boss: {at: [90, 90], radius: 4, mob: slime_lord}}",
			", kind: hunting}",
			[]string{file, "area meadow", "boss"},
		},
		{
			"a town with levels",
			file,
			"biome: meadow, kind: town}",
			"levels: [1, 2], biome: meadow, kind: town}",
			[]string{file, "area hamlet", "town"},
		},
		{
			"a town with a boss",
			file,
			"biome: meadow, kind: town}",
			"biome: meadow, kind: town, boss: {at: [30, 30], radius: 4, mob: slime_lord}}",
			[]string{file, "area hamlet", "town"},
		},
		{
			"a boss standing outside its area",
			file,
			"at: [90, 90], radius: 4",
			"at: [90, 40], radius: 4",
			[]string{file, "area meadow", "slime_lord", "reaches area hamlet, outside area meadow"},
		},
		{
			"a boss circle across its area's edge",
			file,
			"at: [90, 90], radius: 4",
			"at: [90, 50], radius: 4",
			[]string{file, "slime_lord", "[90 50], 4 m round, reaches area hamlet, outside area meadow"},
		},
		{
			"a boss circle into the ring",
			file,
			"at: [90, 90], radius: 4",
			"at: [110, 90], radius: 4",
			[]string{file, "slime_lord", "reaches the ring, outside area meadow"},
		},
		{
			"a boss that isn't one",
			file,
			"radius: 4, mob: slime_lord",
			"radius: 4, mob: green_slime",
			[]string{file, "area meadow", "green_slime", "boss"},
		},
		{
			"a boss below its area's top level",
			file,
			"levels: [1, 5]",
			"levels: [1, 6]",
			[]string{file, "area meadow", "slime_lord", "level"},
		},
		{
			"a boss circle narrower than its body",
			file,
			"at: [90, 90], radius: 4",
			"at: [90, 90], radius: 1",
			[]string{file, "area meadow", "slime_lord", "narrower"},
		},
		{
			"a boss in two areas",
			file,
			"biome: meadow, kind: town}",
			"levels: [1, 5], biome: meadow, kind: hunting, boss: {at: [30, 30], radius: 4, mob: slime_lord}}",
			[]string{file, "area meadow", "slime_lord", "hamlet's already"},
		},
		{
			"a boss where it doesn't fit",
			file,
			"pieces:\n",
			"pieces:\n  - {house: {area: [87, 87, 6, 6], height: 4, model: house_small}}\n",
			[]string{file, "boss slime_lord", "fits"},
		},

		// Camps and bosses keep clear of stones, the start, gates and NPCs: the fixture's leash is 16 and its sight 9.375.
		{
			"a camp just inside a stone's reach",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [64, 56.9]",
			[]string{
				file,
				`camp "slimes"`,
				"within 19.90 m of waypoint hamlet's stone at [64 32]",
				"keeps 20 m",
				"leash",
			},
		},
		{
			"a boss just inside a stone's reach",
			file,
			"at: [90, 90], radius: 4",
			"at: [64, 55.9], radius: 4",
			[]string{file, "boss slime_lord", "within 19.90 m of waypoint hamlet's stone at [64 32]", "keeps 20 m"},
		},
		{
			"a camp in sight of a gate",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [40.3, 64]",
			[]string{file, `camp "slimes"`, "within 11.30 m of gate west at [24 64]", "keeps 11.375 m", "sight"},
		},

		// The camps.
		{
			"a camp of no area",
			file,
			"area: meadow, name: slimes",
			"area: marsh, name: slimes",
			[]string{file, "camp \"slimes\"", "marsh"},
		},
		{
			"a camp in a town",
			file,
			"area: meadow, name: slimes, at: [40, 80]",
			"area: hamlet, name: slimes, at: [40, 30]",
			[]string{file, "camp \"slimes\"", "town"},
		},
		{
			"a camp standing in another area",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [40, 30]",
			[]string{file, "camp \"slimes\"", "reaches area hamlet, outside area meadow"},
		},
		{
			"a camp across the town's edge",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [40, 50]",
			[]string{file, "camp \"slimes\"", "[40 50], 5 m round, reaches area hamlet, outside area meadow"},
		},
		{
			"a camp into the ring",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [20, 80]",
			[]string{file, "camp \"slimes\"", "reaches the ring, outside area meadow"},
		},
		{
			"a camp's mob outside its area's levels",
			file,
			"levels: [1, 5]",
			"levels: [2, 5]",
			[]string{file, "area meadow", "green_slime", "levels"},
		},
		{
			"a camp of a boss",
			file,
			"mob: green_slime",
			"mob: slime_lord",
			[]string{file, "area meadow", "slimes", "boss"},
		},
		{"a camp of none", file, "max: 3", "max: 0", []string{file, "area meadow", "slimes", "max"}},
		{
			"a camp over a gate",
			file,
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [28, 64]",
			[]string{file, "slimes", "west", "portal"},
		},

		// The spots.
		{
			"a waypoint where a player doesn't fit",
			file,
			"at: [64, 32]}",
			"at: [83, 27]}",
			[]string{file, "waypoint hamlet", "fits"},
		},
		{
			"two waypoints of one id",
			file,
			"waypoints:\n",
			"waypoints:\n  - {id: hamlet, name: Again, at: [40, 32]}\n",
			[]string{file, "two waypoints are hamlet"},
		},
		{
			"a town without a waypoint",
			file,
			"at: [64, 32]}",
			"at: [64, 80]}",
			[]string{file, "town hamlet holds no waypoint"},
		},
		{
			"a waypoint in the ring",
			file,
			"at: [64, 32]}",
			"at: [8, 64]}",
			[]string{file, "waypoint hamlet at [8 64] stands in the ring"},
		},
		{
			"the start in the ring",
			file,
			"start: {at: [64, 28]",
			"start: {at: [64, 4]",
			[]string{file, "the start at [64 4] stands in the ring"},
		},
		{
			"an npc in the ring",
			file,
			"start:",
			"npcs:\n  - {id: guide, at: [120, 64], yaw: 0}\nstart:",
			[]string{file, "NPC guide at [120 64] stands in the ring"},
		},
		{
			"a start where a player doesn't fit",
			file,
			"start: {at: [64, 28]",
			"start: {at: [83, 27]",
			[]string{file, "player_spawn", "fits"},
		},
		{
			"an npc of no npcs.yaml",
			file,
			"start:",
			"npcs:\n  - {id: stranger, at: [70, 40], yaw: 0}\nstart:",
			[]string{file, "stranger"},
		},
		{
			"an npc already on a map",
			file,
			"start:",
			"npcs:\n  - {id: guide, at: [70, 40], yaw: 0}\nstart:",
			[]string{"regions/vale.yaml", "guide", "already stands on"},
		},

		// The gates.
		{
			"two gates of one name",
			file,
			"gates:\n",
			"gates:\n  - {name: west, at: [24, 90], radius: 1.6, to: {region: town, gate: to_vale}}\n",
			[]string{file, "duplicate", "west"},
		},
		{
			"a gate to no region",
			file,
			"to: {region: town, gate: to_vale}",
			"to: {region: marsh, gate: to_vale}",
			[]string{file, "west", "marsh"},
		},
		{
			"a gate to a gate leading elsewhere",
			file,
			"gates:\n",
			"gates:\n  - {name: east, at: [100, 64], radius: 1.6, to: {region: town, gate: to_vale}}\n",
			[]string{file, "gate \"east\"", "not back"},
		},
		{
			"a gate leading to itself",
			file,
			"to: {region: town, gate: to_vale}",
			"to: {region: vale, gate: west}",
			[]string{file, "gate \"west\" leads to itself"},
		},
		{
			"a gate in the ring",
			file,
			"name: west, at: [24, 64]",
			"name: west, at: [12, 64]",
			[]string{file, "gate west at [12 64] stands in the ring"},
		},

		// Across files.
		{
			"a region one interest block holds",
			"world.yaml",
			"  behind: 1\n",
			"  behind: 3\n",
			[]string{"block", "whole"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := regioned(t)
			if !strings.Contains(files[tt.file], tt.old) {
				t.Fatalf("%s has no %q", tt.file, tt.old)
			}
			files[tt.file] = strings.Replace(files[tt.file], tt.old, tt.replace, 1)
			_, err := load.Dir(write(t, files))
			if err == nil {
				t.Fatal("loaded")
			}
			for _, w := range tt.wantAll {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
	t.Run("a camp in sight of the start", func(t *testing.T) {
		files := regioned(t)
		files[file] = strings.Replace(
			strings.Replace(files[file], "start: {at: [64, 28]", "start: {at: [100, 44]", 1),
			"name: slimes, at: [40, 80]",
			"name: slimes, at: [100, 58]",
			1,
		)
		if _, err := load.Dir(
			write(t, files),
		); err == nil ||
			!strings.Contains(
				err.Error(),
				`camp "slimes"'s circle comes within 9.00 m of the start at [100 44]; it keeps 11.375 m`,
			) {
			t.Fatalf("error %v", err)
		}
	})
	t.Run("a camp in sight of an NPC", func(t *testing.T) {
		files := regioned(t)
		files["regions/town.yaml"] = strings.Replace(
			files["regions/town.yaml"],
			"  - {id: hunter, at: [90, 30], yaw: 180}\n",
			"",
			1,
		)
		files[file] = strings.Replace(files[file], "start:", "npcs:\n  - {id: hunter, at: [40, 95], yaw: 0}\nstart:", 1)
		if _, err := load.Dir(
			write(t, files),
		); err == nil ||
			!strings.Contains(
				err.Error(),
				`camp "slimes"'s circle comes within 10.00 m of NPC hunter at [40 95]; it keeps 11.375 m`,
			) {
			t.Fatalf("error %v", err)
		}
	})
	t.Run("a camp or boss exactly on the line", func(t *testing.T) {
		for _, edit := range [][2]string{
			{"name: slimes, at: [40, 80]", "name: slimes, at: [64, 57]"},     // 20 m from the stone
			{"at: [90, 90], radius: 4", "at: [64, 56], radius: 4"},           // 20 m from the stone
			{"name: slimes, at: [40, 80]", "name: slimes, at: [40.375, 64]"}, // 11.375 m from the gate
		} {
			files := regioned(t)
			files[file] = strings.Replace(files[file], edit[0], edit[1], 1)
			if _, err := load.Dir(write(t, files)); err != nil {
				t.Errorf("%s: %v", edit[1], err)
			}
		}
	})
	t.Run("a region of a map's id", func(t *testing.T) {
		files := regioned(t)
		files["regions/pit.yaml"] = vale
		if _, err := load.Dir(
			write(t, files),
		); err == nil || !strings.Contains(err.Error(), "regions/pit.yaml") ||
			!strings.Contains(err.Error(), "a map has the id pit") {
			t.Fatalf("error %v", err)
		}
	})
	t.Run("one waypoint id in two regions", func(t *testing.T) {
		files := regioned(t)
		files["regions/dale.yaml"] = strings.Replace(
			vale,
			"  - {name: west, at: [24, 64], radius: 1.6, to: {region: town, gate: to_vale}}\n",
			"",
			1,
		)
		if _, err := load.Dir(
			write(t, files),
		); err == nil ||
			!strings.Contains(err.Error(), "waypoint hamlet is in dale too") {
			t.Fatalf("error %v", err)
		}
	})
	t.Run("a region without the kit", func(t *testing.T) {
		files := regioned(t)
		delete(files, "kit.yaml")
		if _, err := load.Dir(write(t, files)); err == nil || !strings.Contains(err.Error(), "kit.yaml") {
			t.Fatalf("error %v", err)
		}
	})
}

func TestAShopsGearMayBeOneLevelOverItsRegionsTopHuntingLevel(t *testing.T) {
	t.Parallel()
	build := func(capLevel int) error {
		files := regioned(t)
		files["exp_curve.yaml"] = "level_cap: 8\nexp_to_next:\n  - {level: 1, exp: 20}\n  - {level: 2, exp: 65}\n  - {level: 3, exp: 129}\n  - {level: 4, exp: 200}\n  - {level: 5, exp: 300}\n  - {level: 6, exp: 420}\n  - {level: 7, exp: 560}\n" // a cap over the levels its shops' gear asks
		files["items.yaml"] = strings.Replace(
			files["items.yaml"],
			"leather_cap, name: Leather Cap, tab: equip, slot: hat, price: 100,",
			fmt.Sprintf("leather_cap, name: Leather Cap, tab: equip, slot: hat, price: 100, min_level: %d,", capLevel),
			1,
		)
		files["npcs.yaml"] = strings.Replace(
			files["npcs.yaml"],
			"    look: hunter\n",
			"    look: hunter\n    shop: {gear: [leather_cap]}\n",
			1,
		)
		files["regions/town.yaml"] = strings.Replace(
			files["regions/town.yaml"],
			"  - {id: hunter, at: [90, 30], yaw: 180}\n",
			"",
			1,
		)
		files["regions/vale.yaml"] = strings.Replace(
			vale,
			"start:",
			"npcs:\n  - {id: hunter, at: [70, 40], yaw: 180}\nstart:",
			1,
		)
		_, err := load.Dir(write(t, files))
		return err
	}
	if err := build(6); err != nil { // Vale's hunting levels top at 5
		t.Fatalf("a level 6 cap in Vale's shop: %v", err)
	}
	if err := build(
		7,
	); err == nil || !strings.Contains(err.Error(), "leather_cap") ||
		!strings.Contains(err.Error(), "top hunting level 5") {
		t.Fatalf("a level 7 cap in Vale's shop: %v", err)
	}
}

func TestABrokerStandsInATownOnly(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"broker", "blacksmith"} {
		t.Run(role, func(t *testing.T) { standsInATownOnly(t, role) })
	}
}

func standsInATownOnly(t *testing.T, role string) {
	build := func(at string) error {
		files := regioned(t)
		files["npcs.yaml"] = strings.Replace(
			files["npcs.yaml"],
			"    look: hunter\n",
			"    look: hunter\n    "+role+": true\n",
			1,
		)
		files["regions/town.yaml"] = strings.Replace(
			files["regions/town.yaml"],
			"  - {id: hunter, at: [90, 30], yaw: 180}\n",
			"",
			1,
		)
		files["regions/vale.yaml"] = strings.Replace(
			vale,
			"start:",
			"npcs:\n  - {id: hunter, at: "+at+", yaw: 180}\nstart:",
			1,
		)
		_, err := load.Dir(write(t, files))
		return err
	}
	if err := build("[70, 40]"); err != nil { // Vale's town
		t.Fatalf("a %s in Vale's town: %v", role, err)
	}
	if err := build(
		"[60, 80]",
	); err == nil || !strings.Contains(err.Error(), "hunter") || !strings.Contains(err.Error(), role) ||
		!strings.Contains(err.Error(), "outside a town") { // its meadow
		t.Fatalf("a %s in Vale's meadow: %v", role, err)
	}
}
