// Package pvp adapts the modules the pvp module calls: the world's matches, the social module's parties and the character module's characters.
package pvp

import (
	"context"

	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
)

// WorldModule is the world module as the pvp module calls it.
type WorldModule interface {
	CanFight(ctx context.Context, id kernel.CharacterID) error
	OpenMatch(ctx context.Context, spec world.MatchSpec) error
	Bots() int
	SetBuild(ctx context.Context, id kernel.CharacterID, b world.Build) error
	FollowResults(ctx context.Context, deliver func(world.MatchResult)) error
}

// World is the world module as the matcher's port.
type World struct{ w WorldModule }

// NewWorld adapts w.
func NewWorld(w WorldModule) World { return World{w: w} }

// CanFight is nil when the character could go into a match now.
func (w World) CanFight(ctx context.Context, id kernel.CharacterID) error {
	return w.w.CanFight(ctx, id)
}

// OpenMatch opens spec's match.
func (w World) OpenMatch(ctx context.Context, spec model.Spec) error {
	out := world.MatchSpec{ID: spec.ID, Mode: spec.Mode, StandIn: spec.StandIn}
	for k, side := range spec.Sides {
		for _, p := range side {
			f := world.Fighter{Character: p.Character}
			if b := p.Bot; b != nil {
				f.Bot = &world.Bot{ID: b.ID, Name: b.Name, Class: b.Class, Tier: b.Tier, Build: world.Build{Bar: b.Bar}}
			}
			out.Sides[k] = append(out.Sides[k], f)
		}
	}
	return w.w.OpenMatch(ctx, out)
}

// Bots is how many bots the matches running have.
func (w World) Bots() int { return w.w.Bots() }

// SetBuild hands the character's match their arena build.
func (w World) SetBuild(ctx context.Context, id kernel.CharacterID, b model.Build) error {
	return w.w.SetBuild(ctx, id, world.Build(b))
}

// FollowResults hands deliver each match's outcome until ctx ends.
func (w World) FollowResults(ctx context.Context, deliver func(model.Result)) error {
	return w.w.FollowResults(ctx, func(r world.MatchResult) {
		out := model.Result{
			Match:   r.Match,
			Mode:    r.Mode,
			Started: r.Started,
			Ended:   r.Ended,
			Winner:  r.Winner,
			Wins:    r.Wins,
			Score:   r.Score,
		}
		for k, side := range r.Sides {
			for _, f := range side {
				out.Sides[k] = append(out.Sides[k], model.Outcome(f))
			}
		}
		deliver(out)
	})
}
