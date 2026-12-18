package transport_test

import (
	"errors"
	"testing"

	"finga/internal/handler/transport"
	"finga/internal/wire"
)

// A handler with only some of its three parts mounts only those, and the order handlers are listed in is the order of
// their routes; every encoder's failure is reported, not just the first.
func TestHandlersMountWhatEachHasInOrder(t *testing.T) {
	t.Parallel()
	var order []string
	ws := func(name string) transport.Routes { return func(*transport.Receiver) { order = append(order, name) } }
	rest := func(name string) func(transport.REST) { return func(transport.REST) { order = append(order, name) } }
	failA, failB := errors.New("a"), errors.New("b")
	hs := transport.Handlers{
		{WS: ws("a-ws"), REST: rest("a-rest")},
		{},
		{Encoders: func(*transport.Encoders) error { return failA }},
		{REST: rest("b-rest"), Encoders: func(*transport.Encoders) error { return failB }},
		{WS: ws("b-ws")},
	}
	routes, restRoutes := hs.Routes(), hs.REST()
	if len(routes) != 2 || len(restRoutes) != 2 {
		t.Fatalf("got %d client routes and %d REST routes, want 2 and 2", len(routes), len(restRoutes))
	}
	for _, r := range routes {
		r(nil)
	}
	for _, r := range restRoutes {
		r(transport.REST{})
	}
	if want := []string{"a-ws", "b-ws", "a-rest", "b-rest"}; !equal(order, want) {
		t.Errorf("mounted %v, want %v", order, want)
	}
	if _, err := hs.NewEncoders(wire.NewWelcomes()); !errors.Is(err, failA) || !errors.Is(err, failB) {
		t.Errorf("encoder error = %v, want both failures", err)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
