package instance

import (
	"math"
	"slices"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
)

// fall marks p at 0 HP; they go down once every hit of the tick has landed, so two who down each other on one tick both go down, an even round.
func (i *Instance) fall(p *player) {
	if !slices.Contains(i.match.falling, p) {
		i.match.falling = append(i.match.falling, p)
	}
}

// settleDowns downs those who fell this tick and are still at 0 HP, in the order they fell.
func (i *Instance) settleDowns() { i.mode().settleDowns(i) }

// settleDowns is settleDowns in a match.
func (m *match) settleDowns(i *Instance) {
	for _, p := range m.falling {
		if i.players[p.ID] == p && !p.dead && p.HP <= 0 {
			i.down(p)
		}
	}
	m.falling = m.falling[:0]
}

// scaled is a fighter's damage on another in a match, by scale.damage and their class's kit's damage factor.
func (i *Instance) scaled(by kernel.CharacterID, amount float64) int {
	return int(math.Round(amount * i.damageFactor(by)))
}

// damageFactor is what a match makes of the damage by deals: the mode's scale, and their class's kit.
func (i *Instance) damageFactor(by kernel.CharacterID) float64 {
	factor := i.match.rules.Scale.Damage
	if f, ok := i.match.fighters[by]; ok {
		factor *= i.match.rules.Kits[f.class].Damage
	}
	return factor
}

// down is a fighter at 0 HP in a match: out of the round with their action, statuses and buffs gone, as a death, but with no penalty; the round's reset brings them back, or in a battle the respawn, and the down scores for the other side.
func (i *Instance) down(p *player) {
	p.HP, p.dead, p.deadUntil = 0, true, i.downFor()
	i.scoreDown(p)
	p.held, p.pending = sim.Input{}, p.pending[:0]
	if len(p.buffs) > 0 {
		clear(p.buffs)
		i.restat(p)
	}
	p.action, p.windUps = action{}, nil
	p.moveMark, p.state.Move, p.dodgeUntil, p.blockUntil = nil, sim.Move{}, 0, 0
	p.statuses.Clear()
	p.state.Held, p.state.Slow = 0, sim.Slow{}
	p.changed = true
	i.match.fighters[p.ID].downs++
	i.events = append(i.events, model.Died{ID: p.ID, X: p.state.X, Y: p.state.Y, Z: p.state.Z})
}

// refused answers done with ErrInMatch in a match, for what a match doesn't allow: items, gear, points, traits and teleports.
func (i *Instance) refused(done chan error) bool {
	if i.mode().allows(canChange) {
		return false
	}
	done <- kernel.ErrPvpInMatch
	return true
}
