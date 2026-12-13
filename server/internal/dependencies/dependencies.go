// Package dependencies is the game's composition root, the one package that imports every layer of every module: it builds each module in one process and connects each to the others' facades, a file per area; shared with the end-to-end tests.
package dependencies

import (
	"context"

	"finga/config"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/host"
)

// Build adds every module to h from cfg, in the order they call each other, the server last, then the admin API if cfg enables it; it fails fast on an unreachable database; the game data is loaded by the caller, once.
func Build(ctx context.Context, h *host.Host, cfg config.Config, data *gamedata.Data) error {
	accounts, err := buildAccount(ctx, h, cfg)
	if err != nil {
		return err
	}
	items, err := buildItem(ctx, h, cfg, data)
	if err != nil {
		return err
	}
	characters, err := buildCharacter(ctx, h, data, items)
	if err != nil {
		return err
	}
	parties, err := buildSocial(h, cfg, data)
	if err != nil {
		return err
	}
	maps, err := buildWorld(ctx, h, cfg, data, characters, items, parties)
	if err != nil {
		return err
	}
	matches, err := buildPvp(ctx, h, data, maps, parties, characters, items)
	if err != nil {
		return err
	}
	if err := buildTransport(
		ctx,
		h,
		cfg,
		transportModules{
			Account:   accounts,
			Character: characters,
			Item:      items,
			Wardrobes: items,
			World:     maps,
			Social:    parties,
			Pvp:       matches,
			Arena:     matches,
		},
	); err != nil {
		return err
	}
	return buildAdmin(h, cfg, data, accounts, characters, items, maps)
}
