package jobs

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
	"finga/pkg/panics"
)

func quiet() *panics.Recorder { return panics.NewRecorder(slog.New(slog.DiscardHandler), nil) }

// The matcher runs once each interval, until its context ends.
func TestTheMatcherRunsEachInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		var runs atomic.Int32
		done := make(chan error, 1)
		go func() { done <- matchEach(ctx, matchEvery, func(time.Time) { runs.Add(1) }) }()
		time.Sleep(3*matchEvery + matchEvery/2)
		synctest.Wait()
		if got := runs.Load(); got != 3 {
			t.Fatalf("the matcher ran %d times in three and a half intervals, want 3", got)
		}
		stop()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

// results hands each of its pvp.Results to the follow's record, then waits for ctx.
func results(rs ...pvp.Result) func(context.Context, func(pvp.Result)) error {
	return func(ctx context.Context, record func(pvp.Result)) error {
		for _, r := range rs {
			record(r)
		}
		<-ctx.Done()
		return nil
	}
}

// Each result is stored on its own: one whose store hangs holds up no other match's, and recordEach waits for it before it returns.
func TestASlowStoreHoldsUpNoOtherResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow, quick := pvp.Result{Match: kernel.NewMatchID()}, pvp.Result{Match: kernel.NewMatchID()}
		release := make(chan struct{})
		var mu sync.Mutex
		stored := map[kernel.MatchID]bool{}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- recordEach(ctx, quiet(), results(slow, quick), func(_ context.Context, r pvp.Result) {
				if r.Match == slow.Match {
					<-release
				}
				mu.Lock()
				stored[r.Match] = true
				mu.Unlock()
			})
		}()
		synctest.Wait()
		mu.Lock()
		if !stored[quick.Match] || stored[slow.Match] {
			t.Fatalf("stored %v: want the quick match's, not the slow one's", stored)
		}
		mu.Unlock()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("recordEach returned with a store under way: %v", err)
		default:
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if !stored[slow.Match] {
			t.Fatal("the slow match was never stored")
		}
	})
}

// No more than storesAtOnce results are stored at once; the rest wait.
func TestResultsAreStoredStoresAtOnceAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const total = storesAtOnce + 5
		rs := make([]pvp.Result, total)
		for i := range rs {
			rs[i] = pvp.Result{Match: kernel.NewMatchID()}
		}
		release := make(chan struct{})
		var running, most, stored atomic.Int32
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- recordEach(ctx, quiet(), results(rs...), func(context.Context, pvp.Result) {
				n := running.Add(1)
				most.Store(max(most.Load(), n))
				<-release
				running.Add(-1)
				stored.Add(1)
			})
		}()
		synctest.Wait()
		if got := running.Load(); got != storesAtOnce {
			t.Fatalf("%d stores under way with %d results waiting, want %d", got, total, storesAtOnce)
		}
		close(release)
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if stored.Load() != total || most.Load() != storesAtOnce {
			t.Fatalf(
				"stored %d of %d, at most %d at once, want all, at most %d",
				stored.Load(),
				total,
				most.Load(),
				storesAtOnce,
			)
		}
	})
}

// A store that panics is recorded as the job's and stops no other.
func TestAStoreThatPanicsStopsNoOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bad, good := pvp.Result{Match: kernel.NewMatchID()}, pvp.Result{Match: kernel.NewMatchID()}
		var stored atomic.Bool
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- recordEach(ctx, quiet(), results(bad, good), func(_ context.Context, r pvp.Result) {
				if r.Match == bad.Match {
					panic("store corrupt")
				}
				stored.Store(true)
			})
		}()
		synctest.Wait()
		cancel()
		if err := <-done; err != nil || !stored.Load() {
			t.Fatalf("recordEach returned %v, the good match stored %v", err, stored.Load())
		}
	})
}
