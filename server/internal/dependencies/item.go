package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	repository "finga/internal/repository/item"
	"finga/pkg/dbx/dbxprom"
)

// buildItem builds the item module over the database db.
func buildItem(
	p *process.Process,
	data *gamedata.Data,
	db *pgxpool.Pool,
	push item.Push,
) (*item.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "item")
	if err != nil {
		return nil, err
	}
	store := repository.New(db, queries)
	items, err := item.New(p.Logger("item"), data, store, item.Ports{Dice: item.SystemDice(), Push: push})
	if err != nil {
		return nil, err
	}
	return items, nil
}
