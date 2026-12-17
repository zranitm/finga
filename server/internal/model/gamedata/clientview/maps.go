package clientview

import (
	"cmp"
	"slices"

	"finga/internal/model/gamedata"
)

// MapInfo is a map as the client lists it, a match's or a region, with what the map views and the chart draw.
// Its geometry is mapjson's.
type MapInfo struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Start     bool        `json:"start"`
	Ground    *string     `json:"ground" tstype:"string | null"` // a region's ground is its bake's
	Sky       string      `json:"sky"`
	Under     *string     `json:"under" tstype:"string | null"` // a place below's region above
	Waypoints []Waypoint  `json:"waypoints"`
	Spawns    []Spawn     `json:"spawns"`
	Portals   []Portal    `json:"portals"`
	Place     *[2]float64 `json:"place" tstype:"number[] | null"`
	Areas     []Area      `json:"areas"`
	Points    []Point     `json:"points"`
	Bases     []Circle    `json:"bases"`
}

// Waypoint is a waypoint's id and what a WaypointFound toasts.
type Waypoint struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Spawn is a camp: the mob and its circle.
type Spawn struct {
	Mob    string  `json:"mob"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
}

// Portal is a gate's circle and the region it leads to.
type Portal struct {
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
	To     string  `json:"to"`
}

// Area is a region's town or hunting area with its corners, levels and boss.
type Area struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Kind   string       `json:"kind"`
	Levels *[2]int      `json:"levels" tstype:"number[] | null"` // none in a town
	Area   [][2]float64 `json:"area"`
	Boss   *Spawn       `json:"boss" tstype:"Spawn | null"`
}

// Point is a battle map's capture point.
type Point struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
}

// Circle is a battle map's base.
type Circle struct {
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
}

// MapsOf lists the match maps, then the regions, each in file order.
func MapsOf(d *gamedata.Data) []MapInfo {
	list := slices.Clone(d.Maps())
	slices.SortStableFunc(list, func(a, b *gamedata.Map) int {
		return cmp.Compare(rank(a), rank(b))
	})
	out := make([]MapInfo, 0, len(list))
	for _, m := range list {
		e := MapInfo{
			ID:        m.ID,
			Name:      m.Name,
			Kind:      string(m.Kind),
			Start:     m.Start,
			Sky:       m.Look.Sky,
			Waypoints: []Waypoint{},
			Spawns:    []Spawn{},
			Portals:   []Portal{},
			Areas:     []Area{},
			Points:    []Point{},
			Bases:     []Circle{},
		}
		if m.Look.Ground != "" {
			e.Ground = &m.Look.Ground
		}
		if m.Under != "" {
			e.Under = &m.Under
		}
		if m.Place != nil {
			e.Place = &[2]float64{m.Place.X, m.Place.Z}
		}
		for _, w := range m.Waypoints {
			e.Waypoints = append(e.Waypoints, Waypoint{ID: w.ID, Name: w.Name})
		}
		for _, s := range m.Spawns {
			e.Spawns = append(e.Spawns, Spawn{Mob: s.Mob, X: s.At.X, Z: s.At.Z, Radius: s.Radius})
		}
		for _, p := range m.Portals {
			e.Portals = append(e.Portals, Portal{Name: p.Name, X: p.At.X, Z: p.At.Z, Radius: p.Radius, To: p.TargetMap})
		}
		for _, a := range m.Areas {
			e.Areas = append(e.Areas, areaOf(a))
		}
		for _, p := range m.Points {
			e.Points = append(e.Points, Point{ID: p.ID, Name: p.Name, X: p.At.X, Z: p.At.Z, Radius: p.Radius})
		}
		if len(m.Points) > 0 { // a battle map's two bases; zero on any other
			for _, b := range m.Bases {
				e.Bases = append(e.Bases, Circle{X: b.At.X, Z: b.At.Z, Radius: b.Radius})
			}
		}
		out = append(out, e)
	}
	return out
}

// rank puts a match's map before a region.
func rank(m *gamedata.Map) int {
	if m.Kind == gamedata.Region {
		return 1
	}
	return 0
}

func areaOf(a gamedata.Area) Area {
	out := Area{ID: a.ID, Name: a.Name, Kind: string(a.Kind), Area: make([][2]float64, 0, len(a.Corners))}
	if a.Kind != gamedata.Town {
		out.Levels = &[2]int{a.MinLevel, a.MaxLevel}
	}
	for _, c := range a.Corners {
		out.Area = append(out.Area, [2]float64{c.X, c.Z})
	}
	if b := a.Boss; b != nil {
		out.Boss = &Spawn{Mob: b.Mob, X: b.At.X, Z: b.At.Z, Radius: b.Radius}
	}
	return out
}

// MapLink is a line the world chart draws, the ids of the two maps a gate joins, in id order.
type MapLink [2]string

// MapLinksOf are the chart's lines: each pair of charted maps a gate joins, once.
func MapLinksOf(d *gamedata.Data) []MapLink {
	placed := map[string]bool{}
	for _, m := range d.Maps() {
		placed[m.ID] = m.Place != nil
	}
	seen := map[MapLink]bool{}
	out := []MapLink{}
	for _, m := range d.Maps() {
		for _, p := range m.Portals {
			link := MapLink{m.ID, p.TargetMap}
			if link[0] > link[1] {
				link[0], link[1] = link[1], link[0]
			}
			if placed[link[0]] && placed[link[1]] && !seen[link] {
				seen[link] = true
				out = append(out, link)
			}
		}
	}
	slices.SortFunc(out, func(a, b MapLink) int { return cmp.Compare(a[0]+" "+a[1], b[0]+" "+b[1]) })
	return out
}
