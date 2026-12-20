package wiring

import (
	"github.com/jackc/pgx/v5/pgxpool"

	adapter "finga/internal/adapter/pvp"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	repository "finga/internal/infra/repository/pvp"
	"finga/internal/model/gamedata"
	"finga/internal/startup/process"
	"finga/pkg/dbx/dbxprom"
)

// buildPvp builds the pvp module, over the world, social, character and item modules and the database db.
func buildPvp(
	p *process.Process,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
	db *pgxpool.Pool,
	push pvp.Push,
) (*pvp.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "pvp")
	if err != nil {
		return nil, err
	}
	rec := p.Recorder("pvp")
	return pvp.New(
		p.Logger("pvp"),
		rec,
		data,
		repository.New(db, queries),
		pvp.Ports{
			World:      adapter.NewWorld(maps),
			Social:     adapter.NewSocial(parties, rec),
			Characters: adapter.NewCharacters(characters),
			Items:      adapter.NewItems(items),
			Push:       push,
		},
	), nil
}
