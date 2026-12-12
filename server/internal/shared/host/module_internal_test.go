package host

import (
	"reflect"
	"testing"
)

// A module is handed what it adds to and what it hands out, and nothing that leads back to the process: no field of it
// is the host, or holds one.
func TestAModuleHoldsNoHost(t *testing.T) {
	for field := range reflect.TypeFor[Module]().Fields() {
		if reflect.TypeFor[*Host]() == field.Type || reflect.TypeFor[Host]() == field.Type {
			t.Errorf("Module.%s is the host", field.Name)
		}
		if field.Type.Kind() == reflect.Pointer && field.Type.Elem().Kind() == reflect.Struct {
			for inner := range field.Type.Elem().Fields() {
				if inner.Type == reflect.TypeFor[*Host]() {
					t.Errorf("Module.%s holds the host in %s", field.Name, inner.Name)
				}
			}
		}
	}
}

// Modules add to one list of tasks and one list of trace roots, which the host reads: what one module adds, another's
// span is judged by too.
func TestModulesShareTheTaskListAndTheTraceRoots(t *testing.T) {
	h := &Host{tasks: &taskList{}, roots: &traceRoots{}}
	a := &Module{name: "a", tasks: h.tasks, roots: h.roots}
	b := &Module{name: "b", tasks: h.tasks, roots: h.roots}
	a.TraceRoots(func(name string) bool { return name == "a.entry" })
	b.TraceRoots(func(name string) bool { return name == "b.entry" })
	for name, want := range map[string]bool{"a.entry": true, "b.entry": true, "other": false} {
		if got := h.roots.isRoot(name); got != want {
			t.Errorf("isRoot(%q) = %v, want %v", name, got, want)
		}
	}
	a.Task("one", nil, Vital)
	b.Task("two", nil, Vital)
	if len(h.tasks.tasks) != 2 || h.tasks.tasks[0].Module != "a" || h.tasks.tasks[1].Module != "b" {
		t.Errorf("tasks %+v", h.tasks.tasks)
	}
}
