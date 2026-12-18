package module_test

import (
	"errors"
	"reflect"
	"testing"

	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/metrics"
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
