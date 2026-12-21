// Package jobs is the process manager: every background job of every module, one file a module, each added to the process under the module's name, with its kind and what it calls.
package jobs

import (
	"context"
	"time"

	"finga/config"
	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/online"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/startup/process"
)

// Modules are the built modules the jobs call, and what a job needs besides them.
type Modules struct {
	Account *account.Module
	Item    *item.Module
	Social  *social.Module
	World   *world.Module
	Pvp     *pvp.Module
	Keeper  *online.Keeper
}

// Add adds every module's jobs to p, in the order the modules call each other.
func Add(p *process.Process, cfg config.Config, m Modules) error {
	if err := addAccount(p, cfg.Account, m.Account); err != nil {
		return err
	}
	if err := addItem(p, cfg.Item, m.Item); err != nil {
		return err
	}
	if err := addSocial(p, m.Social); err != nil {
		return err
	}
	addWorld(p, m.World)
	addPvp(p, m.Pvp)
	addOnline(p, cfg.Players.Connections.CheckInterval, m.Keeper)
	return nil
}

// runEvery calls run every d until ctx ends.
func runEvery(ctx context.Context, d time.Duration, run func(now time.Time)) error {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-tick.C:
			run(now)
		}
	}
}
