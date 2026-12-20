package character

import "log/slog"

// NewModuleOver is a module over store and content, granting starter items through starter.
func NewModuleOver(store Store, content Content, starter StarterItems, log *slog.Logger) *Module {
	return &Module{store: store, content: content, starter: starter, log: log}
}
