package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/process"
	"finga/pkg/dbx/dbxprom"

	adapter "finga/internal/adapter/pvp"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	pushpvp "finga/internal/push/pvp"
	repository "finga/internal/repository/pvp"
)

// buildPvp adds the pvp module to h, over the world, social, character and item modules and the database db.
func buildPvp(
	h *process.Process,
	data *gamedata.Data,
	maps *world.Module,
	parties *social.Module,
	characters *character.Module,
	items *item.Module,
	db *pgxpool.Pool,
) (*pvp.Module, error) {
	queries, err := dbxprom.New(h.Registry(), "pvp")
	if err != nil {
		return nil, err
	}
	rec, err := h.Recorder("pvp")
	if err != nil {
		return nil, err
	}
	return pvp.New(
		h,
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
