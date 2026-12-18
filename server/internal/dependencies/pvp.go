package dependencies

import (
	"context"

	adapter "finga/internal/adapter/pvp"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	pushpvp "finga/internal/push/pvp"
	repository "finga/internal/repository/pvp"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildPvp adds the pvp module to h, over the world, social, character and item modules.
func buildPvp(
	ctx context.Context,
	h *host.Host, rules facade.Rules,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
) (*pvp.Module, error) {
	return build(ctx, h, rules, "pvp", withDatabase, func(p parts) (*pvp.Module, error) {
		return pvp.New(
			pvp.Deps{
				Calls:      p.Calls,
				Logger:     p.Logger,
				Panics:     p.Panics,
				Tasks:      p.Module,
				Data:       data,
				World:      adapter.NewWorld(maps),
				Social:     adapter.NewSocial(parties, p.Panics),
				Characters: adapter.NewCharacters(characters),
				Items:      adapter.NewItems(items),
				Store:      repository.NewPostgres(p.Pool, p.DBMetrics),
				Push:       pushpvp.New(),
			},
		)
	})
}
