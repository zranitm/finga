package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	adapter "finga/internal/adapter/character"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	repository "finga/internal/repository/character"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildCharacter adds the character module to h, over the item module and the database db.
func buildCharacter(
	h *host.Host,
	rules facade.Rules,
	data *gamedata.Data,
	items *item.Module,
	db *pgxpool.Pool,
) (*character.Module, error) {
	m, err := h.Module("character")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.Registry(), "character")
	if err != nil {
		return nil, err
	}
	return character.New(
		character.Deps{
			Calls:   calls,
			Logger:  m.Logger,
			Data:    data,
			Starter: adapter.NewStarter(items),
			Store:   repository.New(db, queries),
		},
	)
}
