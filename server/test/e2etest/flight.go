package e2etest

import (
	"math"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/nav"
	"finga/pkg/wsconn"
)

// Sight is the player's own view in one frame, as flight and climbing read it: the frame's tick and the input the server had applied by then, where the body is, whether it stands, flies or climbs, and the beats spent.
type Sight struct {
	Tick                 uint64
	Ack                  uint32
	X, Y, Z              float64
	OnGround, Flying, Cl bool
	Beats                int32
	Plunging             bool
}

// Sights is the frames' sights of one player.
type Sights struct {
	id  string
	All []Sight
}

// Sights starts a recording of the looter's own frames.
func (l *Looter) Sights() *Sights { return &Sights{id: l.ID} }

// Take notes m, a Delta carrying the player's own view.
func (r *Sights) Take(m wsconn.Message) {
	d, ok := m.Data.(*clientv1.Delta)
	if !ok {
		return
	}
	for _, v := range d.GetPlayers() {
		if v.GetId() == r.id {
			r.All = append(
				r.All,
				Sight{
					Tick:     m.Tick,
					Ack:      d.GetAckSeq(),
					X:        v.GetX(),
					Y:        v.GetY(),
					Z:        v.GetZ(),
					OnGround: v.GetOnGround(),
					Flying:   v.GetFlying(),
					Cl:       v.GetClimb() != nil && v.GetClimb().GetKind() != 0,
					Beats:    d.GetOwnState().GetBeats(),
					Plunging: v.GetPlunging(),
				},
			)
		}
	}
}

// Last is the newest sight, and whether there is one.
func (r *Sights) Last() (Sight, bool) {
	if len(r.All) == 0 {
		return Sight{}, false
	}
	return r.All[len(r.All)-1], true
}

// EdgeSpot is a plateau's west edge on the test region, its face 4 m or more high, with level ground 12 m back on the plateau and 3 m out at the foot: From is a place on the plateau 5 m back from the edge, where a player walking west comes to the face; Foot a place 3 m out from the face at its foot, where a player walking east comes up to it; and the heights of the plateau and of the ground at its foot.
type EdgeSpot struct {
	From, Foot      gamedata.Point
	Plateau, Ground float64
}

// EdgeSpotOf finds a plateau's west edge, level along 12 m of its ground back from it.
func EdgeSpotOf(t testing.TB) EdgeSpot {
	t.Helper()
	data := gamedatatest.Shipped(t)
	m, ok := data.Map("test_region")
	if !ok {
		t.Fatal("no test_region")
	}
	p := data.Movement()
	g := m.Geometry
	// scan each row west to east for a rise: open ground, then a face, then higher open ground
	for z := 4.5; z < g.SizeZ-4; z += 1 {
		for x := 6.0; x < g.SizeX-20; x += 0.5 {
			if !g.Terrain.Faced(x, z) || g.Terrain.Faced(x-0.5, z) || g.Terrain.Walled(x, z) {
				continue
			}
			foot := g.Terrain.Height(x-1, z)
			// the face runs east from x to the first open cell; the plateau lies beyond it
			end := x
			for end < x+9 && g.Terrain.Barred(end, z) {
				end += 0.25
			}
			top := g.Terrain.Height(end+2, z)
			if top-foot < 4 || g.Terrain.Barred(end+2, z) {
				continue
			}
			// a plateau's west edge is where the ground rises to the east; the player starts on it and walks west
			level := true
			for d := 1.0; d <= 3; d += 0.5 { // the foot
				level = level && math.Abs(g.Terrain.Height(x-d, z)-foot) < 0.05 &&
					nav.FitsAt(g, p.Step, nav.Point{X: x - d, Z: z}, p.Radius)
			}
			for d := 2.0; d <= 12; d += 0.5 {
				level = level && math.Abs(g.Terrain.Height(end+d, z)-top) < 0.05 &&
					nav.FitsAt(g, p.Step, nav.Point{X: end + d, Z: z}, p.Radius)
			}
			if level {
				return EdgeSpot{
					From:    gamedata.Point{X: end + 5, Z: z},
					Foot:    gamedata.Point{X: x - 3, Z: z},
					Plateau: top,
					Ground:  foot,
				}
			}
		}
	}
	t.Fatal("no plateau edge with level ground back from it on the test region")
	return EdgeSpot{}
}

// Standing reports whether sight stands still on the ground.
func (s Sight) Standing() bool { return s.OnGround && !s.Flying && !s.Cl }
