// Package process is the one process the game runs in: what the modules add to it (their tasks, trace roots, listeners, drain steps and things to release), what they take of it (a logger, a panic recorder, the metrics registry, the tracer provider), and what runs them: shutdown drops readiness, runs the drain steps, stops the listeners, then the tasks. Every goroutine the game starts runs here or under a panics.Recorder, so no panic goes unrecovered.
package process

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/config"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/tracing"
	"finga/pkg/panics"
)

// Service is the process, as its own logs and its traces name it.
const Service = "finga"

// Process is one running game: build it, add the modules to it, run it, close it.
type Process struct {
	cfg       config.Config
	log       *slog.Logger // with the process's "service" already on it
	registry  *prometheus.Registry
	traces    trace.TracerProvider // mints every span's IDs and exports the sampled ones; Close flushes it
	panics    *metrics.Panics
	mu        sync.Mutex
	recorders map[string]*panics.Recorder
	restarts  *metrics.TaskRestarts
	tasks     []Task
	roots     []func(name string) bool
	listeners []Listener // the ones AddListener adds
	ready     atomic.Bool
	drains    []func(ctx context.Context)
	closers   []func()
}

// New builds the process over cfg, logging to log; version is the build's. Add its modules, then Run.
func New(cfg config.Config, log *slog.Logger, registry *prometheus.Registry, version string) (*Process, error) {
	if cfg.Tracing.FlushTimeout <= 0 {
		return nil, errors.New("Tracing.FlushTimeout must be positive")
	}
	restarts, err := metrics.NewTaskRestarts(registry)
	if err != nil {
		return nil, err
	}
	count, err := metrics.NewPanics(registry)
	if err != nil {
		return nil, err
	}
	p := &Process{
		cfg:       cfg,
		log:       log,
		registry:  registry,
		recorders: map[string]*panics.Recorder{},
		restarts:  restarts,
		panics:    count,
	}
	traces, err := tracing.New(
		context.Background(),
		cfg.Tracing,
		tracing.Options{Service: Service, Version: version, Root: p.isRoot, Logger: log},
	)
	if err != nil {
		return nil, err
	}
	p.traces = traces
	p.OnClose(func() { // first in, so it runs last: the spans the rest end are flushed too
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Tracing.FlushTimeout)
		defer cancel()
		_ = traces.Shutdown(ctx)
	})
	if cfg.Ops.Addr != "" {
		p.AddListener(opsListener, cfg.Ops.Addr, Probes(p.Ready, metrics.Handler(registry)))
	}
	return p, nil
}

// Logger is the process's logger with the module's name on every line.
func (p *Process) Logger(module string) *slog.Logger { return p.log.With("module", module) }

// Recorder records the module's recovered panics and counts them under its name; a module's tasks use it too.
func (p *Process) Recorder(module string) *panics.Recorder {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, ok := p.recorders[module]
	if !ok {
		rec = panics.NewRecorder(p.Logger(module), p.panics.Of(module))
		p.recorders[module] = rec
	}
	return rec
}

// Registry is where the modules register their metrics, served on /metrics.
func (p *Process) Registry() *prometheus.Registry { return p.registry }

// Traces is the process's tracer provider.
func (p *Process) Traces() trace.TracerProvider { return p.traces }

// Task adds module's background job name, which runs until the process stops and whose panics the module's recorder records; its kind says what its failure does. A restartable one starts its restart count at zero.
func (p *Process) Task(
	module string,
	name string,
	run func(ctx context.Context) error,
	kind Kind,
) {
	p.Recorder(module) // its flows are series from the start
	if kind == Restartable {
		p.restarts.Init(module, name)
	}
	p.tasks = append(p.tasks, Task{Name: name, Module: module, Kind: kind, Run: run})
}

// TraceRoots adds a module's entry points: a root span whose name roots reports starts a sampled trace.
func (p *Process) TraceRoots(roots func(name string) bool) { p.roots = append(p.roots, roots) }

func (p *Process) isRoot(name string) bool {
	return slices.ContainsFunc(p.roots, func(root func(name string) bool) bool { return root(name) })
}

// AddListener adds a listener that serves handler over HTTP; Run serves them.
func (p *Process) AddListener(name, addr string, handler http.Handler) {
	p.listeners = append(p.listeners, Listener{Name: name, Addr: addr, Server: HTTP(handler, p.log)})
}

// OnDrain adds a step that runs once readiness drops, before the listeners stop.
func (p *Process) OnDrain(drain func(ctx context.Context)) { p.drains = append(p.drains, drain) }

// OnClose adds something Close releases (a pool, the tracer provider).
func (p *Process) OnClose(f func()) { p.closers = append(p.closers, f) }

// Close releases what the process opened, last first.
func (p *Process) Close() {
	for _, closer := range slices.Backward(p.closers) {
		closer()
	}
}
