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
	if err := addAccount(p, cfg.Account, m.Account); err != nil {
		return err
	}
	if err := addItem(p, cfg.Item, m.Item, m.ItemStore); err != nil {
		return err
	}
	if err := addSocial(p, cfg.Social, m.Social); err != nil {
		return err
	}
	if err := addWorld(p, m.World); err != nil {
		return err
	}
	if err := addPvp(p, m.Pvp); err != nil {
		return err
	}
	return addTransport(p, m.Streams)
}
