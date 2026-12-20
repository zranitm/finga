// Package account is the account module: accounts, sessions and settings; its types and kernel errors are the module's contract.
package account

import (
	"context"
	"fmt"

	"finga/config"
	"finga/internal/application/account/password"
	"finga/pkg/hub"
	"finga/pkg/ratelimit"
)

// Module is the account module; every call to it goes through these methods.
type Module struct {
	store    Store
	notifier Notifier          // hears of every ended session
	hasher   *password.Hasher  // the Argon2id cost and how many hashes run at once, from the config
	dummy    string            // verified for unknown usernames, so they take as long
	byUser   ratelimit.Limiter // per-IP limits belong to the edge (nginx)
	sessions *hub.Hub[Event]
}

// New builds the module; it fails when the hasher cannot make the dummy hash.
func New(cfg config.Account, store Store) (*Module, error) {
	pw := cfg.Password
	sessions := hub.New[Event](sessionsQueue)
	m := &Module{
		store:    store,
		notifier: notifier{sessions: sessions},
		hasher: password.NewHasher(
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
		byUser:   ratelimit.NewBuckets(loginRatePerMinute/60.0, loginBurst),
		sessions: sessions,
	}
	if err := m.hashDummy(); err != nil {
		return nil, err
	}
	return m, nil
}

// hashDummy makes the hash an unknown username's login verifies.
func (m *Module) hashDummy() error {
	dummy, err := m.hasher.Hash(context.Background(), dummySecret)
	if err != nil {
		return fmt.Errorf("account: dummy hash: %w", err)
	}
	m.dummy = dummy
	return nil
}
