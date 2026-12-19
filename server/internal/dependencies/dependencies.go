// Package dependencies is the game's composition root, the one package that imports every layer of every module: it builds each module in one process and connects each to the others' facades, a file per area; shared with the end-to-end tests.
package dependencies

import (
	"context"
	"fmt"

	"finga/config"
	"finga/internal/jobs"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	"finga/pkg/dbx"
	"finga/pkg/dbx/dbxotel"
)

// build builds every module from cfg on p, in the order they call each other, the server last, then the admin API if cfg enables it, and returns what their jobs run on; it fails fast on an unreachable database; the game data is loaded by the caller, once.
func build(ctx context.Context, p *process.Process, cfg config.Config, data *gamedata.Data) (jobs.Modules, error) {
	errs, err := ErrorTable()
	if err != nil {
		return jobs.Modules{}, fmt.Errorf("error table: %w", err)
	}
	db, err := dbx.Open(ctx, cfg.Database, dbxotel.WithTracing(p.Traces())) // fails fast on an unreachable database
	if err != nil {
		return jobs.Modules{}, fmt.Errorf("database: %w", err)
	}
	// Added after the tracer's closer, so the pool is let go first and the spans of its last queries are flushed.
	p.OnClose(db.Close)
	accounts, err := buildAccount(p, cfg, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	items, itemStore, err := buildItem(p, data, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	characters, err := buildCharacter(p, data, items, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	parties, err := buildSocial(p, data)
	if err != nil {
		return jobs.Modules{}, err
	}
	maps, err := buildWorld(ctx, p, cfg, data, characters, items, parties)
	if err != nil {
		return jobs.Modules{}, err
	}
	matches, err := buildPvp(p, data, maps, parties, characters, items, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	streams, err := buildTransport(
		ctx,
		p,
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
	)
	if err != nil {
		return jobs.Modules{}, err
	}
	if err := buildAdmin(p, cfg, errs, data, accounts, characters, items, maps); err != nil {
		return jobs.Modules{}, err
	}
	return jobs.Modules{
		Account:   accounts,
		Item:      items,
		ItemStore: itemStore,
		Social:    parties,
		World:     maps,
		Pvp:       matches,
		Streams:   streams,
	}, nil
}
