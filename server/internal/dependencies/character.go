package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/process"
	"finga/pkg/dbx/dbxprom"

	adapter "finga/internal/adapter/character"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/model/gamedata"
	repository "finga/internal/repository/character"
)

// buildCharacter adds the character module to h, over the item module and the database db.
func buildCharacter(
	h *process.Process,
	data *gamedata.Data,
	items *item.Module,
	db *pgxpool.Pool,
) (*character.Module, error) {
	queries, err := dbxprom.New(h.Registry(), "character")
	if err != nil {
		return nil, err
	}
	return character.New(
		h,
		data,
		repository.New(db, queries),
		character.Ports{Starter: adapter.NewStarter(items)},
	)
}
