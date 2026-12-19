package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/process"
	"finga/pkg/dbx/dbxprom"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	pushitem "finga/internal/push/item"
	repository "finga/internal/repository/item"
)

// buildItem adds the item module to h, over the database db.
func buildItem(
	h *process.Process,
	cfg config.Config,
	data *gamedata.Data,
	db *pgxpool.Pool,
) (*item.Module, error) {
	queries, err := dbxprom.New(h.Registry(), "item")
	if err != nil {
		return nil, err
	}
	return item.New(
		h,
		cfg.Item,
		data,
		repository.New(db, queries),
		pushitem.New(),
		item.Ports{Dice: item.SystemDice()},
	)
}
