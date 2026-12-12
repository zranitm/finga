package dependencies

import (
	"context"

	"finga/config"
	"finga/internal/application/item"
	repository "finga/internal/repository/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/host"
)

// buildItem adds the item module to h.
func buildItem(ctx context.Context, h *host.Host, cfg config.Config, data *gamedata.Data) (*item.Module, error) {
	return build(ctx, h, "item", withDatabase, func(p parts) (*item.Module, error) {
		return item.New(
			item.Deps{
				Calls:    p.Calls,
				Logger:   p.Logger,
				Registry: p.Registry(),
				Tasks:    p.Module,
				Config:   cfg.Item,
				Data:     data,
				Pool:     p.Pool,
				Store:    repository.NewPostgres(p.Pool, p.DBMetrics),
				Dice:     item.SystemDice(),
			},
		)
	})
}
