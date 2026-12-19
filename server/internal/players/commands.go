package players

import (
	"context"
	"log/slog"
	"time"

	accountmodel "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// Ports fail with a failure.ServiceError.

// CommandsSessions checks a Hello's token and rotates it.
type CommandsSessions interface {
	Validate(ctx context.Context, token string) (accountmodel.Principal, error)
	Rotate(ctx context.Context, sessionID kernel.SessionID) (string, error)
}

// CommandsItems is the item module's end of a login: what a character sold to a shop may be bought back until then.
type CommandsItems interface {
	ClearBuyBack(ctx context.Context, character kernel.CharacterID) error
}

// CommandsObserver counts the players online.
type CommandsObserver interface {
	OnlineChanged(delta int)
}

// CommandsDeps are what Hello is built from.
type CommandsDeps struct {
	Sessions CommandsSessions
	Registry *Connections // the sessions both flows share
	Items    CommandsItems
	Logger   *slog.Logger
	Observer CommandsObserver
}

// CommandsOptions tune the Hello.
type CommandsOptions struct {
	JoinTimeout time.Duration // a Hello's whole join, retries included
}

const rotateTimeout = 5 * time.Second

// Commands runs a connection's Hello over the registry's connections.
type Commands struct {
	deps     CommandsDeps
	opts     CommandsOptions
	sessions *Connections
}

// NewCommands builds Hello over deps.
func NewCommands(deps CommandsDeps, opts CommandsOptions) *Commands {
	return &Commands{deps: deps, opts: opts, sessions: deps.Registry}
}

// Draining reports whether the server drains; new connections are refused from then on.
func (g *Commands) Draining() bool { return g.sessions.Draining() }
