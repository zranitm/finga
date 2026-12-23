package wiring

import (
	adapter "finga/internal/adapter/economy"
	"finga/internal/application/economy"
	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
)

// buildEconomy builds the economy module, over the world and item modules.
func buildEconomy(data *gamedata.Data, maps *world.Module, items *item.Module) *economy.Module {
	return economy.New(
		economy.Ports{World: adapter.NewWorld(maps), Items: adapter.NewItems(items), Content: data},
	)
}
