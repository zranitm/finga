// Package steer walks a bot as a player's keys would: the keys toward a way, the yaw to a point, a walker along nav paths, and the stall it watches for. cmd/tools/bot and a match's bots both walk with it.
package steer

import (
	"math"
	"time"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

const (
	waypointReach = 0.3         // metres from a path's waypoint the walker turns to the next, at the least
	strideReach   = 0.6         // of the stride the body made since the last call, the reach at the most, so a stride can't step past a waypoint's reach
	mostReach     = 1.0         // metres, however far the body moved
	repathEvery   = time.Second // a path is found again this often, or sooner when its end moves
	repathMoved   = 1.0         // metres its end may move before the path is found again
	progressEvery = time.Second // a walker that keeps its path finds it again when no waypoint has been reached for this long: a body that sees the world late and strides past a waypoint by more than its reach circles it, which the per-second search of Keys always undid
	strayReach    = 3.0         // metres from its next waypoint a body that keeps its path may be before the path is found again: waypoints are a cell apart and the walker turns to the next within a metre, so past this a knockback, a slide or a hop has taken it off the path
	stallMoved    = 0.05        // metres a body pressing a way must move in stallFor decisions not to have stalled
	stallFor      = 4           // decisions
	asideFor      = 2           // decisions a stalled walker steps aside
)

// KeysToward are the keys whose way is nearest (dx, dz), x east and z north: one key, or two for a diagonal, each within 22.5° of the way.
func KeysToward(dx, dz float64) sim.Input {
	l := math.Hypot(dx, dz)
	if l == 0 {
		return sim.Input{}
	}
	s := l * math.Sin(math.Pi/8)
	return sim.Input{Right: dx > s, Left: dx < -s, Up: dz > s, Down: dz < -s}
}

// YawTo is the aim from one point to another: radians from north toward east.
func YawTo(from, to nav.Point) float32 {
	return float32(math.Atan2(to.X-from.X, to.Z-from.Z))
}

// wayOf is the way an input's keys press, x east and z north, each -1, 0 or 1.
func wayOf(in sim.Input) [2]int {
	key := func(plus, minus bool) int {
		switch {
		case plus && !minus:
			return 1
		case minus && !plus:
			return -1
		}
		return 0
	}
	return [2]int{key(in.Right, in.Left), key(in.Up, in.Down)}
}

// Walker turns nav paths into keys, finding the path again when its end moves, a second on, or after a stall; KeepKeys finds it again only when its end moves, after a stall, or when the body has left it. Its zero value is ready.
type Walker struct {
	finder nav.Finder
	path   []nav.Point
	mapID  string
	to     nav.Point
	found  time.Duration
	moved  time.Duration // when the path was found, or a waypoint of it last reached
	none   bool          // the last search found no way
	stalls int           // since it last reached a waypoint
	aside  int           // decisions left stepping aside
	at     nav.Point
	walked bool // at is where the body was at the last call
}

// Keys walks a body of radius r from from toward to on m by its walk grid g, round what's in the way, jumping then stepping aside at a stall.
func (w *Walker) Keys(
	m *gamedata.Map,
	g *nav.Grid,
	r float64,
	from, to nav.Point,
	now time.Duration,
	stalled bool,
) sim.Input {
	return w.keys(m, g, r, from, to, now, stalled, false)
}

// KeepKeys is Keys for a walker that keeps and follows its path: it looks again only when its end moves or its map changes, after a stall (a solid or a mob in the way), when the body is farther than strayReach from its next waypoint, as a knockback, a slide or a hop leaves it, and when no waypoint has been reached for progressEvery. A walker with no way looks again each second, as Keys' does. The test bots, the load bots and the e2e kit walk with it, and the game's own match bots with Keys.
func (w *Walker) KeepKeys(
	m *gamedata.Map,
	g *nav.Grid,
	r float64,
	from, to nav.Point,
	now time.Duration,
	stalled bool,
) sim.Input {
	return w.keys(m, g, r, from, to, now, stalled, true)
}

func (w *Walker) keys(
	m *gamedata.Map,
	g *nav.Grid,
	r float64,
	from, to nav.Point,
	now time.Duration,
	stalled, keep bool,
) sim.Input {
	again := now-w.found > repathEvery
	if keep {
		again = w.none && again ||
			len(w.path) > 0 && (nav.Distance(from, w.path[0]) > strayReach || now-w.moved > progressEvery)
	}
	if w.mapID != m.ID || nav.Distance(w.to, to) > repathMoved || again || (!w.none && (stalled || len(w.path) == 0)) {
		leash := math.Hypot(m.Geometry.SizeX, m.Geometry.SizeZ)
		w.path = w.finder.Path(g, from, to, r+gamedata.BotPathMargin, from, leash)
		if len(w.path) == 0 {
			w.path = w.finder.Path(g, from, to, r, from, leash)
		}
		if n := len(w.path); n > 0 {
			w.path[n-1] = to
		}
		w.mapID, w.to, w.found, w.moved, w.none = m.ID, to, now, now, len(w.path) == 0
	}
	reach := waypointReach
	if w.walked {
		reach = min(max(reach, strideReach*nav.Distance(from, w.at)), mostReach)
	}
	w.at, w.walked = from, true
	for len(w.path) > 1 && (nav.Distance(from, w.path[0]) < reach || keep && passed(from, w.path[0], w.path[1])) {
		w.path, w.stalls, w.moved = w.path[1:], 0, now
	}
	next := to
	if len(w.path) > 0 {
		next = w.path[0]
	}
	dx, dz := next.X-from.X, next.Z-from.Z
	if stalled {
		w.stalls++
		if w.stalls%2 == 1 {
			in := KeysToward(dx, dz)
			in.Jump = true
			return in
		}
		w.aside = asideFor
	}
	if w.aside > 0 {
		w.aside--
		side := float64(w.stalls%4 - 1) // 1 at the second stall, -1 at the fourth
		return KeysToward(-dz*side, dx*side)
	}
	return KeysToward(dx, dz)
}

// passed is whether a body at from, within mostReach of the waypoint a, has gone past it toward b: a keeping walker that strides by a waypoint by more than its reach, as one seeing the world late does, would circle it.
func passed(from, a, b nav.Point) bool {
	return nav.Distance(from, a) < mostReach && float64((from.X-a.X)*(b.X-a.X))+float64((from.Z-a.Z)*(b.Z-a.Z)) > 0
}

// Lost reports whether the last search found no way to the walker's end.
func (w *Walker) Lost() bool { return w.none }

// Stall finds a body pressing one way on the ground that barely moves, counting only frames that could move it. Its zero value is ready.
type Stall struct {
	at    nav.Point
	way   [2]int
	count int
}

// Stalled takes a decision's position and the input held into it, and reports whether the body has just stalled.
func (s *Stall) Stalled(at nav.Point, onGround bool, held sim.Input) bool {
	way := wayOf(held)
	if !onGround || way == ([2]int{}) || way != s.way || nav.Distance(at, s.at) >= stallMoved {
		s.count, s.at, s.way = 0, at, way
		return false
	}
	s.count++
	if s.count < stallFor {
		return false
	}
	s.count = 0
	return true
}
