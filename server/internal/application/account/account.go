// Package account is the account module's facade: accounts, sessions and settings; its types and kernel errors are the module's contract.
package account

import (
	"context"
	"time"

	"finga/config"
	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
)

// Module is the account module; every call to it goes through these methods.
type Module struct {
	svc      useCases
	sessions *hub.Hub[Event]
}

// useCases is the module's use cases, as the facade calls them.
type useCases interface {
	Register(ctx context.Context, in RegisterInput) (model.Account, error)
	Login(ctx context.Context, in LoginInput) (string, error)
	Validate(ctx context.Context, token string) (model.Principal, error)
	Rotate(ctx context.Context, sessionID kernel.SessionID) (string, error)
	Check(ctx context.Context, sessionID kernel.SessionID) error
	Revoke(ctx context.Context, sessionID kernel.SessionID) error
	RevokeAll(ctx context.Context, accountID kernel.AccountID) error
	Settings(ctx context.Context, id kernel.AccountID) (model.Settings, error)
	UpdateSettings(ctx context.Context, id kernel.AccountID, s model.Settings) error
	PruneSessions(ctx context.Context, before time.Time, limit int) (int64, error)
}

// New builds the module.
func New(cfg config.Account, store Store) (*Module, error) {
	pw := cfg.Password
	sessions := hub.New[Event](sessionsQueue)
	svc, err := newCases(casesDeps{
		Store:    store,
		Notifier: notifier{sessions: sessions},
		Hasher: password.NewHasher(
			password.Params{
				Time:    pw.Time,
				Memory:  pw.MemoryKiB,
				Threads: pw.Threads,
				SaltLen: password.Default.SaltLen,
				KeyLen:  password.Default.KeyLen,
			},
			pw.Concurrent,
			pw.Wait,
		),
	})
	if err != nil {
		return nil, err
	}
	return &Module{svc: svc, sessions: sessions}, nil
}

// PruneSessions deletes at most limit sessions that ended, revoked or expired, before before; it reports how many.
func (m *Module) PruneSessions(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.svc.PruneSessions(ctx, before, limit)
}

// Register creates an account.
func (m *Module) Register(ctx context.Context, c Credentials) (Account, error) {
	a, err := m.svc.Register(ctx, RegisterInput(c))
	return accountOf(a), err
}

// Login issues a session and its first token.
func (m *Module) Login(ctx context.Context, c Credentials) (string, error) {
	return m.svc.Login(ctx, LoginInput(c))
}

// Validate resolves a token to its session.
func (m *Module) Validate(ctx context.Context, token string) (Principal, error) {
	p, err := m.svc.Validate(ctx, token)
	return Principal(p), err
}

// Rotate issues a session's next token.
func (m *Module) Rotate(ctx context.Context, id kernel.SessionID) (string, error) {
	return m.svc.Rotate(ctx, id)
}

// Check reports whether a session is still active.
func (m *Module) Check(ctx context.Context, id kernel.SessionID) error {
	return m.svc.Check(ctx, id)
}

// Revoke ends one session.
func (m *Module) Revoke(ctx context.Context, id kernel.SessionID) error {
	return m.svc.Revoke(ctx, id)
}

// RevokeAll ends every session of an account.
func (m *Module) RevokeAll(ctx context.Context, id kernel.AccountID) error {
	return m.svc.RevokeAll(ctx, id)
}

// Settings reads an account's settings.
func (m *Module) Settings(ctx context.Context, id kernel.AccountID) (Settings, error) {
	s, err := m.svc.Settings(ctx, id)
	return settingsOf(s), err
}

// UpdateSettings saves an account's settings.
func (m *Module) UpdateSettings(ctx context.Context, id kernel.AccountID, s Settings) error {
	return m.svc.UpdateSettings(ctx, id, s.model())
}
