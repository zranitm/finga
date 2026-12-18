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
)

// buildCharacter adds the character module to h, over the item module and the database db.
func buildCharacter(
	h *process,
	rules facade.Rules,
	data *gamedata.Data,
	items *item.Module,
	db *pgxpool.Pool,
) (*character.Module, error) {
	m, err := h.module("character", rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.registry, "character")
	if err != nil {
		return nil, err
	}
	return character.New(
		character.Deps{
			Calls:   m.Calls,
			Logger:  m.Logger,
			Data:    data,
			Starter: adapter.NewStarter(items),
			Store:   repository.New(db, queries),
		},
	)
}
