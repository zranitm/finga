package dependencies

import (
	"context"

	"finga/internal/application/character"
	"finga/internal/application/item"
	repository "finga/internal/repository/character"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/host"
)

// buildCharacter adds the character module to h, over the item module.
func buildCharacter(
	ctx context.Context,
	h *host.Host,
	data *gamedata.Data,
	items *item.Module,
) (*character.Module, error) {
	return build(ctx, h, "character", withDatabase, func(p parts) (*character.Module, error) {
		return character.New(
			character.Deps{
				Calls:  p.Calls,
				Logger: p.Logger,
				Data:   data,
				Item:   items,
				Store:  repository.NewPostgres(p.Pool, p.DBMetrics),
			},
		)
	})
}
