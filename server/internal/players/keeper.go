package players

import (
	"context"
	"log/slog"

	"finga/internal/model/kernel"
	"finga/pkg/panics"
)

// KeeperSessions checks that a login session still holds; the minute check asks it.
type KeeperSessions interface {
	Check(ctx context.Context, sessionID kernel.SessionID) error
}

// KeeperDeps are what the keeper is built from.
type KeeperDeps struct {
	Sessions KeeperSessions
	Registry *Connections // the sessions both flows share
	Logger   *slog.Logger
	Panics   *panics.Recorder // a round's call for one player, which runs on its own goroutine
}

// Keeper keeps the registry's sessions: it checks that their logins still hold, and drains them at a restart.
type Keeper struct {
	deps     KeeperDeps
	sessions *Connections
}

// NewKeeper builds the keeper over deps.
func NewKeeper(deps KeeperDeps) *Keeper {
	return &Keeper{
		deps:     deps,
		sessions: deps.Registry,
	}
}
