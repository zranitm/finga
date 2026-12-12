package instance

import (
	"time"

	model "finga/internal/model/world"
	"finga/internal/shared/explore"
)

// exploreEvery is the longest a changed map waits to be saved while its player explores (dungeon-maps.md section 4); the regular checkpoint carries it too, and so does the one taken as they leave.
const exploreEvery = 10 // seconds

// exploring is what a player has uncovered of the place they are in.
type exploring struct {
	seen  *explore.Cells
	count int    // the reachable cells uncovered, as the percentage counts
	cell  [2]int // the cell the player was last in, so a reveal runs when they move into a new one
	dirty bool   // changed since the last save was queued
	next  uint64 // the earliest tick the next save is queued for a change
	carry uint64 // the checkpoints taken before this tick carry the map, so a newer checkpoint replacing an unsaved one never loses it
}

// startExploring opens the map the player stored of this place, or an empty one, reveals what's round them at the gate and tells them what they have uncovered, once; only a place below keeps a map.
func (i *Instance) startExploring(p *player) {
	if i.exploration.place == nil || !i.mode().allows(canExplore) || p.bot != nil {
		return
	}
	seen := explore.New(i.exploration.place.Rock.W(), i.exploration.place.Rock.H())
	if rec := p.Explored; rec != nil && rec.Place == i.m.ID {
		if got, err := explore.Decode(rec.Cells, seen.W(), seen.H()); err != nil {
			i.log.Warn(
				"a stored map of a place couldn't be read; the player starts it again",
				"character_id",
				p.ID,
				"place",
				i.m.ID,
				"err",
				err,
			)
		} else {
			seen = got
		}
	}
	p.Explored = nil
	p.explore = &exploring{seen: seen, count: i.exploration.place.Explored(seen), cell: [2]int{-1, -1}}
	i.reveal(p)
	p.private = append(
		p.private,
		model.Explored{
			Place:     i.m.ID,
			Cells:     explore.Encode(p.explore.seen),
			Explored:  p.explore.count,
			Reachable: i.exploration.place.Total,
		},
	)
}

// reveal uncovers what the player's cell sees when they have moved into a new one.
func (i *Instance) reveal(p *player) {
	e := p.explore
	cx, cz := explore.CellOf(p.state.X, p.state.Z)
	if e.cell == [2]int{cx, cz} {
		return
	}
	e.cell = [2]int{cx, cz}
	added := explore.Reveal(i.exploration.place.Rock, e.seen, cx, cz)
	if len(added) == 0 {
		return
	}
	for _, k := range added {
		if i.exploration.place.Reachable.Has(k%e.seen.W(), k/e.seen.W()) {
			e.count++
		}
	}
	e.dirty = true
}

// exploration is a place below's map of what its players have uncovered; a region and a match's map have none.
type exploration struct{ place *explore.Place }

var _ component = (*exploration)(nil)

// step runs each living player's reveal, and queues a save of a changed map at most every exploreEvery seconds.
func (e *exploration) step(i *Instance) {
	if e.place == nil {
		return
	}
	for _, id := range i.order {
		p := i.players[id]
		if p.explore == nil || p.dead {
			continue
		}
		i.reveal(p)
		if e := p.explore; e.dirty && i.tick >= e.next {
			e.next = i.tick + i.ticksFor(exploreEvery*time.Second)
			i.checkpoint(p)
		}
	}
}

// exploredSave is the map to write with a checkpoint taken now: the whole of it while it changed lately, so what a newer checkpoint replaces isn't lost; nil when nothing changed lately.
func (i *Instance) exploredSave(p *player) *model.ExploredRecord {
	e := p.explore
	if e == nil || (!e.dirty && i.tick >= e.carry) {
		return nil
	}
	if e.dirty {
		e.dirty = false
		e.carry = i.tick + 2*i.ticksFor(i.tuning.CheckpointInterval)
	}
	return &model.ExploredRecord{Place: i.m.ID, Cells: explore.Encode(e.seen), Count: e.count}
}
