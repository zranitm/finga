package transport_test

import (
	"testing"

	"finga/internal/handler/transport"
	"finga/internal/wire"
)

// A handler with only some of its two parts mounts only those, and the order handlers are listed in is the order of
// their routes.
func TestHandlersMountWhatEachHasInOrder(t *testing.T) {
	t.Parallel()
	var order []string
	ws := func(name string) transport.Routes { return func(*transport.Receiver) { order = append(order, name) } }
	rest := func(name string) func(transport.REST) { return func(transport.REST) { order = append(order, name) } }
	hs := transport.Handlers{
		{WS: ws("a-ws"), REST: rest("a-rest")},
		{},
		{REST: rest("b-rest")},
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

// A server whose Hello could not be answered, for want of a section of the Welcome, does not start.
func TestAServerWithNoWelcomeSectionDoesNotStart(t *testing.T) {
	t.Parallel()
	if _, err := transport.NewServer(nil, transport.ServerOptions{}, wire.NewWelcomes()); err == nil {
		t.Fatal("a server with no section of the Welcome was built")
	}
}
