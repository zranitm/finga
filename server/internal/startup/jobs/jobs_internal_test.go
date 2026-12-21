package jobs

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// runEvery runs once each interval, until its context ends.
func TestRunEveryRunsEachInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const every = time.Second
		ctx, stop := context.WithCancel(t.Context())
		var runs atomic.Int32
		done := make(chan error, 1)
		go func() { done <- runEvery(ctx, every, func(time.Time) { runs.Add(1) }) }()
		time.Sleep(3*every + every/2)
		synctest.Wait()
		if got := runs.Load(); got != 3 {
			t.Fatalf("it ran %d times in three and a half intervals, want 3", got)
		}
		stop()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
