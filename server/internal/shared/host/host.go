// Package host runs one process and the modules in it: its listeners, the ops endpoints, background tasks and graceful shutdown.
package host

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/load"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/tracing"
	"finga/pkg/runner"
)

// traceFlushTimeout bounds the export of the spans left at Close, inside the margin Compose leaves after shutdown_grace.
const traceFlushTimeout = 2 * time.Second

// opsListener is the ops endpoints' listener, as the logs name it.
const opsListener = "ops"

// Options describe one process.
type Options struct {
	Name     string // the process, as its own logs and its traces name it
	Settings Settings
	Logger   *slog.Logger         // with the process's "service" already on it, as Start gives it
	Registry *prometheus.Registry // served on /metrics
}

// Host is one process, carrying one module or many.
type Host struct {
	// Traces mints every span's IDs and exports the sampled ones; Close flushes it.
	Traces trace.TracerProvider

	opts      Options
	tasks     *taskList
	roots     *traceRoots
	db        *database
	listeners []runner.Listener
	drains    []func(ctx context.Context)
	data      *gamedata.Data
	run       *runner.Runner
	closers   []func()
}

// Kind is what a task's failure does; every task says which.
type Kind = runner.Kind

const (
	// Vital tasks own live game state: their failure drains the process and it exits non-zero.
	Vital = runner.Vital
	// Restartable tasks keep no live state of their own: a failure restarts the task with backoff.
	Restartable = runner.Restartable
)

// New builds the process; add its modules, then Run.
func New(opts Options) (*Host, error) {
	restarts, err := metrics.NewTaskRestarts(opts.Registry)
	if err != nil {
		return nil, err
	}
	h := &Host{opts: opts, tasks: &taskList{restarts: restarts}, roots: &traceRoots{}}
	h.db = &database{settings: opts.Settings.Database, registry: opts.Registry}
	traces, err := tracing.New(
		context.Background(),
		opts.Settings.Tracing,
		tracing.Options{Service: opts.Name, Version: buildVersion, Root: h.roots.isRoot, Logger: opts.Logger},
	)
	if err != nil {
		return nil, err
	}
	h.Traces = traces
	h.OnClose(func() { // first in, so it runs last: the spans the rest end are flushed too
		ctx, cancel := context.WithTimeout(context.Background(), traceFlushTimeout)
		defer cancel()
		_ = traces.Shutdown(ctx)
	})
	h.OnClose(h.db.close) // after the tracer, so the pool is let go first and the spans of its last queries are flushed
	return h, nil
}

// Registry is where modules register their own metrics; it is served on /metrics.
func (h *Host) Registry() prometheus.Registerer { return h.opts.Registry }

// GameData is the game data in Settings.DataDir, loaded at the first call and shared by every module after.
func (h *Host) GameData() (*gamedata.Data, error) {
	if h.data == nil {
		data, err := load.Dir(h.opts.Settings.DataDir)
		if err != nil {
			return nil, err
		}
		h.data = data
	}
	return h.data, nil
}

// Serve adds a listener that serves handler over HTTP, as the server serves its players.
func (h *Host) Serve(name, addr string, handler http.Handler) {
	h.listeners = append(h.listeners, runner.Listener{Name: name, Addr: addr, Server: runner.HTTP(handler)})
}

// OnDrain adds a step that runs once readiness drops, before the listeners stop.
func (h *Host) OnDrain(drain func(ctx context.Context)) { h.drains = append(h.drains, drain) }

// Run serves until ctx ends, then shuts down gracefully.
func (h *Host) Run(ctx context.Context) error {
	ops := runner.Probes(func() bool { return h.run.Ready() }, metrics.Handler(h.opts.Registry))
	listeners := append(
		slices.Clone(h.listeners),
		runner.Listener{Name: opsListener, Addr: h.opts.Settings.Ops, Server: runner.HTTP(ops)},
	)
	h.run = runner.New(
		runner.Options{
			Logger:        h.opts.Logger,
			ShutdownGrace: h.opts.Settings.ShutdownGrace,
			Drain:         h.drain,
			Restarts:      h.tasks.restarts,
		},
		listeners,
		h.tasks.tasks,
	)
	return h.run.Run(ctx)
}

// drain runs the modules' steps, in the order they were added.
func (h *Host) drain(ctx context.Context) {
	for _, d := range h.drains {
		d(ctx)
	}
}

// OnClose adds something Close releases (a pool, the tracer provider).
func (h *Host) OnClose(f func()) { h.closers = append(h.closers, f) }

// Close releases what the composition root opened, last first.
func (h *Host) Close() {
	for _, closer := range slices.Backward(h.closers) {
		closer()
	}
}
