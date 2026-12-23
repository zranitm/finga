package economy

import (
	"context"

	"finga/internal/model/kernel"
)

// Move puts an item in a slot; ErrItemHeld when it is offered in a trade.
func (m *Module) Move(ctx context.Context, actor Actor, r MoveRequest) error {
	if m.world.Held(actor.Character, r.ItemID) {
		return kernel.ErrItemHeld
	}
	return withinDone(ctx, "a move", func(ctx context.Context) error { return m.items.Move(ctx, actor, r) })
}

// Discard destroys an item or part of a stack; ErrItemHeld when it is offered in a trade.
func (m *Module) Discard(ctx context.Context, actor Actor, r DiscardRequest) error {
	if m.world.Held(actor.Character, r.ItemID) {
		return kernel.ErrItemHeld
	}
	return withinDone(ctx, "a discard", func(ctx context.Context) error { return m.items.Discard(ctx, actor, r) })
}

// DiscardMany destroys items, all or none; ErrItemHeld when any is offered in a trade.
func (m *Module) DiscardMany(ctx context.Context, actor Actor, r DiscardManyRequest) error {
	if m.world.Held(actor.Character, r.ItemIDs...) {
		return kernel.ErrItemHeld
	}
	return withinDone(ctx, "a discard", func(ctx context.Context) error { return m.items.DiscardMany(ctx, actor, r) })
}

// AddToWardrobe turns an item into its wardrobe piece, which reaches the character through the item module's push; ErrItemHeld when it is offered in a trade.
func (m *Module) AddToWardrobe(ctx context.Context, actor Actor, r WardrobeRequest) error {
	if m.world.Held(actor.Character, r.ItemID) {
		return kernel.ErrItemHeld
	}
	return withinDone(
		ctx,
		"a wardrobe add",
		func(ctx context.Context) error { return m.items.AddToWardrobe(ctx, actor, r) },
	)
}
