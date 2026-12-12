package retry_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"finga/pkg/retry"
)

func TestBackoffDoublesToItsMaxAndJittersEachWait(t *testing.T) {
	b := retry.Backoff(100*time.Millisecond, time.Second)
	// each wait lies within half either way of 100 ms, 200, 400, 800, then 1 s over and over
	for _, nominal := range []time.Duration{100, 200, 400, 800, 1000, 1000} {
		nominal *= time.Millisecond
		got := b.NextBackOff()
		if got < nominal/2 || got > nominal*3/2 {
			t.Errorf("wait %v, want within half of %v", got, nominal)
		}
	}
	seen := map[time.Duration]bool{}
	for range 20 {
		seen[retry.Backoff(time.Second, time.Minute).NextBackOff()] = true
	}
	if len(seen) < 2 {
		t.Error("twenty first waits were all the same: no jitter")
	}
}

func TestSleepWaitsThenSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if !retry.Sleep(t.Context(), 3*time.Second) || time.Since(start) != 3*time.Second {
			t.Fatalf("slept %v", time.Since(start))
		}
	})
}

func TestSleepEndsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start := time.Now()
		if retry.Sleep(ctx, time.Hour) || time.Since(start) != time.Second {
			t.Fatalf("a wait that outlived its context said it passed, after %v", time.Since(start))
		}
	})
}

func TestAfterRunStartsOverOnlyAfterARunPastTheLongestWait(t *testing.T) {
	b := retry.Backoff(100*time.Millisecond, time.Second)
	for range 5 {
		b.NextBackOff()
	}
	retry.AfterRun(b, time.Second) // as long as the longest wait is not past it: a crash loop goes on
	if got := b.NextBackOff(); got < 500*time.Millisecond {
		t.Errorf("a run of exactly the longest wait reset the wait: %v", got)
	}
	retry.AfterRun(b, 2*time.Second)
	if got := b.NextBackOff(); got > 150*time.Millisecond {
		t.Errorf("a run past the longest wait kept the wait: %v", got)
	}
}
