package players

import (
	"context"

	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// PvpModule is the pvp module as the server calls it.
type PvpModule interface {
	Offline(who kernel.CharacterID)
	Missed(ctx context.Context, id kernel.CharacterID) (pvp.Missed, error)
	Told(ctx context.Context, id kernel.CharacterID, matches []kernel.MatchID) error
}

// Pvp is the application's pvp module.
type Pvp struct{ p PvpModule }

// NewPvp adapts p.
func NewPvp(p PvpModule) Pvp { return Pvp{p: p} }

// Offline takes a player who left out of the queue.
func (p Pvp) Offline(who kernel.CharacterID) { p.p.Offline(who) }

// Missed takes the matches that ended while the player was away, for their Welcome: which are told once it is written, and the module's own account of them.
func (p Pvp) Missed(ctx context.Context, who kernel.CharacterID) (model.MissedMatches, error) {
	m, err := p.p.Missed(ctx, who)
	if err != nil {
		return model.MissedMatches{}, wrap(err)
	}
	told := make([]kernel.MatchID, 0, len(m.Matches)+len(m.Older))
	for _, x := range m.Matches {
		told = append(told, x.Match)
	}
	return model.MissedMatches{Told: append(told, m.Older...), Details: m}, nil
}

// Told marks the player told of matches, their outcomes handed to them.
func (p Pvp) Told(ctx context.Context, who kernel.CharacterID, matches []kernel.MatchID) error {
	return wrap(p.p.Told(ctx, who, matches))
}
