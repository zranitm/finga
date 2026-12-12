package instance

import (
	"slices"

	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
)

// actionKind is what keeps a player busy: nothing, a basic attack or an active skill.
type actionKind uint8

const (
	noAction actionKind = iota
	attackAction
	skillAction
)

// action is what a player is busy with, in this map's ticks. Only the map holds it, so a map change, a death or a join starts with none.
type action struct {
	kind       actionKind
	cancelable bool   // the other kind may cut it off: every attack, and a skill its data marks
	cancelAt   uint64 // from this tick the other kind may start, if it may cut it off
	end        uint64
}

// nextStart is the first tick an action of kind may start: the cancel point when it cuts this one off, else the end.
func (a action) nextStart(kind actionKind) uint64 {
	if a.kind != kind && a.cancelable {
		return a.cancelAt
	}
	return a.end
}

// windUp is what an action has still to land, in its tick: its hit, from where the player stands then, or an early skill's start.
type windUp struct {
	at   uint64
	land func()
}

// begin starts p's action at start, landing its hit at once if it falls this tick, else when due: a skill up to castSlack early counts from start, its hit too.
func (i *Instance) begin(
	p *player,
	kind actionKind,
	start, length uint64,
	t gamedata.Timing,
	cancelable bool,
	hit func(),
) {
	i.cancelTeleport(p, model.TeleportActed)
	hitAt, cancelAt := model.ActionPoints(length, t.Hit, t.Cancel)
	p.action = action{kind: kind, cancelable: cancelable, cancelAt: start + cancelAt, end: start + length}
	i.landAt(p, start+hitAt, hit)
}

// landAt runs land in tick at: now if it has come, else with p's wind-ups, after those put before it.
func (i *Instance) landAt(p *player, at uint64, land func()) {
	if at <= i.tick {
		land()
		return
	}
	p.windUps = append(p.windUps, windUp{at: at, land: land})
}

// landWindUps lands each hit whose tick has come, before this tick's skills and attacks; outside a match's fight they are dropped.
func (i *Instance) landWindUps() {
	for _, id := range i.order {
		p := i.players[id]
		if len(p.windUps) == 0 {
			continue
		}
		if !i.fighting() {
			p.windUps = nil // outside a round's fight no blow lands, and none queued waits for the next
			continue
		}
		due := slices.DeleteFunc(slices.Clone(p.windUps), func(w windUp) bool { return w.at > i.tick })
		p.windUps = slices.DeleteFunc(p.windUps, func(w windUp) bool { return w.at <= i.tick })
		for _, w := range due {
			w.land()
		}
	}
}
