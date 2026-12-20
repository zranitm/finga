package wiring

import (
	"github.com/jackc/pgx/v5/pgxpool"

	adapter "finga/internal/adapter/character"
	"finga/internal/application/character"
	"finga/internal/application/item"
	repository "finga/internal/infra/repository/character"
	"finga/internal/model/gamedata"
	"finga/internal/startup/process"
	"finga/pkg/dbx/dbxprom"
)

// buildCharacter builds the character module over the item module and the database db.
func buildCharacter(
	p *process.Process,
	data *gamedata.Data,
	items *item.Module,
	db *pgxpool.Pool,
) (*character.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "character")
	if err != nil {
		return nil, err
	}
	return character.New(
		p.Logger("character"),
		data,
		repository.New(db, queries),
		character.Ports{Starter: adapter.NewStarter(items)},
	)
}
