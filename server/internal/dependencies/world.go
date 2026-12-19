package dependencies

import (
	"context"

	"finga/internal/process"

	"finga/config"
	adapter "finga/internal/adapter/world"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	pushworld "finga/internal/push/world"
)

// buildWorld adds the world module to h, over the character, item and social modules.
func buildWorld(
	ctx context.Context,
	h *process.Process,
	cfg config.Config,
	data *gamedata.Data,
	characters *character.Module,
	items *item.Module,
	parties *social.Module,
	push pushworld.Push,
) (*world.Module, error) {
	rec, err := h.Recorder("world")
	if err != nil {
		return nil, err
	}
	maps, err := world.New(h, cfg.World, data, push, world.Ports{
		Social:     adapter.NewSocial(parties, rec),
		Equipment:  adapter.NewEquipment(items),
		Loot:       adapter.NewLoot(items),
		Saver:      adapter.NewSaver(characters),
		Characters: adapter.NewCharacters(characters),
		Starter:    adapter.NewStarter(items),
	})
	if err != nil {
		return nil, err
	}
	h.Logger("world").InfoContext(
		ctx,
		"built",
		"maps",
		len(data.Maps()),
		"classes",
		len(data.Classes()),
		"mobs",
		len(data.Mobs()),
	)
	return maps, nil
}
