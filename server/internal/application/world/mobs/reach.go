package mobs

import (
	"math"
	"slices"
	"time"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/nav"
)

const (
	reachSamples = 16                      // points tried round a player on each ring for a spot a mob reaches them from
	cutKept      = 1500 * time.Millisecond // how long an answer holds while the player stays put: shorter than the 3 s it counts toward
)

// cutOff is whether a mob can't reach a player, as worked out when they stood at at, feet at y, at tick.
type cutOff struct {
	id   kernel.CharacterID
	at   nav.Point
	y    float64
	tick uint64
	is   bool
}

// cannotReach reports whether no spot on mb's rings round p is one it can walk to inside its leash, with one of its attacks reaching p from there (climbing.md section 4). The answer holds while p stays put and for cutKept, and it's worked out only for a mob whose attack doesn't land from where it stands.
func (a *Arena) cannotReach(mb *mob, p Body) bool {
	c := &mb.cut
	if c.id == p.ID && a.tick < c.tick+a.ticks(cutKept) && nav.Distance(c.at, p.at()) <= repathMoved && math.Abs(c.y-p.Y) <= repathMoved/4 {
		return c.is
	}
	*c = cutOff{id: p.ID, at: p.at(), y: p.Y, tick: a.tick, is: !a.reachableFrom(mb, p)}
	return c.is
}

// reachableFrom reports whether a spot on one of mb's rings round p, out to the one at its reach's edge, is one it may walk to within its leash and reach p from.
func (a *Arena) reachableFrom(mb *mob, p Body) bool {
	r := mb.def.Radius
	flooded := false // the flood is the dear part: it waits for a spot that stands and reaches
	for ring := range rings {
		radius := ringRadius(mb, p, ring)
		if radius-p.Radius > mb.reach() {
			break
		}
		gap := radius - p.Radius - r
		for k := range reachSamples {
			sin, cos := math.Sincos(float64(2*math.Pi*float64(k)) / reachSamples)
			at := nav.Point{X: p.X + float64(radius*sin), Z: p.Z + float64(radius*cos)}
			if !a.standable(mb, at) || !mb.reachesAnyFrom(gap, a.groundAt(at.X, at.Z, mb.y, mb.params.Step), p) {
				continue
			}
			if !flooded {
				a.finder.Flood(a.m.Grid(), mb.at(), r, mb.home, a.leash(mb))
				flooded = true
			}
			if a.finder.Reached(a.m.Grid(), at) {
				return true
			}
		}
	}
	return false
}

// reachesAnyFrom is whether any of the mob's attacks, from feet at height y with a gap from its edge to p's, would reach them.
func (mb *mob) reachesAnyFrom(gap, y float64, p Body) bool {
	for k := range mb.def.Attacks {
		if mb.reachesFrom(k, gap, y, p) {
			return true
		}
	}
	return false
}

// standable reports whether mb may stand at at: inside its leash, out of portals and towns, on ground its body fits; Reached says whether it can walk there.
func (a *Arena) standable(mb *mob, at nav.Point) bool {
	r := mb.def.Radius
	return nav.Distance(at, mb.home) <= a.leash(mb) && a.offPortals(at, r) && !a.inTown(at) && a.m.Grid().Fits(at, r)
}

// reachesFrom is whether attack k, from feet at height y with a gap from the mob's edge to p's, would reach them, but for a shot's way past solids.
func (mb *mob) reachesFrom(k int, gap, y float64, p Body) bool {
	at := mb.def.Attacks[k]
	switch at.Kind {
	case gamedata.Front:
		return gap <= at.Reach && mb.spansAt(y, p, 0)
	case gamedata.Leap:
		return gap <= at.Distance+at.Spread && mb.spansAt(y, p, at.Spread)
	case gamedata.Rush:
		return gap <= mb.distance(k) && mb.spansAt(y, p, 0)
	case gamedata.Shot:
		mid := y + mb.def.Height/2
		return gap+mb.def.Radius <= at.Range+at.Size/2 && p.Y <= mid+at.Size/2 && p.Y+p.Height >= mid-at.Size/2
	case gamedata.Around:
		return gap <= at.Spread && mb.spansAt(y, p, at.Spread)
	}
	return false
}

// spansAt is whether p's height meets the mob's, standing with its feet at y, grown by grow above and below.
func (mb *mob) spansAt(y float64, p Body, grow float64) bool {
	return p.Y <= y+mb.def.Height+grow && p.Y+p.Height >= y-grow
}

// forgets reports whether mb leaves p out of its reckoning.
func (mb *mob) forgets(id kernel.CharacterID) bool { return slices.Contains(mb.ignored, id) }

// leaveOut is mb's turn on a target it couldn't reach for stuckFor: it turns to a player it can, the one whose blow reached it within the provoke, else one in sight; with nobody it gives up, back at full HP, untouchable till it's home, and the players in sight it couldn't reach are out of its reckoning till then.
func (a *Arena) leaveOut(mb *mob, p Body) {
	mb.ignored = append(mb.ignored, p.ID)
	if next, ok := a.reachable(mb); ok {
		a.take(mb, next.ID)
		mb.path, mb.pathFor, mb.claimFor, mb.waiting, mb.movedAt = nil, kernel.CharacterID{}, kernel.CharacterID{}, false, a.tick
		return
	}
	mb.hp, mb.evading, mb.changed = mb.def.HP, true, true
	mb.statuses.Clear()
	near := a.playersNear(mb.x, mb.z, mb.x, mb.z, a.data.MobRules().Sight)
	for i, ok := near.next(); ok; i, ok = near.next() {
		if q := a.players[i]; a.sees(mb, q) && !mb.forgets(q.ID) {
			mb.ignored = append(mb.ignored, q.ID)
		}
	}
	a.giveUp(mb)
	a.goHome(mb)
}

// reachable is the player mb turns to: its provoker if it can reach them, else the nearest in sight it can.
func (a *Arena) reachable(mb *mob) (Body, bool) {
	if p, ok := a.provokerOf(mb, a.players); ok && !a.cannotReach(mb, p) {
		return p, true
	}
	var best Body
	found := false
	near := a.playersNear(mb.x, mb.z, mb.x, mb.z, a.data.MobRules().Sight)
	for i, ok := near.next(); ok; i, ok = near.next() {
		p := a.players[i]
		if !a.sees(mb, p) || mb.forgets(p.ID) || a.cannotReach(mb, p) {
			continue
		}
		if !found || nav.Distance(p.at(), mb.at()) < nav.Distance(best.at(), mb.at()) {
			best, found = p, true
		}
	}
	return best, found
}
