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
	pushpvp "finga/internal/push/pvp"
	repository "finga/internal/repository/pvp"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildPvp adds the pvp module to h, over the world, social, character and item modules and the database db.
func buildPvp(
	h *host.Host,
	rules facade.Rules,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
	db *pgxpool.Pool,
) (*pvp.Module, error) {
	m, err := h.Module("pvp")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.Registry(), "pvp")
	if err != nil {
		return nil, err
	}
	return pvp.New(
		pvp.Deps{
			Calls:      calls,
			Logger:     m.Logger,
			Panics:     m.Panics,
			Tasks:      m,
			Data:       data,
			World:      adapter.NewWorld(maps),
			Social:     adapter.NewSocial(parties, m.Panics),
			Characters: adapter.NewCharacters(characters),
			Items:      adapter.NewItems(items),
			Store:      repository.New(db, queries),
			Push:       pushpvp.New(),
		},
	)
}
