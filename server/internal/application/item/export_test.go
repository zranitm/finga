package item

import "log/slog"

// Deps are what NewModuleOver builds a Module over.
type Deps struct {
	Store   Store
	Content Content
	Logger  *slog.Logger
	Dice    Dice // nil for a Module whose calls never roll
}

// NewModuleOver gives the external tests a Module over a store, with no dice check.
func NewModuleOver(d Deps) *Module { return newModule(d.Store, d.Content, d.Logger, d.Dice) }
