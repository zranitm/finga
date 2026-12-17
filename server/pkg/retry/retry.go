// Package retry is how the game waits between tries: an exponential wait, jittered so that things that fail together
// do not retry together, on cenkalti/backoff.
package retry

import (
	"context"
	"time"

	"github.com/cenkalti/backoff/v5"
)

// Backoff is the wait between tries: first, doubling each time up to most, each jittered by up to half either way.
func Backoff(first, most time.Duration) *backoff.ExponentialBackOff {
	b := &backoff.ExponentialBackOff{
		InitialInterval:     first,
		RandomizationFactor: backoff.DefaultRandomizationFactor,
		Multiplier:          2,
		MaxInterval:         most,
	}
	b.Reset()
	return b
}

// Sleep waits d, or until ctx ends; it says whether the whole wait passed.
func Sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// AfterRun starts b over if the run that just failed lasted past b's longest wait: it held, so it is not a crash loop.
func AfterRun(b *backoff.ExponentialBackOff, ran time.Duration) {
	if ran > b.MaxInterval {
		b.Reset()
	}
}
