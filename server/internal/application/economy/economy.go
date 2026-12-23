// Package economy is the economy module's facade: the player's shop, market and inventory commands, over the world and the item module. It keeps no tables: items, listings and wallets stay in item, so one command is one item transaction.
package economy

import (
	"context"
	"time"

	"finga/pkg/transient"
)

// Module is the economy module: the rules a command checks before it calls the item module.
type Module struct {
	world   World
	items   Items
	content Content
}

// Ports are the other modules as the economy module calls them.
type Ports struct {
	World   World
	Items   Items
	Content Content // what the NPCs sell, from game data
}

// New builds the module.
func New(ports Ports) *Module {
	return &Module{world: ports.World, items: ports.Items, content: ports.Content}
}

// itemCallFor is all a call to the item module for a command may take: inside the 5 s a command is given, so the command answers unavailable rather than failing at that deadline.
const itemCallFor = 3500 * time.Millisecond

// within bounds a call to the item module by itemCallFor.
func within[T any](ctx context.Context, what string, call func(ctx context.Context) (T, error)) (T, error) {
	return transient.Within(ctx, itemCallFor, "the item module, asked for "+what, call)
}

// withinDone is within for a call that answers nothing but its failure.
func withinDone(ctx context.Context, what string, call func(ctx context.Context) error) error {
	_, err := within(ctx, what, func(ctx context.Context) (struct{}, error) { return struct{}{}, call(ctx) })
	return err
}
