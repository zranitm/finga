package host

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"finga/pkg/dbx"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
	"finga/pkg/runner"
)

// The host owns these three, and each module is given the one it adds to: a module reaches the process through them
// and no further.

// taskList is the background jobs every module adds, and the restarts they count.
type taskList struct {
	restarts *metrics.TaskRestarts
	tasks    []runner.Task
}

// add puts a job of module on the list; a restartable one starts its restart count at zero.
func (l *taskList) add(module, name string, run func(ctx context.Context) error, kind Kind, rec *panics.Recorder) {
	if kind == Restartable {
		l.restarts.Init(module, name)
	}
	l.tasks = append(l.tasks, runner.Task{Name: name, Module: module, Kind: kind, Run: run, Panics: rec})
}

// traceRoots is the entry points of every module: a root span named by one of them starts a sampled trace.
type traceRoots struct {
	roots []func(name string) bool
}

func (r *traceRoots) add(roots func(name string) bool) { r.roots = append(r.roots, roots) }

// isRoot reports whether a root span named name, one of a module's entry points, starts a sampled trace.
func (r *traceRoots) isRoot(name string) bool {
	for _, root := range r.roots {
		if root(name) {
			return true
		}
	}
	return false
}

// database is the process's pool, opened at the first call from its settings and closed with the host.
type database struct {
	settings dbx.Config
	registry prometheus.Registerer
	pool     *pgxpool.Pool
}

// close releases the pool, if a module opened it.
func (d *database) close() {
	if d.pool != nil {
		d.pool.Close()
	}
}

// open is the pool, and the transaction metrics of module.
func (d *database) open(ctx context.Context, module string) (*pgxpool.Pool, *dbxprom.Metrics, error) {
	observer, err := dbxprom.New(d.registry, module)
	if err != nil {
		return nil, nil, err
	}
	if d.pool == nil {
		pool, err := dbx.NewPool(ctx, d.settings)
		if err != nil {
			return nil, nil, err
		}
		d.pool = pool
	}
	return d.pool, observer, nil
}
