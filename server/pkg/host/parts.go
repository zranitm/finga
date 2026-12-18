package host

import (
	"context"

	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
	"finga/pkg/runner"
)

// The host owns these two, and each module is given the one it adds to: a module reaches the process through them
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
