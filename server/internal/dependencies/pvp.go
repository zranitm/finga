package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	adapter "finga/internal/adapter/pvp"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	pushpvp "finga/internal/push/pvp"
	repository "finga/internal/repository/pvp"
	"finga/pkg/dbx/dbxprom"
)

// buildPvp adds the pvp module to p, over the world, social, character and item modules and the database db.
func buildPvp(
	p *process.Process,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
	db *pgxpool.Pool,
) (*pvp.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "pvp")
	if err != nil {
		return nil, err
	}
	rec, err := p.Recorder("pvp")
	if err != nil {
		return nil, err
	}
	return pvp.New(
		p,
		data,
		repository.New(db, queries),
		pushpvp.New(),
		pvp.Ports{
			World:      adapter.NewWorld(maps),
			Social:     adapter.NewSocial(parties, rec),
			Characters: adapter.NewCharacters(characters),
			Items:      adapter.NewItems(items),
		},
	)
}
