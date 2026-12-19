package players

import (
	"context"
	"log/slog"

	"finga/internal/application/account"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
	modelplayers "finga/internal/model/players"
	"finga/pkg/hub"
	"finga/pkg/panics"
)

// OwnModule is the account module as the server calls it.
type OwnModule interface {
	Validate(ctx context.Context, token string) (account.Principal, error)
	Rotate(ctx context.Context, id kernel.SessionID) (string, error)
	Check(ctx context.Context, id kernel.SessionID) error
	Subscribe(node string) *hub.Sub[account.Event]
}

// Guard is the login-session ports of the Hello, the token rotation and the session check, over the account module.
type Guard struct{ a OwnModule }

// NewGuard adapts the account module.
func NewGuard(a OwnModule) Guard { return Guard{a: a} }

// Validate resolves a token to its principal.
func (g Guard) Validate(ctx context.Context, token string) (model.Principal, error) {
	p, err := g.a.Validate(ctx, token)
	if err != nil {
		return model.Principal{}, wrap(err)
	}
	return model.Principal{AccountID: p.AccountID, SessionID: p.SessionID}, nil
}

// Rotate issues a session's next token.
func (g Guard) Rotate(ctx context.Context, id kernel.SessionID) (string, error) {
	token, err := g.a.Rotate(ctx, id)
	return token, wrap(err)
}

// Check reports whether a session is still active.
func (g Guard) Check(ctx context.Context, id kernel.SessionID) error { return wrap(g.a.Check(ctx, id)) }

// SessionEnds is the application's SessionEnds over the account module.
type SessionEnds struct {
	a      OwnModule
	log    *slog.Logger
	panics *panics.Recorder
}

// NewSessionEnds adapts the account module; log hears the stream's breaks, and rec a panic handling it.
func NewSessionEnds(a OwnModule, log *slog.Logger, rec *panics.Recorder) SessionEnds {
	return SessionEnds{a: a, log: log, panics: rec}
}

// FollowSessionEnds follows the ended sessions until ctx ends.
func (s SessionEnds) FollowSessionEnds(ctx context.Context, node string, deliver func(modelplayers.SessionEnd)) {
	hub.Follow(ctx, func() *hub.Sub[account.Event] { return s.a.Subscribe(node) }, nil, func(e account.Event) {
		if end, ok := sessionEnd(e); ok {
			deliver(end)
		}
	}, hub.FollowOptions{Panics: s.panics, OnBreak: func(err error) {
		s.log.WarnContext(ctx, "session stream broke; subscribing again", "err", err)
	}})
}

// sessionEnd is one event as the server acts on it; false for one it has no name for.
func sessionEnd(e account.Event) (modelplayers.SessionEnd, bool) {
	switch e := e.(type) {
	case account.SessionRevoked:
		return modelplayers.SessionRevoked{Session: e.Session}, true
	case account.Revoked:
		return modelplayers.SessionsRevoked{Account: e.Account, NewLogin: e.Reason == account.RevokeNewLogin}, true
	}
	return nil, false
}
