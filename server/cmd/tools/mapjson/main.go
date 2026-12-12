// Command mapjson writes each map's geometry as Go builds it, with its art and without its boss, for the client (3d-world.md section 4); a region's names its bake, which draws the rest.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/load"
	"finga/internal/shared/mapfile"
	"finga/internal/shared/regiongen"
	"finga/internal/shared/sim"
)

// Map is one map as the client reads it.
type Map struct {
	ID             string        `json:"id"`
	Ground         string        `json:"ground"` // art keys
	Sky            string        `json:"sky"`
	Geometry       *sim.Geometry `json:"geometry,omitempty"` // none for a region, whose bake holds its ground
	BoxModels      []Model       `json:"box_models"`         // one per geometry box, in order
	CylinderModels []string      `json:"cylinder_models"`
	Props          []Prop        `json:"props"`
	Portals        []Portal      `json:"portals"`
	PrepWall       *Wall         `json:"prep_wall,omitempty"` // a pvp map's, standing before each round
	Region         *Region       `json:"region,omitempty"`    // a region's bake, which draws its ground, solids and props: it has no models
	Waypoints      []Waypoint    `json:"waypoints,omitempty"` // a region's, which the map window marks
	Battle         *Battle       `json:"battle,omitempty"`    // a battle map's sides and points
}

// Battle is a battle map's sides as the client reads them: each side's base, the cylinders each side's geometry gains as the server's Kept appends them after its own, the other side's base standing, and the capture points.
type Battle struct {
	Bases  [2]Circle         `json:"bases"`
	Kept   [2][]sim.Cylinder `json:"kept"`
	Points []CapturePoint    `json:"points"`
}

// Circle is a base's ground.
type Circle struct {
	At     [2]float64 `json:"at"`
	Radius float64    `json:"radius"`
}

// CapturePoint is a battle's point, in the map's order, as MatchState's points are.
type CapturePoint struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	At     [2]float64 `json:"at"`
	Radius float64    `json:"radius"`
}

// Waypoint is a region's waypoint as the client draws its stone and the map window marks it: the stone's spot and the ground's height there, and whether it's in the region's main town, open to a teleport unfound.
type Waypoint struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	At     [2]float64 `json:"at"`
	Ground float64    `json:"ground"`
	Main   bool       `json:"main"`
}

// Region names the bake the client reads a region's looks from, web/public/regions/<id>/<hash>.
type Region struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

// Wall is a pvp map's prep wall: its boxes and cylinders on the map's terrain, and their models in order.
type Wall struct {
	Boxes          []sim.Box      `json:"boxes"`
	Cylinders      []sim.Cylinder `json:"cylinders"`
	BoxModels      []Model        `json:"box_models"`
	CylinderModels []string       `json:"cylinder_models"`
}

// Model is a box's model and its turn from facing north toward east, in degrees.
type Model struct {
	Model string  `json:"model"`
	Yaw   float64 `json:"yaw"`
}

// Prop is looks only: one model at a spot, or a scatter the client expands from its seed.
type Prop struct {
	At      *[2]float64 `json:"at,omitempty"`
	Yaw     float64     `json:"yaw,omitempty"`
	Model   string      `json:"model,omitempty"`
	Scatter *Scatter    `json:"scatter,omitempty"`
}

// Scatter is Count of one model strewn over Area, [x, z, width, depth] from its south-west corner.
type Scatter struct {
	Model string     `json:"model"`
	Area  [4]float64 `json:"area"`
	Count int        `json:"count"`
	Seed  int64      `json:"seed"`
}

// Portal is a portal's circle and the map it leads to.
type Portal struct {
	Name   string     `json:"name"`
	At     [2]float64 `json:"at"`
	Radius float64    `json:"radius"`
	To     string     `json:"to"`
}

func main() {
	data := flag.String("data", "data", "the data folder")
	out := flag.String("out", "", "the folder to write each map's <id>.json in")
	flag.Parse()
	if err := run(*data, *out); err != nil {
		fmt.Fprintln(os.Stderr, "mapjson:", err)
		os.Exit(1)
	}
}

