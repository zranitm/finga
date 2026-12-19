package jobs

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// member is one character gone offline at a time, which PruneMembers forgets as the module does: offline since before the cutoff.
type member struct {
	mu        sync.Mutex
	offlineAt time.Time
	forgotten bool
}

func (m *member) PruneMembers(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forgotten || !m.offlineAt.Before(before) {
		return 0, nil
	}
	m.forgotten = true
	return 1, nil
}

func (m *member) isForgotten() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.forgotten
}

type forgotten struct {
	mu sync.Mutex
	n  int64
}

func (f *forgotten) Deleted(_ string, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n += n
}

func (f *forgotten) total() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func TestAMemberIsKeptAtFiftyNineSecondsAndForgottenAfterSixtyOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &member{offlineAt: time.Now()}
		cutoff := func() time.Time { return time.Now().Add(-memberKeep) }
		time.Sleep(59 * time.Second)
		if n, _ := m.PruneMembers(t.Context(), cutoff()); n != 0 {
			t.Fatal("forgotten at 59 s")
		}
		time.Sleep(2 * time.Second)
		if n, _ := m.PruneMembers(t.Context(), cutoff()); n != 1 {
			t.Fatal("kept at 61 s")
		}
	})
}

func TestTheSweepForgetsAMemberWithinTwoMinutesAndCountsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &member{offlineAt: time.Now()}
		var count forgotten
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error)
		go func() { done <- forgetMembers(ctx, m, &count, slog.New(slog.DiscardHandler)) }()
		time.Sleep(59 * time.Second)
		synctest.Wait()
		if m.isForgotten() {
			t.Fatal("forgotten at 59 s")
		}
		time.Sleep(61 * time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if !m.isForgotten() || count.total() != 1 {
			t.Fatalf(
				"forgotten %v, counted %d at 120 s; want one forgotten and counted",
				m.isForgotten(),
				count.total(),
			)
		}
	})
}
