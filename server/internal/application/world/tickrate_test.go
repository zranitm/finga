package world_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	"finga/config"
	"finga/internal/application/world"
	"finga/internal/model/gamedata/gamedatatest"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/kernel"
	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/metrics"
)

// built is what world.New answers for a tick of hz over the game's own data; no other module is called while it builds.
func built(t *testing.T, hz int) error {
	t.Helper()
	registry := metrics.NewRegistry()
	tasks, err := module.NewTasks(registry)
	if err != nil {
		t.Fatal(err)
	}
	m, err := module.New(
		"world",
		module.Process{
			Logger:   slog.New(slog.DiscardHandler),
			Registry: registry,
			Traces:   noop.NewTracerProvider(),
			Tasks:    tasks,
			Roots:    &module.Roots{},
		},
		facade.Rules{Internal: kernel.ErrInternal},
	)
	if err != nil {
		t.Fatal(err)
	}
	data, err := load.Dir(gamedatatest.ShippedDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.World{
		TickRateHz:         hz,
		CheckpointInterval: 30 * time.Second,
		FlushTimeout:       time.Second,
		ItemCalls:          config.ItemCalls{Workers: 1, BatchMax: 32},
		Channels:           config.Channels{Cap: 150, Idle: 5 * time.Minute},
	}
	_, err = world.New(world.Deps{
		Calls:      m.Calls,
		Logger:     m.Logger,
		Panics:     m.Panics,
		Registry:   m.Registry(),
		Tasks:      m,
		Traces:     m.Traces(),
		TraceRoots: m.TraceRoots,
		Config:     cfg,
		Data:       data,
		ID:         "w",
		Ports:      world.Ports{},
	})
	return err
}

// A tick that splits a movement step is refused, as the client predicts in whole steps: 25 Hz holds 2.4 steps of 1/60 s, and 120 Hz half of one.
func TestATickThatSplitsAMovementStepIsRefused(t *testing.T) {
	for _, hz := range []int{25, 120} {
		if err := built(t, hz); err == nil || !strings.Contains(err.Error(), "tick_rate_hz") {
			t.Fatalf("%d Hz: %v", hz, err)
		}
	}
}

// One second holds whole movement steps, but it outlasts the Warrior's 900 ms attack.
func TestATickLongerThanAnActionIsRefused(t *testing.T) {
	if err := built(
		t,
		1,
	); err == nil || !strings.Contains(err.Error(), "tick_rate_hz") ||
		!strings.Contains(err.Error(), "warrior") {
		t.Fatalf("1 Hz: %v", err)
	}
}

// The interval is cut to whole nanoseconds, so 30 Hz holds 1.99999998 steps of 1/60 s; the rate itself divides evenly.
func TestATickOfWholeStepsIsAcceptedAtAnyRate(t *testing.T) {
	for _, hz := range []int{10, 12, 15, 20, 30, 60} {
		if err := built(t, hz); err != nil {
			t.Fatalf("%d Hz: %v", hz, err)
		}
	}
}
