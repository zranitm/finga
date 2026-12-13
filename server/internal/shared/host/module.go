package host

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/internal/shared/kernel"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
)

// Module is one module's part of the process: its logs, panics, tasks and transactions carry its name. What it holds
// is all it can reach of the process: no pointer to the host.
type Module struct {
	// Logger is the process's, with the module's name.
	Logger *slog.Logger
	// Panics records the module's recovered panics and counts them under its name.
	Panics *panics.Recorder

	name     string
	registry prometheus.Registerer
	traces   trace.TracerProvider
	tasks    *taskList
	roots    *traceRoots
	db       *database
}

// Module is the part of the process named name; a module asks for it once.
func (h *Host) Module(name string) (*Module, error) {
	count, err := metrics.NewPanicCounter(h.opts.Registry, name)
	if err != nil {
		return nil, err
	}
	log := h.opts.Logger.With("module", name)
	return &Module{
		Logger:   log,
		Panics:   panics.NewRecorder(log, count),
		name:     name,
		registry: h.opts.Registry,
		traces:   h.Traces,
		tasks:    h.tasks,
		roots:    h.roots,
		db:       h.db,
	}, nil
}

// Task adds a background job that runs until the process stops; kind says what its failure does.
func (m *Module) Task(name string, run func(ctx context.Context) error, kind Kind) {
	m.tasks.add(m.name, name, run, kind, m.Panics)
}

// callRules are what the facades' calls need of the game, which the wiring knows and the facade package doesn't: the reason of the rule an error breaks, and the error a panic becomes.
var callRules = facade.Rules{ReasonOf: kernel.ReasonOf, Internal: kernel.ErrInternal}

// Calls traces, counts and times the module's facade calls and recovers their panics; errors maps its model's errors to the kernel's.
func (m *Module) Calls() (*facade.Calls, error) {
	return facade.New(facade.Options{
		Module:   m.name,
		Traces:   m.traces,
		Registry: m.registry,
		Panics:   m.Panics,
		Rules:    callRules,
	})
}

// Registry is where the module registers its own metrics, served on /metrics with every other module's.
func (m *Module) Registry() prometheus.Registerer { return m.registry }

// Traces is the process's tracer provider, for the module's own spans beyond its calls.
func (m *Module) Traces() trace.TracerProvider { return m.traces }

// TraceRoots adds the module's entry points: a root span whose name roots reports starts a sampled trace.
func (m *Module) TraceRoots(roots func(name string) bool) { m.roots.add(roots) }

// Database is the process's pool, opened from Settings.Database at the first call and closed by Close, and the module's transaction metrics.
func (m *Module) Database(ctx context.Context) (*pgxpool.Pool, *dbxprom.Metrics, error) {
	return m.db.open(ctx, m.name)
}
