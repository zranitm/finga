package dependencies

import (
	"context"

	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	repository "finga/internal/repository/pvp"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/host"
)

// buildPvp adds the pvp module to h, over the world, social, character and item modules.
func buildPvp(
	ctx context.Context,
	h *host.Host,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
) (*pvp.Module, error) {
	return build(ctx, h, "pvp", withDatabase, func(p parts) (*pvp.Module, error) {
		return pvp.New(
			pvp.Deps{
				Calls:     p.Calls,
				Logger:    p.Logger,
				Panics:    p.Panics,
				Tasks:     p.Module,
				Data:      data,
				World:     maps,
				Social:    parties,
				Character: characters,
				Items:     items,
				Store:     repository.NewPostgres(p.Pool, p.DBMetrics),
			},
		)
	})
}
