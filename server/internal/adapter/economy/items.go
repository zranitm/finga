package economy

import (
	"context"

	"finga/internal/application/economy"
	"finga/internal/application/item"
)

// ItemModule is the item module as the economy adapts it.
type ItemModule interface {
	Move(ctx context.Context, actor item.Actor, r item.MoveRequest) (item.Result, error)
	Discard(ctx context.Context, actor item.Actor, r item.DiscardRequest) (item.Result, error)
	DiscardMany(ctx context.Context, actor item.Actor, r item.DiscardManyRequest) (item.Result, error)
	AddToWardrobe(ctx context.Context, actor item.Actor, r item.WardrobeRequest) (item.Result, error)
}

// Items is the item module as the economy module's port.
type Items struct{ m ItemModule }

// NewItems adapts m.
func NewItems(m ItemModule) Items { return Items{m: m} }

func actorOf(a economy.Actor) item.Actor {
	return item.Actor{Account: a.Account, Character: a.Character}
}

// Move puts an item in a slot.
func (i Items) Move(ctx context.Context, a economy.Actor, r economy.MoveRequest) error {
	_, err := i.m.Move(ctx, actorOf(a), item.MoveRequest{Key: r.Key, ItemID: r.ItemID, Tab: r.Tab, Slot: r.Slot})
	return err
}

// Discard destroys an item or part of a stack.
func (i Items) Discard(ctx context.Context, a economy.Actor, r economy.DiscardRequest) error {
	_, err := i.m.Discard(ctx, actorOf(a), item.DiscardRequest{Key: r.Key, ItemID: r.ItemID, Quantity: r.Quantity})
	return err
}

// DiscardMany destroys items, all or none.
func (i Items) DiscardMany(ctx context.Context, a economy.Actor, r economy.DiscardManyRequest) error {
	_, err := i.m.DiscardMany(ctx, actorOf(a), item.DiscardManyRequest{Key: r.Key, ItemIDs: r.ItemIDs})
	return err
}

// AddToWardrobe turns an item into its wardrobe piece.
func (i Items) AddToWardrobe(ctx context.Context, a economy.Actor, r economy.WardrobeRequest) error {
	_, err := i.m.AddToWardrobe(ctx, actorOf(a), item.WardrobeRequest{Key: r.Key, ItemID: r.ItemID})
	return err
}
