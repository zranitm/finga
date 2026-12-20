package item

import (
	"log/slog"

	"finga/internal/model/kernel"
)

// Deps are what NewModuleOver builds a Module over.
type Deps struct {
	Store   Store
	Content Content
	Logger  *slog.Logger
	Dice    Dice // nil for a Module whose calls never roll
	Push    Push // nil for a Module whose pushes nobody hears
}

// NewModuleOver gives the external tests a Module over a store, with no dice check.
func NewModuleOver(d Deps) *Module {
	if d.Push == nil {
		d.Push = unheard{}
	}
	return newModule(d.Store, d.Content, d.Logger, d.Dice, d.Push)
}

// unheard is a push nobody hears.
type unheard struct{}

func (unheard) Push(kernel.Address, Delivery) bool { return false }
