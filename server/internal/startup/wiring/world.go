package wiring

import (
	"context"
	"fmt"

	"finga/config"
	adapter "finga/internal/adapter/world"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/application/world/loot"
	metricsworld "finga/internal/infra/metrics/world"
	"finga/internal/model/gamedata"
	"finga/internal/startup/process"
)

// buildWorld builds the world module, over the character, item and social modules.
func buildWorld(
	ctx context.Context,
	p *process.Process,
	cfg config.Config,
	data *gamedata.Data,
	characters *character.Module,
	items *item.Module,
	parties *social.Module,
	out world.Push,
) (*world.Module, error) {
	rec := p.Recorder("world")
	p.TraceRoots(loot.EntryPoint)
	meters, err := metricsworld.New(p.Registry(), world.DropReasons())
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	maps, err := world.New(p.Logger("world"), rec, meters, p.Traces(), cfg.World, data, world.Ports{
		Push:       out,
		Social:     adapter.NewSocial(parties, rec),
		Equipment:  adapter.NewEquipment(items),
		Loot:       adapter.NewLoot(items),
		BatchMax:   item.MaxBatch,
		Saver:      adapter.NewSaver(characters),
		Characters: adapter.NewCharacters(characters),
		Starter:    adapter.NewStarter(items),
	})
	if err != nil {
		return nil, err
	}
	p.Logger("world").InfoContext(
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
