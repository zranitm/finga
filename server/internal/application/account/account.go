// Package account is the account module's facade: accounts, sessions and settings; its types and kernel errors are the module's contract.
package account

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"

	"finga/config"
	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/shared/facade"
	"finga/internal/shared/kernel"
	"finga/pkg/hub"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
	"finga/pkg/runner"
)

// Module is the account module; every call to it goes through these methods.
type Module struct {
	calls    *facade.Calls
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
}

// Deps are what the module is built from.
type Deps struct {
	Calls    *facade.Calls         // traces, counts and times its facade calls
	Logger   *slog.Logger          // its lines, tagged with the module
	Registry prometheus.Registerer // where it registers its own metrics
	Tasks    runner.Tasks          // where it adds its background jobs
	Config   config.Account
	Store    Store // its persistence, which the wiring builds on the process's database
}

// New builds the module and adds its session retention task.
func New(d Deps) (*Module, error) {
	retentionMetrics, err := retentionprom.New(d.Registry, "account")
	if err != nil {
		return nil, err
	}
	pw := d.Config.Password
	sessions := hub.New[Event](sessionsQueue)
	svc, err := newCases(casesDeps{
		Store:    d.Store,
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
	s := d.Config.Sessions
	ended := retention.Policy{Keep: s.Keep, Every: s.PruneEvery, Batch: s.PruneBatch, Gap: s.PruneGap}
	d.Tasks.Task("session retention", func(ctx context.Context) error {
		return retention.Run(ctx, "sessions", ended, svc.PruneSessions, retentionMetrics, d.Logger)
	}, runner.Restartable)
	return &Module{calls: d.Calls, svc: svc, sessions: sessions}, nil
}

// Register creates an account.
func (m *Module) Register(ctx context.Context, c Credentials) (_ Account, err error) {
	ctx, call := m.calls.Start(ctx, "Register")
	defer call.End(&err)
	a, err := m.svc.Register(ctx, RegisterInput(c))
	return accountOf(a), err
}

// Login issues a session and its first token.
func (m *Module) Login(ctx context.Context, c Credentials) (_ string, err error) {
	ctx, call := m.calls.Start(ctx, "Login")
	defer call.End(&err)
	return m.svc.Login(ctx, LoginInput(c))
}

// Validate resolves a token to its session.
func (m *Module) Validate(ctx context.Context, token string) (_ Principal, err error) {
	ctx, call := m.calls.Start(ctx, "Validate")
	defer call.End(&err)
	p, err := m.svc.Validate(ctx, token)
	return Principal(p), err
}

// Rotate issues a session's next token.
func (m *Module) Rotate(ctx context.Context, id kernel.SessionID) (_ string, err error) {
	ctx, call := m.calls.Start(ctx, "Rotate")
	defer call.End(&err)
	return m.svc.Rotate(ctx, id)
}

// Check reports whether a session is still active.
func (m *Module) Check(ctx context.Context, id kernel.SessionID) (err error) {
	ctx, call := m.calls.Start(ctx, "Check")
	defer call.End(&err)
	return m.svc.Check(ctx, id)
}

// Revoke ends one session.
func (m *Module) Revoke(ctx context.Context, id kernel.SessionID) (err error) {
	ctx, call := m.calls.Start(ctx, "Revoke")
	defer call.End(&err)
	return m.svc.Revoke(ctx, id)
}

// RevokeAll ends every session of an account.
func (m *Module) RevokeAll(ctx context.Context, id kernel.AccountID) (err error) {
	ctx, call := m.calls.Start(ctx, "RevokeAll")
	defer call.End(&err)
	return m.svc.RevokeAll(ctx, id)
}

// Settings reads an account's settings.
func (m *Module) Settings(ctx context.Context, id kernel.AccountID) (_ Settings, err error) {
	ctx, call := m.calls.Start(ctx, "Settings")
	defer call.End(&err)
	s, err := m.svc.Settings(ctx, id)
	return settingsOf(s), err
}

// UpdateSettings saves an account's settings.
func (m *Module) UpdateSettings(ctx context.Context, id kernel.AccountID, s Settings) (err error) {
	ctx, call := m.calls.Start(ctx, "UpdateSettings")
	defer call.End(&err)
	return m.svc.UpdateSettings(ctx, id, s.model())
}
