// Package wiring is the game's composition root, the one package that imports every layer of every module: it builds each module in one process and connects each to the others' facades, a file per area; shared with the end-to-end tests.
package wiring

import (
	"context"
	"fmt"

	"finga/internal/infra/push/message"

	"finga/config"
	"finga/internal/infra/push"
	"finga/internal/model/gamedata"
	"finga/internal/startup/jobs"
	"finga/internal/startup/process"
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
	router := push.NewRouter(p.Logger("online"), p.Recorder("online"))
	accounts, err := buildAccount(p, cfg, db, router.Account())
	if err != nil {
		return jobs.Modules{}, err
	}
	items, err := buildItem(p, data, db, router.Item())
	if err != nil {
		return jobs.Modules{}, err
	}
	characters, err := buildCharacter(p, data, items, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	parties := buildSocial(data, router.Social())
	maps, err := buildWorld(ctx, p, cfg, data, characters, items, parties, router.World(message.NewCache()))
	if err != nil {
		return jobs.Modules{}, err
	}
	matches, err := buildPvp(p, data, maps, parties, characters, items, db, router.Pvp())
	if err != nil {
		return jobs.Modules{}, err
	}
	economyModule := buildEconomy(data, maps, items)
	players, err := buildOnline(p, cfg, router, onlineModules{
		Account: accounts,
		Item:    items,
		World:   maps,
		Social:  parties,
		Pvp:     matches,
	})
	if err != nil {
		return jobs.Modules{}, err
	}
	err = buildTransport(
		ctx,
		p,
		cfg,
		errs,
		players,
		transportModules{
			Account:   accounts,
			Character: characters,
			Item:      items,
			Economy:   economyModule,
			World:     maps,
			Social:    parties,
			Pvp:       matches,
		},
	)
	if err != nil {
		return jobs.Modules{}, err
	}
	buildAdmin(p, cfg, errs, data, accounts, characters, items, maps)
	return jobs.Modules{
		Account: accounts,
		Item:    items,
		Social:  parties,
		World:   maps,
		Pvp:     matches,
		Keeper:  players.Keeper,
	}, nil
}
