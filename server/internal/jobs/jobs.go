// Package jobs is the process manager: every background job of every module, one file a module, each added to the process under the module's name, with its kind and what it calls.
package jobs

import (
	"finga/config"
	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/players"
	"finga/internal/process"
)

// Modules are the built modules the jobs call, and what a job needs besides them.
type Modules struct {
	Account   *account.Module
	Item      *item.Module
	ItemStore ItemStore
	Social    *social.Module
	World     *world.Module
	Pvp       *pvp.Module
	Streams   *players.Streams
}

// Add adds every module's jobs to p, in the order the modules call each other.
func Add(p *process.Process, cfg config.Config, m Modules) error {
	for _, add := range []func() error{
		func() error { return addAccount(p, cfg.Account, m.Account) },
		func() error { return addItem(p, cfg.Item, m.Item, m.ItemStore) },
		func() error { return addSocial(p, cfg.Social, m.Social) },
		func() error { return addWorld(p, m.World) },
		func() error { return addPvp(p, m.Pvp) },
		func() error { return addTransport(p, m.Streams) },
	} {
		if err := add(); err != nil {
			return err
		}
	}
	return nil
}
