package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	pushitem "finga/internal/push/item"
	repository "finga/internal/repository/item"
	"finga/pkg/dbx/dbxprom"
)

// buildItem adds the item module to p, over the database db.
func buildItem(
	p *process.Process,
	cfg config.Config,
	data *gamedata.Data,
	db *pgxpool.Pool,
) (*item.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "item")
	if err != nil {
		return nil, err
	}
	return item.New(
		p,
		cfg.Item,
		data,
		repository.New(db, queries),
		pushitem.New(),
		item.Ports{Dice: item.SystemDice()},
	)
}
