package players

import (
	"context"

	"finga/internal/application/account"
	accountmodel "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// OwnModule is the account module as the server calls it.
type OwnModule interface {
	Validate(ctx context.Context, token string) (account.Principal, error)
	Rotate(ctx context.Context, id kernel.SessionID) (string, error)
	Check(ctx context.Context, id kernel.SessionID) error
}

// Guard is the login-session ports of the Hello, the token rotation and the session check, over the account module.
type Guard struct{ a OwnModule }

// NewGuard adapts the account module.
func NewGuard(a OwnModule) Guard { return Guard{a: a} }

// Validate resolves a token to its principal.
func (g Guard) Validate(ctx context.Context, token string) (accountmodel.Principal, error) {
	p, err := g.a.Validate(ctx, token)
	if err != nil {
		return accountmodel.Principal{}, wrap(err)
	}
	return p, nil
}

// Rotate issues a session's next token.
func (g Guard) Rotate(ctx context.Context, id kernel.SessionID) (string, error) {
	token, err := g.a.Rotate(ctx, id)
	return token, wrap(err)
}

// Check reports whether a session is still active.
func (g Guard) Check(ctx context.Context, id kernel.SessionID) error { return wrap(g.a.Check(ctx, id)) }
