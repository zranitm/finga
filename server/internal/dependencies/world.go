package dependencies

import (
	"context"

	"finga/config"
	adapter "finga/internal/adapter/world"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	pushworld "finga/internal/push/world"
	"finga/pkg/facade"
	"finga/pkg/host"
	"finga/pkg/uuidv7"
)

// buildWorld adds the world module to h, over the character, item and social modules.
func buildWorld(
	ctx context.Context,
	h *host.Host,
	rules facade.Rules,
	cfg config.Config,
	data *gamedata.Data,
	characters *character.Module,
	items *item.Module,
	parties *social.Module,
	push pushworld.Push,
) (*world.Module, error) {
	m, err := h.Module("world")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	maps, err := world.New(world.Deps{
		Calls:      calls,
		Logger:     m.Logger,
		Panics:     m.Panics,
		Registry:   m.Registry(),
		Tasks:      m,
		Traces:     m.Traces(),
		TraceRoots: m.TraceRoots,
		Config:     cfg.World,
		Data:       data,
		ID:         uuidv7.NewString(),
		Push:       push,
		Ports: world.Ports{
			Social:     adapter.NewSocial(parties, m.Panics),
			Equipment:  adapter.NewEquipment(items),
			Loot:       adapter.NewLoot(items),
			Saver:      adapter.NewSaver(characters),
			Characters: adapter.NewCharacters(characters),
			Starter:    adapter.NewStarter(items),
		},
	})
	if err != nil {
		return nil, err
	}
	m.Logger.InfoContext(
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
