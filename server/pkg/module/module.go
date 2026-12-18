// Package module is a module's part of the process it runs in: its logs, panics, metrics, background tasks, call tracing and traces. A handle holds all a module can reach of the process, and no pointer to what built it.
package module

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
	"finga/pkg/runner"
)

// Process is what a handle takes of the process: its logger, metrics registry and tracer provider, and the lists every module adds its tasks and trace roots to.
type Process struct {
	Logger   *slog.Logger
	Registry prometheus.Registerer
	Traces   trace.TracerProvider
	Tasks    *Tasks
	Roots    *Roots
}

// Handle is one module's part of the process: its logs, panics, tasks and transactions carry its name.
type Handle struct {
	// Logger is the process's, with the module's name.
	Logger *slog.Logger
	// Panics records the module's recovered panics and counts them under its name.
	Panics *panics.Recorder
	// Calls traces, counts and times the module's facade calls and recovers their panics.
	Calls *facade.Calls

	name     string
	queries  *dbxprom.Metrics
	registry prometheus.Registerer
	traces   trace.TracerProvider
	tasks    *Tasks
	roots    *Roots
}

// New is the part of the process p named name, whose calls are judged by rules; a module asks for it once.
func New(name string, p Process, rules facade.Rules) (*Handle, error) {
	count, err := metrics.NewPanicCounter(p.Registry, name)
	if err != nil {
		return nil, err
	}
	log := p.Logger.With("module", name)
	rec := panics.NewRecorder(log, count)
	calls, err := facade.New(
		facade.Options{Module: name, Traces: p.Traces, Registry: p.Registry, Panics: rec, Rules: rules},
	)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(p.Registry, name)
	if err != nil {
		return nil, err
	}
	return &Handle{
		Logger:   log,
		Panics:   rec,
		Calls:    calls,
		name:     name,
		queries:  queries,
		registry: p.Registry,
		traces:   p.Traces,
		tasks:    p.Tasks,
		roots:    p.Roots,
	}, nil
}

// Task adds a background job that runs until the process stops; kind says what its failure does.
func (h *Handle) Task(name string, run func(ctx context.Context) error, kind runner.Kind) {
	h.tasks.add(h.name, name, run, kind, h.Panics)
}

// Queries observes the module's database transactions, under its name.
func (h *Handle) Queries() *dbxprom.Metrics { return h.queries }

// Registry is where the module registers its own metrics, served on /metrics with every other module's.
func (h *Handle) Registry() prometheus.Registerer { return h.registry }

// Traces is the process's tracer provider, for the module's own spans beyond its calls.
func (h *Handle) Traces() trace.TracerProvider { return h.traces }

// TraceRoots adds the module's entry points: a root span whose name roots reports starts a sampled trace.
func (h *Handle) TraceRoots(roots func(name string) bool) { h.roots.add(roots) }

// Tasks is the background jobs every module adds, and the restarts they count.
type Tasks struct {
	restarts *metrics.TaskRestarts
	list     []runner.Task
}

// NewTasks is an empty list, whose restart counts register on reg.
func NewTasks(reg prometheus.Registerer) (*Tasks, error) {
	restarts, err := metrics.NewTaskRestarts(reg)
	if err != nil {
		return nil, err
	}
	return &Tasks{restarts: restarts}, nil
}

// List is the jobs the modules added, in the order they were added.
func (t *Tasks) List() []runner.Task { return t.list }

// Restarts counts the restarts of the restartable ones.
func (t *Tasks) Restarts() *metrics.TaskRestarts { return t.restarts }

// add puts a job of module on the list; a restartable one starts its restart count at zero.
func (t *Tasks) add(module, name string, run func(ctx context.Context) error, kind runner.Kind, rec *panics.Recorder) {
	if kind == runner.Restartable {
		t.restarts.Init(module, name)
	}
	t.list = append(t.list, runner.Task{Name: name, Module: module, Kind: kind, Run: run, Panics: rec})
}

// Roots is the entry points of every module: a root span named by one of them starts a sampled trace.
type Roots struct {
	roots []func(name string) bool
}

func (r *Roots) add(roots func(name string) bool) { r.roots = append(r.roots, roots) }

// IsRoot reports whether a root span named name, one of a module's entry points, starts a sampled trace.
func (r *Roots) IsRoot(name string) bool {
	for _, root := range r.roots {
		if root(name) {
			return true
		}
	}
	return false
}
