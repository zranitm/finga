package players

import (
	"context"
	"log/slog"
	"slices"

	"finga/internal/application/item"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/hub"
	"finga/pkg/panics"
)

// ItemModule is the item module as the server calls it.
type ItemModule interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (item.Inventory, error)
	ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error
	Subscribe(node string) *hub.Sub[item.Told]
}

// Items is the application's Items over the item module.
type Items struct {
	items  ItemModule
	log    *slog.Logger
	panics *panics.Recorder
}

// NewItems adapts the item module.
func NewItems(items ItemModule, log *slog.Logger, rec *panics.Recorder) Items {
	return Items{items: items, log: log, panics: rec}
}

// FollowDeliveries follows the module's pushes until ctx ends; a break loses only pushes, as an inventory is read whole at its next Welcome.
func (i Items) FollowDeliveries(ctx context.Context, node string, deliver func(model.ItemDelivery)) {
	hub.Follow(
		ctx,
		func() *hub.Sub[item.Told] { return i.items.Subscribe(node) },
		func(context.Context) error { return nil },
		func(d item.Told) {
			deliver(model.ItemDelivery{Character: d.To, Delivery: model.Delivery{Event: d.Delivery}})
		},
		hub.FollowOptions{Panics: i.panics, OnBreak: func(err error) {
			i.log.WarnContext(ctx, "item stream broke; subscribing again", "err", err)
		}},
	)
}

// Inventory is the character's inventory as the item module has it; the item handler reads it for the Welcome.
func (i Items) Inventory(ctx context.Context, character kernel.CharacterID) (any, error) {
	got, err := i.items.Inventory(ctx, character)
	if err != nil {
		return nil, wrap(err)
	}
	items := slices.Clone(got.Items) // each roll is copied, so the Welcome holds none of the module's
	for i := range items {
		if items[i].Stats != nil {
			roll := *items[i].Stats
			items[i].Stats = &roll
		}
	}
	got.Items = items
	return got, nil
}

// ClearBuyBack ends what the character sold to a shop and may buy back, as a login does.
func (i Items) ClearBuyBack(ctx context.Context, character kernel.CharacterID) error {
	return wrap(i.items.ClearBuyBack(ctx, character))
}
