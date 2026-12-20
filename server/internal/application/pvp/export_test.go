package pvp

import (
	"context"
	"log/slog"
	"math/rand/v2"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/panics"
)

// NewModuleSeeded is the module over fakes, drawing its bots from rng, for the external tests.
func NewModuleSeeded(
	log *slog.Logger,
	rec *panics.Recorder,
	data *gamedata.Data,
	store Store,
	ports Ports,
	rng *rand.Rand,
) *Module {
	return newModule(log, rec, data, store, ports, rng)
}

// PartyChanged and Resync are the two callbacks of the follow of social's parties, which a test calls itself.
func (m *Module) PartyChanged(characters, members []kernel.CharacterID) {
	m.partyChanged(characters, members)
}

// Resync looks again at what a break may have hidden.
func (m *Module) Resync(ctx context.Context) { m.resync(ctx) }
