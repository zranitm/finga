package dependencies

import (
	"context"

	adapter "finga/internal/adapter/character"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	repository "finga/internal/repository/character"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildCharacter adds the character module to h, over the item module.
func buildCharacter(
	ctx context.Context,
	h *host.Host, rules facade.Rules,
	data *gamedata.Data,
	items *item.Module,
) (*character.Module, error) {
	return build(ctx, h, rules, "character", withDatabase, func(p parts) (*character.Module, error) {
		return character.New(
			character.Deps{
				Calls:   p.Calls,
				Logger:  p.Logger,
				Data:    data,
				Starter: adapter.NewStarter(items),
				Store:   repository.NewPostgres(p.Pool, p.DBMetrics),
			},
		)
	})
}
