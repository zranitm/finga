package account

import (
	"context"

	"finga/internal/application/account/password"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
	"finga/pkg/ratelimit"
)

// NewModuleOver is a module over store, hashing with h.
func NewModuleOver(store Store, h *password.Hasher) (*Module, error) {
	m := &Module{
		store:    store,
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
