package social

import (
	"context"
	"errors"
	"time"

	"finga/internal/model/kernel"
	"finga/pkg/panics"
	"finga/pkg/retry"
)

// The players go offline once the server's subscription has stayed gone serverGrace; marking them takes up to sweepTimeout, and a sweep cut short tries again after sweepRetry, backing off to sweepRetryMax.
const (
	serverGrace   = 30 * time.Second
	sweepTimeout  = 10 * time.Second
	sweepRetry    = 5 * time.Second
	sweepRetryMax = time.Minute
)

// ServerLeft says the server's subscription ended: once it has stayed gone serverGrace, its players go offline; one back in time registers them again.
func (m *Module) ServerLeft() {
	wait := retry.Backoff(sweepRetry, sweepRetryMax)
	var try func()
	try = func() {
		m.panics.Do(context.Background(), panics.FlowJob, func() {
			if err := m.sweepGone(); err != nil && !errors.Is(err, errBack) {
				time.AfterFunc(wait.NextBackOff(), try) // a dead server never comes back to finish it
			}
		}, "job", "sweep")
	}
	time.AfterFunc(serverGrace, try)
}

// errBack ends a sweep: the server is back and registers its players again.
var errBack = errors.New("social: the server is back")

// sweepGone takes a gone server's players offline, until one fails or the server is back.
func (m *Module) sweepGone() error {
	ctx, cancel := context.WithTimeout(context.Background(), sweepTimeout)
	defer cancel()
	for id, conn := range m.notes.through() {
		if err := m.sweep(ctx, id, conn); err != nil {
			return err
		}
	}
	return nil
}

// sweep takes one player of a gone server offline, unless the server is back.
func (m *Module) sweep(ctx context.Context, id kernel.CharacterID, conn string) error {
	if err := m.registering.Acquire(ctx, 1); err != nil {
		return err
	}
	defer m.registering.Release(1)
	if m.notes.subscribed() {
		return errBack
	}
	return m.parties.Offline(ctx, id, conn)
}
