package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	pushitem "finga/internal/push/item"
	repository "finga/internal/repository/item"
	"finga/pkg/facade"
)

// buildItem adds the item module to h, over the database db.
func buildItem(
	h *process,
	rules facade.Rules,
	cfg config.Config,
	data *gamedata.Data,
	db *pgxpool.Pool,
) (*item.Module, error) {
	m, err := h.module("item", rules)
	if err != nil {
		return nil, err
	}
	return item.New(
		m,
		cfg.Item,
		data,
		repository.New(db, m.Queries()),
		pushitem.New(),
		item.Ports{Dice: item.SystemDice()},
	)
}
