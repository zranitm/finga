package players

import (
	"context"

	"finga/internal/application/social"
	"finga/internal/model/kernel"
)

// SocialModule is the social module as the server calls it.
type SocialModule interface {
	Online(ctx context.Context, p social.Presence) error
	Offline(ctx context.Context, id kernel.CharacterID, conn string) error
}

// Social is the application's Social over the social module.
type Social struct{ s SocialModule }

// NewSocial adapts the social module.
func NewSocial(s SocialModule) Social { return Social{s: s} }

// Online registers a player connected through conn, behind the world's join of sequence joinSeq; where they are and how they fare is the world's to report.
func (s Social) Online(
	ctx context.Context,
	conn string,
	joinSeq uint64,
	id kernel.CharacterID,
	name string,
) error {
	return wrap(s.s.Online(ctx, social.Presence{ID: id, Name: name, Connection: conn, JoinSeq: joinSeq}))
}

// Offline tells the module the player's connection conn closed.
func (s Social) Offline(ctx context.Context, character kernel.CharacterID, conn string) error {
	return wrap(s.s.Offline(ctx, character, conn))
}
