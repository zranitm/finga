package online

import (
	"context"
	"log/slog"
	"time"

	"finga/internal/application/account"
	"finga/internal/model/kernel"
)

// LoginsSessions checks a Hello's token and rotates it.
type LoginsSessions interface {
	Validate(ctx context.Context, token string) (account.Principal, error)
	Rotate(ctx context.Context, sessionID kernel.SessionID) (string, error)
}

// LoginsItems is the item module's end of a login: what a character sold to a shop may be bought back until then.
type LoginsItems interface {
	ClearBuyBack(ctx context.Context, character kernel.CharacterID) error
}

// LoginsDeps are what Hello is built from.
type LoginsDeps struct {
	Sessions LoginsSessions
	Registry *Connections // the sessions both flows share
	Items    LoginsItems
	Logger   *slog.Logger
}

// LoginsOptions tune the Hello.
type LoginsOptions struct {
	JoinTimeout time.Duration // a Hello's whole join, retries included
}

const rotateTimeout = 5 * time.Second

// Logins runs a connection's Hello over the registry's connections.
type Logins struct {
	deps     LoginsDeps
	opts     LoginsOptions
	sessions *Connections
}

// NewLogins builds Hello over deps.
func NewLogins(deps LoginsDeps, opts LoginsOptions) *Logins {
	return &Logins{deps: deps, opts: opts, sessions: deps.Registry}
}