// run checks the data as the server loads it, then writes every map to out, which it empties first.
func run(dataDir, out string) error {
	if out == "" {
		return fmt.Errorf("-out is required")
	}
	d, err := load.Dir(dataDir)
	if err != nil {
		return err
	}
	stale, err := filepath.Glob(filepath.Join(out, "*.json"))
	if err != nil {
		return err
	}
	for _, f := range stale { // only its own files: -out may name a folder with others in it
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, m := range d.Maps() {
		var cm Map
		if m.Kind == gamedata.Region {
			cm, err = region(dataDir, m)
		} else {
			cm, err = build(dataDir, m.ID, d.Movement())
		}
		if err != nil {
			return err
		}
		raw, err := json.Marshal(cm)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, m.ID+".json"), raw, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("wrote %d maps to %s\n", len(d.Maps()), out)
	return nil
}

func build(dataDir, id string, p sim.Params) (Map, error) {
	raw, err := os.ReadFile(filepath.Join(dataDir, "maps", id+".yaml"))
	if err != nil {
		return Map{}, err
	}
	var f mapfile.File
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return Map{}, fmt.Errorf("%s: %w", id, err)
	}
	built, err := mapfile.Build(id, f, p)
	if err != nil {
		return Map{}, fmt.Errorf("%s: %w", id, err)
	}
	m := Map{
		ID:             id,
		Ground:         f.Look.Ground,
		Sky:            f.Look.Sky,
		Geometry:       &built.Geometry,
		BoxModels:      []Model{},
		CylinderModels: []string{},
		Props:          []Prop{},
		Portals:        []Portal{},
	}
	for _, s := range f.Solids { // Build adds each in file order, to the boxes or the cylinders
		if s.Box != nil {
			m.BoxModels = append(m.BoxModels, Model{Model: s.Model, Yaw: s.Yaw})
		} else {
			m.CylinderModels = append(m.CylinderModels, s.Model)
		}
	}
	if len(f.PrepWall) > 0 {
		w := &Wall{
			Boxes:          built.Walled.Boxes[len(built.Geometry.Boxes):],
			Cylinders:      built.Walled.Cylinders[len(built.Geometry.Cylinders):],
			BoxModels:      []Model{},
			CylinderModels: []string{},
		}
		for _, s := range f.PrepWall {
			if s.Box != nil {
				w.BoxModels = append(w.BoxModels, Model{Model: s.Model, Yaw: s.Yaw})
			} else {
				w.CylinderModels = append(w.CylinderModels, s.Model)
			}
		}
		m.PrepWall = w
	}
	if len(f.Bases) == 2 {
		b := &Battle{Points: []CapturePoint{}}
		for s, base := range f.Bases {
			b.Bases[s] = Circle{At: base.At, Radius: base.Radius}
			b.Kept[s] = built.Kept[s].Cylinders[len(built.Geometry.Cylinders):]
		}
		for _, p := range f.Points {
			b.Points = append(b.Points, CapturePoint{ID: p.ID, Name: p.Name, At: p.At, Radius: p.Radius})
		}
		m.Battle = b
	}
	for _, pr := range f.Props {
		out := Prop{At: pr.At, Yaw: pr.Yaw, Model: pr.Model}
		if sc := pr.Scatter; sc != nil {
			out.Scatter = &Scatter{Model: sc.Model, Area: sc.Area, Count: sc.Count, Seed: sc.Seed}
		}
		m.Props = append(m.Props, out)
	}
	for _, pt := range f.Portals {
		m.Portals = append(m.Portals, Portal{Name: pt.Name, At: pt.At, Radius: pt.Radius, To: pt.To.Map})
	}
	return m, nil
}

// region is a region as the client reads it: its sky, its gates as portals, and its bake, whose chunks hold its ground and solids.
func region(dataDir string, m *gamedata.Map) (Map, error) {
	raw, err := os.ReadFile(filepath.Join(dataDir, "regions", m.ID+".yaml"))
	if err != nil {
		return Map{}, err
	}
	p, err := regiongen.Decode(raw)
	if err != nil {
		return Map{}, fmt.Errorf("%s: %w", m.ID, err)
	}
	out := Map{
		ID:             m.ID,
		Sky:            p.Look.Sky,
		BoxModels:      []Model{},
		CylinderModels: []string{},
		Props:          []Prop{},
		Portals:        []Portal{},
		Region:         &Region{ID: m.ID, Hash: m.Bake},
	}
	for _, pt := range m.Portals {
		out.Portals = append(
			out.Portals,
			Portal{Name: pt.Name, At: [2]float64{pt.At.X, pt.At.Z}, Radius: pt.Radius, To: pt.TargetMap},
		)
	}
	for _, w := range m.Waypoints {
		out.Waypoints = append(
			out.Waypoints,
			Waypoint{
				ID:     w.ID,
				Name:   w.Name,
				At:     [2]float64{w.At.X, w.At.Z},
				Ground: m.Geometry.Terrain.Height(w.At.X, w.At.Z),
				Main:   w.Main,
			},
		)
	}
	return out, nil
}
