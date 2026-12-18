package dependencies

import (
	"context"
	pushitem "finga/internal/push/item"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	repository "finga/internal/repository/item"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildItem adds the item module to h.
func buildItem(
	ctx context.Context,
	h *host.Host,
	rules facade.Rules,
	cfg config.Config,
	data *gamedata.Data,
) (*item.Module, error) {
	return build(ctx, h, rules, "item", withDatabase, func(p parts) (*item.Module, error) {
		return item.New(
			item.Deps{
				Calls:    p.Calls,
				Logger:   p.Logger,
				Registry: p.Registry(),
				Tasks:    p.Module,
				Config:   cfg.Item,
				Data:     data,
				Store:    repository.NewPostgres(p.Pool, p.DBMetrics),
				Dice:     item.SystemDice(),
				Push:     pushitem.New(),
			},
		)
	})
}
