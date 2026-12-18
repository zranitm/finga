package dependencies

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/config"
	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/tracing"
	"finga/pkg/runner"
)

// serviceName is the process, as its own logs and its traces name it.
const serviceName = "finga"

// process is the one process the game runs in: what the modules add to it (their tasks, trace roots, listeners, drain steps and things to release) and what it runs them with.
type process struct {
	cfg       config.Config
	log       *slog.Logger // with the process's "service" already on it
	registry  *prometheus.Registry
	traces    trace.TracerProvider // mints every span's IDs and exports the sampled ones; close flushes it
	tasks     *module.Tasks
	roots     *module.Roots
	listeners []runner.Listener // the ones addListener adds, handed to the runner at run
	drains    []func(ctx context.Context)
	closers   []func()
}

// newProcess builds the process over cfg; add its modules, then run.
func newProcess(cfg config.Config, log *slog.Logger, registry *prometheus.Registry) (*process, error) {
	if cfg.Tracing.FlushTimeout <= 0 {
		return nil, errors.New("Tracing.FlushTimeout must be positive")
	}
	tasks, err := module.NewTasks(registry)
	if err != nil {
		return nil, err
	}
	p := &process{cfg: cfg, log: log, registry: registry, tasks: tasks, roots: &module.Roots{}}
	traces, err := tracing.New(
		context.Background(),
		cfg.Tracing,
		tracing.Options{Service: serviceName, Version: buildVersion, Root: p.roots.IsRoot, Logger: log},
	)
	if err != nil {
		return nil, err
	}
	p.traces = traces
	p.onClose(func() { // first in, so it runs last: the spans the rest end are flushed too
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Tracing.FlushTimeout)
		defer cancel()
		_ = traces.Shutdown(ctx)
	})
	return p, nil
}

// module is the process's part named name, whose facade calls are judged by rules; a module asks for it once.
func (p *process) module(name string, rules facade.Rules) (*module.Handle, error) {
	return module.New(
		name,
		module.Process{Logger: p.log, Registry: p.registry, Traces: p.traces, Tasks: p.tasks, Roots: p.roots},
		rules,
	)
}

// addListener adds a listener that serves handler over HTTP, as the server serves its players; run hands them to the runner.
func (p *process) addListener(name, addr string, handler http.Handler) {
	p.listeners = append(p.listeners, runner.Listener{Name: name, Addr: addr, Server: runner.HTTP(handler)})
}

// onDrain adds a step that runs once readiness drops, before the listeners stop.
func (p *process) onDrain(drain func(ctx context.Context)) { p.drains = append(p.drains, drain) }

// onClose adds something close releases (a pool, the tracer provider).
func (p *process) onClose(f func()) { p.closers = append(p.closers, f) }

// close releases what the process opened, last first.
func (p *process) close() {
	for _, closer := range slices.Backward(p.closers) {
		closer()
	}
}

// run serves until ctx ends, then shuts down gracefully.
func (p *process) run(ctx context.Context) error {
	return runner.New(
		runner.Options{
			Logger:        p.log,
			ShutdownGrace: p.cfg.ShutdownGrace,
			Drain:         p.drain,
			Restarts:      p.tasks.Restarts(),
			OpsAddr:       p.cfg.Ops.Addr,
			Metrics:       metrics.Handler(p.registry),
		},
		p.listeners,
		p.tasks.List(),
	).Run(ctx)
}

// drain runs the modules' steps, in the order they were added.
func (p *process) drain(ctx context.Context) {
	for _, d := range p.drains {
		d(ctx)
	}
}
