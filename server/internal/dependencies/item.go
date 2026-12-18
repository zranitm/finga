package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	pushitem "finga/internal/push/item"
	repository "finga/internal/repository/item"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildItem adds the item module to h, over the database db.
func buildItem(
	h *host.Host,
	rules facade.Rules,
	cfg config.Config,
	data *gamedata.Data,
	db *pgxpool.Pool,
) (*item.Module, error) {
	m, err := h.Module("item")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.Registry(), "item")
	if err != nil {
		return nil, err
	}
	return item.New(
		item.Deps{
			Calls:    calls,
			Logger:   m.Logger,
			Registry: m.Registry(),
			Tasks:    m,
			Config:   cfg.Item,
			Data:     data,
			Store:    repository.New(db, queries),
			Dice:     item.SystemDice(),
			Push:     pushitem.New(),
		},
	)
}
