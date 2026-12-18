package pvp

import (
	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
)

// Told is something the module tells a player.
type Told struct {
	To       kernel.CharacterID
	Delivery any            // the Push's message
	Untold   kernel.MatchID // the match an away player was told of, which the connection flows mark; zero for none
}

// Player is a character as they queue.
type Player = model.Player

// FeatPiece is a wardrobe piece a feat gives.
type FeatPiece = model.FeatPiece

// RankPiece is the wardrobe piece a rank gives.
type RankPiece = model.RankPiece

// Build is a character's arena build.
type Build = model.Build
