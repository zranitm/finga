package itemcalls_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"finga/internal/application/world/itemcalls"
	"finga/internal/application/world/worldtest"
	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
)

// counts tallies the calls the pool queued and finished.
type counts struct{ started, finished atomic.Int32 }

func (e *counts) CallQueued() { e.started.Add(1) }

func (e *counts) CallDone() { e.finished.Add(1) }

func TestAPanickingJobIsRecordedAndTheWorkerGoesOn(t *testing.T) {
	var logs bytes.Buffer
	obs := &counts{}
	w := itemcalls.NewPool(
		itemcalls.Deps{Observer: obs, Panics: panics.NewRecorder(slog.New(slog.NewJSONHandler(&logs, nil)), nil)},
		itemcalls.Options{Workers: 1},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	ran := make(chan struct{})
	w.Submit("test", func(context.Context) { panic("bad pickup") }, func(context.Context, error) {})
	w.Submit("test", func(context.Context) { close(ran) }, func(context.Context, error) {})
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker stopped after a job panicked")
	}
	cancel()
	<-done
	if obs.finished.Load() != 2 || !strings.Contains(logs.String(), `"flow":"job"`) ||
		!strings.Contains(logs.String(), `"panic":"bad pickup"`) {
		t.Fatalf("finished %d, log %q", obs.finished.Load(), logs.String())
	}
}

// finishPanics is an observer whose CallDone panics, outside any call.
type finishPanics struct{}

func (finishPanics) CallQueued() {}

func (finishPanics) CallDone() { panic("broken gauge") }

func TestAPanicInAWorkerOutsideAJobStopsThePool(t *testing.T) {
	w := itemcalls.NewPool(
		itemcalls.Deps{Observer: finishPanics{}, Panics: worldtest.DiscardPanics()},
		itemcalls.Options{Workers: 2},
	)
	w.Submit("test", func(context.Context) {}, func(context.Context, error) {})
	done := make(chan error, 1)
	go func() { done <- w.Run(context.Background()) }()
	select {
	case err := <-done:
		if e, ok := errors.AsType[*panics.Error](err); !ok || e.Value != "broken gauge" {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the pool kept running after a worker panicked")
	}
}

func TestAPanickingJobSettlesItsCaller(t *testing.T) {
	w := itemcalls.NewPool(
		itemcalls.Deps{Observer: &counts{}, Panics: worldtest.DiscardPanics()},
		itemcalls.Options{Workers: 1},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	settled := make(chan error, 1)
	w.Submit("test", func(context.Context) { panic("bad call") }, func(_ context.Context, err error) { settled <- err })
	select {
	case err := <-settled:
		if err == nil || !strings.Contains(err.Error(), "bad call") {
			t.Fatalf("settled with %v, want the panic", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the caller of a panicking job was never settled")
	}
	cancel()
	<-done
}

// A job runs under its name as the operation its database transactions are counted under.
func TestAJobRunsUnderItsNameAsTheOperation(t *testing.T) {
	w := itemcalls.NewPool(
		itemcalls.Deps{Observer: &counts{}, Panics: worldtest.DiscardPanics()},
		itemcalls.Options{Workers: 1},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	got := make(chan string, 1)
	w.Submit("equip", func(ctx context.Context) { got <- metrics.Operation(ctx) }, func(context.Context, error) {})
	select {
	case op := <-got:
		if op != "equip" {
			t.Errorf("the job ran under the operation %q, want equip", op)
		}
	case <-time.After(5 * time.Second):
		t.Error("the job never ran")
	}
	cancel()
	<-done
}
