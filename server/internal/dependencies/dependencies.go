// Package dependencies is the game's composition root, the one package that imports every layer of every module: it builds each module in one process and connects each to the others' facades, a file per area; shared with the end-to-end tests.
package dependencies

import (
	"context"
	"fmt"

	"finga/config"
	"finga/internal/model/gamedata"
	pushworld "finga/internal/push/world"
	"finga/pkg/dbx"
	"finga/pkg/host"
)

// Build adds every module to h from cfg, in the order they call each other, the server last, then the admin API if cfg enables it; it fails fast on an unreachable database; the game data is loaded by the caller, once.
func Build(ctx context.Context, h *host.Host, cfg config.Config, data *gamedata.Data) error {
	errs, err := ErrorTable()
	if err != nil {
		return fmt.Errorf("error table: %w", err)
	}
	rules := CallRules(errs)
	db, err := dbx.Open(ctx, cfg.Database) // fails fast on an unreachable database
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	h.OnClose(
		db.Close,
	) // after the tracer's is added, so the pool is let go first and the spans of its last queries are flushed
	accounts, err := buildAccount(h, rules, cfg, db)
	if err != nil {
		return err
	}
	items, err := buildItem(h, rules, cfg, data, db)
	if err != nil {
		return err
	}
	characters, err := buildCharacter(h, rules, data, items, db)
	if err != nil {
		return err
	}
	parties, err := buildSocial(h, rules, cfg, data)
	if err != nil {
		return err
	}
	push := pushworld.New()
	maps, err := buildWorld(ctx, h, rules, cfg, data, characters, items, parties, push)
	if err != nil {
		return err
	}
	matches, err := buildPvp(h, rules, data, maps, parties, characters, items, db)
	if err != nil {
		return err
	}
	if err := buildTransport(
		ctx,
		h,
		cfg,
		errs,
		transportModules{
			Account:   accounts,
			Character: characters,
			Item:      items,
			World:     maps,
			Social:    parties,
			Pvp:       matches,
		},
		push,
	); err != nil {
		return err
	}
	return buildAdmin(h, cfg, errs, data, accounts, characters, items, maps)
}
