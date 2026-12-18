package module_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/metrics/promtest"
	"finga/pkg/runner"
	"finga/pkg/runner/runnertest"

	"go.opentelemetry.io/otel/trace/noop"
)

func process(t *testing.T) module.Process {
	t.Helper()
	reg := metrics.NewRegistry()
	tasks, err := module.NewTasks(reg)
	if err != nil {
		t.Fatal(err)
	}
	return module.Process{
		Logger:   runnertest.NewLog().Logger(),
		Registry: reg,
		Traces:   noop.NewTracerProvider(),
		Tasks:    tasks,
		Roots:    &module.Roots{},
	}
}

// A handle is given what it adds to and what it hands out, and nothing that leads back to what built it: no field of it is a process.
func TestAHandleHoldsNoProcess(t *testing.T) {
	for field := range reflect.TypeFor[module.Handle]().Fields() {
		if field.Type == reflect.TypeFor[module.Process]() || field.Type == reflect.TypeFor[*module.Process]() {
			t.Errorf("Handle.%s is the process", field.Name)
		}
	}
}

// Modules add to one list of tasks and one list of trace roots, which the process reads: what one module adds, another's span is judged by too.
func TestModulesShareTheTaskListAndTheTraceRoots(t *testing.T) {
	p := process(t)
	rules := facade.Rules{Internal: errors.New("internal")}
	a, err := module.New("a", p, rules)
	if err != nil {
		t.Fatal(err)
	}
	b, err := module.New("b", p, rules)
	if err != nil {
		t.Fatal(err)
	}
	a.TraceRoots(func(name string) bool { return name == "a.entry" })
	b.TraceRoots(func(name string) bool { return name == "b.entry" })
	for name, want := range map[string]bool{"a.entry": true, "b.entry": true, "other": false} {
		if got := p.Roots.IsRoot(name); got != want {
			t.Errorf("IsRoot(%q) = %v, want %v", name, got, want)
		}
	}
	a.Task("one", nil, runner.Vital)
	b.Task("two", nil, runner.Vital)
	if got := p.Tasks.List(); len(got) != 2 || got[0].Module != "a" || got[1].Module != "b" {
		t.Errorf("tasks %+v", got)
	}
}

// Each module's transactions are counted under its own name, in the families the modules share.
func TestEachModulesQueriesCountUnderItsName(t *testing.T) {
	reg := metrics.NewRegistry()
	p := process(t)
	p.Registry = reg
	rules := facade.Rules{Internal: errors.New("internal")}
	for _, name := range []string{"a", "b"} {
		m, err := module.New(name, p, rules)
		if err != nil {
			t.Fatal(err)
		}
		m.Queries().TxDone(context.Background(), time.Millisecond, 2)
		m.Queries().TxDone(context.Background(), time.Millisecond, 1)
	}
	for _, name := range []string{"a", "b"} {
		labels := []string{"module", name, "operation", "other"}
		if got := promtest.Sample(t, reg, "finga_db_tx_duration_seconds", labels...); got != 2 {
			t.Errorf("%s: %v transactions counted, want 2", name, got)
		}
		if got := promtest.Sample(t, reg, "finga_db_tx_retries_total", labels...); got != 1 {
			t.Errorf("%s: %v retries counted, want 1", name, got)
		}
	}
}
