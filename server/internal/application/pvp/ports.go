package pvp

import (
	"context"

	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
)

// World is the world module as the matcher calls it.
type World interface {
	// CanFight is nil when the character could go into a match now.
	CanFight(ctx context.Context, id kernel.CharacterID) error
	// OpenMatch opens spec's match, which knows its players once it returns, its bots counted in Bots from then on.
	OpenMatch(ctx context.Context, spec model.Spec) error
	// Bots is how many bots the matches running have, as their specs placed them.
	Bots() int
	// SetBuild hands the character's match their arena build, for its next round; nothing when they're in none.
	SetBuild(ctx context.Context, id kernel.CharacterID, b model.Build) error
}

// WorldFeed is the world as the module is built over it: what the matcher calls, and the outcomes of its matches.
type WorldFeed interface {
	World
	// FollowResults hands deliver each match's outcome until ctx ends.
	FollowResults(ctx context.Context, deliver func(model.Result)) error
}

// Characters is the character module as pvp reads it.
type Characters interface {
	// Character is a character of any account; model.ErrNoCharacter for none.
	Character(ctx context.Context, id kernel.CharacterID) (model.Character, error)
	// Owned is one of the account's characters; another's is kernel.ErrCharacterNotFound, as none is.
	Owned(ctx context.Context, account kernel.AccountID, id kernel.CharacterID) (model.Character, error)
	// Names are the characters by id.
	Names(ctx context.Context, ids []kernel.CharacterID) (map[kernel.CharacterID]model.Named, error)
}

// Social is the social module as the queue calls it.
type Social interface {
	// PartyOf is the character's party, false without one.
	PartyOf(ctx context.Context, id kernel.CharacterID) (model.Party, bool, error)
	// FollowParties tells changed each party as it is now, and left each character who is in none, until ctx ends; after each subscription, resync looks again at what a break may have hidden.
	FollowParties(
		ctx context.Context,
		changed func(members []kernel.CharacterID),
		left func(character kernel.CharacterID),
		resync func(ctx context.Context),
	)
}

// Store keeps ratings, match history and arena builds.
type Store interface {
	// Rating is the character's rating in mode, false when they have none yet.
	Rating(ctx context.Context, id kernel.CharacterID, mode string) (model.Rating, bool, error)
	// InTx runs fn in one transaction: its writes land together or not at all, and the ratings it locked stay locked until it ends. A store failure is returned by InTx; fn may run more than once, so it must have no effect outside the Tx.
	InTx(ctx context.Context, fn func(tx Tx) error) error
	// Ratings are the character's ratings by mode, those they have.
	Ratings(ctx context.Context, id kernel.CharacterID) (map[string]model.Rating, error)
	// Board is the most placed ratings of mode, highest first.
	Board(ctx context.Context, mode string, most int) ([]model.Ranked, error)
	// Above counts the placed ratings of mode higher than shown.
	Above(ctx context.Context, mode string, shown int) (int, error)
	// Build is the character's saved arena build, false when they've saved none.
	Build(ctx context.Context, id kernel.CharacterID) (model.Build, bool, error)
	// Untold is each stored match the character was away from at its end and hasn't been told of.
	Untold(ctx context.Context, id kernel.CharacterID) ([]model.Untold, error)
	// MarkTold marks the character told of matches.
	MarkTold(ctx context.Context, id kernel.CharacterID, matches []kernel.MatchID) error
	// PutBuild saves the character's arena build, giving back its revision.
	PutBuild(ctx context.Context, id kernel.CharacterID, b model.Build) (int, error)
}

// Tx is a match's outcome written inside one InTx.
type Tx interface {
	// LockRatings gives each character a rating row of mode, and locks them until the transaction ends, so two matches over one character rate one after the other. It gives back the ratings of the characters that have one.
	LockRatings(
		ctx context.Context,
		mode string,
		characters []kernel.CharacterID,
	) (map[kernel.CharacterID]model.Rating, error)
	// InsertMatch stores the match and its fighters once. A match stored before stores nothing: inserted is false, and stored is what the first stored, each character's record as it is now.
	InsertMatch(
		ctx context.Context,
		match model.Match,
		fighters []model.Fighter,
	) (stored []model.Fighter, inserted bool, err error)
	// PutRatings writes each character's rating of mode.
	PutRatings(ctx context.Context, mode string, ratings map[kernel.CharacterID]model.Rating) error
}

// Items is the item module as pvp grants through it.
type Items interface {
	// GrantRankPieces puts each rank's piece in the account's wardrobe, giving back those new to it; a piece it has stays as it was.
	GrantRankPieces(ctx context.Context, account kernel.AccountID, pieces []model.RankPiece) ([]model.RankPiece, error)
	// GrantFeatPieces puts each feat's piece in the account's wardrobe, giving back those new to it; a piece it has stays as it was.
	GrantFeatPieces(ctx context.Context, account kernel.AccountID, pieces []model.FeatPiece) ([]model.FeatPiece, error)
}

// Push tells a player a delivery; it never blocks, and says whether they were there to hear it.
type Push interface {
	Push(to kernel.Address, d Delivery) bool
}
