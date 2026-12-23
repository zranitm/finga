package economy

import (
	"context"

	"finga/internal/model/kernel"
)

// World is the world module as the economy asks it.
type World interface {
	// Held is whether the character offered any of items in an open trade, which no command may touch until it ends.
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// Items is the item module as the economy calls it; each call is one transaction there, and the item module tells the character what it changed.
type Items interface {
	Move(ctx context.Context, actor Actor, r MoveRequest) error
	Discard(ctx context.Context, actor Actor, r DiscardRequest) error
	DiscardMany(ctx context.Context, actor Actor, r DiscardManyRequest) error
	AddToWardrobe(ctx context.Context, actor Actor, r WardrobeRequest) error
}
