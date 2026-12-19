package world

import (
	"context"

	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// resultsQueue bounds the outcomes waiting for the pvp module: far more than end at once.
const resultsQueue = 1024

// MatchSpec is a match to open: its id and mode, and its two sides.
type MatchSpec = model.MatchSpec

// Fighter is a place on a side: a character, or a bot when Bot is set.
type Fighter = model.Fighter

// Bot is a made-up fighter: its id, name, class, tier and pvp build.
type Bot = model.Bot

// results holds the outcomes the matches report until the pvp module takes them; one past the queue is dropped, as a crash drops a match's.
type results struct {
	ch   chan model.MatchResult
	drop func(model.MatchResult)
}

func newResults(drop func(model.MatchResult)) *results {
	return &results{ch: make(chan model.MatchResult, resultsQueue), drop: drop}
}

// Ended queues r without blocking.
func (r *results) Ended(res model.MatchResult) {
	select {
	case r.ch <- res:
	default:
		r.drop(res)
	}
}

// OpenMatch opens a match and hands its characters to it from where they are; one who can't go counts as gone once its prep ends.
func (m *Module) OpenMatch(ctx context.Context, spec MatchSpec) error {
	return m.svc.OpenMatch(ctx, spec)
}

// Bots is how many bots the matches running have, as their specs placed them; a leaver's stand-in isn't counted.
func (m *Module) Bots() int { return m.svc.Bots() }

// CanFight is nil when the character could go into a match now: on a map, alive, promoted and in no match.
func (m *Module) CanFight(ctx context.Context, id kernel.CharacterID) error {
	return m.svc.CanFight(ctx, id)
}

// SetBuild hands the character's match their arena build, which it fights with from its next round's countdown; nothing when they're in no match, and an older revision than one it has changes nothing.
func (m *Module) SetBuild(ctx context.Context, id kernel.CharacterID, b Build) error {
	return m.svc.SetBuild(ctx, id, b)
}

// Forfeit takes the character out of their match, back where they came from.
func (m *Module) Forfeit(ctx context.Context, p Presence) error {
	return m.svc.Forfeit(ctx, p.Character, p.Conn)
}

// FollowResults hands deliver each match's outcome, in order, until ctx ends; one module follows them.
func (m *Module) FollowResults(ctx context.Context, deliver func(MatchResult)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case r := <-m.results.ch:
			deliver(r)
		}
	}
}
