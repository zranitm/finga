package account

import (
	"context"

	"finga/internal/application/account/password"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
	"finga/pkg/ratelimit"
)

// SessionsOnly is a module with only its sessions stream, and the notifier its application tells, for the revoke reason test.
func SessionsOnly() (*Module, Notifier) {
	sessions := hub.New[Event](sessionsQueue)
	return &Module{sessions: sessions}, notifier{sessions: sessions}
}

// NewModuleOver is a module over store, telling n of ended sessions and hashing with h.
func NewModuleOver(store Store, n Notifier, h *password.Hasher) (*Module, error) {
	m := &Module{
		store:    store,
		notifier: n,
		hasher:   h,
		byUser:   ratelimit.NewBuckets(loginRatePerMinute/60.0, loginBurst),
		sessions: hub.New[Event](sessionsQueue),
	}
	if err := m.hashDummy(); err != nil {
		return nil, err
	}
	return m, nil
}

// Verify and Issue are the steps of a login, which the module does not export.
func (m *Module) Verify(ctx context.Context, username, pw string) (kernel.AccountID, error) {
	return m.verify(ctx, username, pw)
}

func (m *Module) Issue(ctx context.Context, id kernel.AccountID) (string, error) {
	return m.issue(ctx, id)
}
