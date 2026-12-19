package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	repository "finga/internal/repository/item"
	"finga/pkg/dbx/dbxprom"
)

// buildItem builds the item module over the database db, and returns its store, which the module's jobs prune.
func buildItem(
	p *process.Process,
	data *gamedata.Data,
	db *pgxpool.Pool,
) (*item.Module, *repository.Store, error) {
	queries, err := dbxprom.New(p.Registry(), "item")
	if err != nil {
		return nil, nil, err
	}
	store := repository.New(db, queries)
	items, err := item.New(p.Logger("item"), data, store, item.Ports{Dice: item.SystemDice()})
	if err != nil {
		return nil, nil, err
	}
	return items, store, nil
}
