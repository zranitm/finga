package players

import (
	"context"
	"log/slog"
	"time"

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

// KeeperOptions tune the keeper.
type KeeperOptions struct {
	SessionCheckInterval time.Duration // how often every session is checked with KeeperSessions
}

// Keeper keeps the registry's sessions: it checks that their logins still hold, and drains them at a restart.
type Keeper struct {
	deps     KeeperDeps
	opts     KeeperOptions
	sessions *Connections
}

// NewKeeper builds the keeper over deps.
func NewKeeper(deps KeeperDeps, opts KeeperOptions) *Keeper {
	return &Keeper{
		deps:     deps,
		opts:     opts,
		sessions: deps.Registry,
	}
}

// Run checks the sessions every interval until ctx is done; a panic in a round ends it as an error.
func (g *Keeper) Run(ctx context.Context) (err error) {
	defer panics.Capture(&err)
	g.checkSessionsEvery(ctx)
	return nil
}
