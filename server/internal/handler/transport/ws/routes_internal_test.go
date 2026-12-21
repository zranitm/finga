package ws

import (
	"log/slog"
	"testing"

	"finga/internal/handler/transport"

	"go.opentelemetry.io/otel/trace/noop"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
)

// A message has one route: a second registration is an error at startup, not whichever ran last.
func TestASecondRouteForAMessageIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	route := func(r *Server) {
		r.Handle(
			"Input",
			func(*Context, *clientv1.Input) (*clientv1.Response, error) { return nil, nil },
			Route{Queue: Commands, Limit: LimitPing, Use: r.Default()},
		)
	}
	opts := ServerOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Observer: idleCommands{},
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}},
	}
	if _, err := NewServer(nil, opts, route); err != nil {
		t.Fatalf("one route for Input: %v", err)
	}
	if _, err := NewServer(nil, opts, route, route); err == nil {
		t.Fatal("two routes for Input were accepted")
	}
	if _, err := NewServer(nil, opts, func(r *Server) {
		r.Handle(
			"Ping",
			func(*Context, *clientv1.Ping) (*clientv1.Response, error) { return nil, nil },
			Route{Queue: Commands, Limit: LimitPing, Use: r.Default()},
		)
	}); err == nil {
		t.Fatal("a module's route for Ping, which the transport answers itself, was accepted")
	}
}

// Every limit group a route names has usable rates in ws.limits: a missing group, one with neither rate and one with a
// rate and no burst are refused at startup, not found out by the first message that group meets.
func TestAGroupWithoutUsableRatesIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	route := func(r *Server) {
		r.Handle(
			"Attack",
			func(*Context, *clientv1.Attack) (*clientv1.Response, error) { return nil, nil },
			Route{Queue: Actions, Limit: LimitAttack, Use: r.Default()})
	}
	ping := Rates{PerSecond: 1, Burst: 3}
	for name, limits := range map[string]map[string]Rates{
		"a group with no rates":       {"ping": ping},
		"neither rate":                {"ping": ping, "attack": {}},
		"a rate and no burst":         {"ping": ping, "attack": {PerSecond: 5}},
		"a burst and no rate":         {"ping": ping, "attack": {Burst: 5}},
		"a per-tick rate and a burst": {"ping": ping, "attack": {PerTick: 1, Burst: 5}},
	} {
		opts := ServerOptions{Logger: log, Traces: noop.NewTracerProvider(), Observer: idleCommands{}, Limits: limits}
		if _, err := NewServer(nil, opts, route); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	good := ServerOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Observer: idleCommands{},
		Limits: map[string]Rates{"ping": ping, "attack": {PerSecond: 10, Burst: 10}},
	}
	if _, err := NewServer(nil, good, route); err != nil {
		t.Errorf("usable rates were refused: %v", err)
	}
}

// A route says how it is run, and one that leaves out its queue or its limit is refused at startup: a message can't ship
// unlimited or outside a queue by leaving it out. Hello is the one message with no limit.
func TestARouteWithoutAQueueOrALimitIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	opts := ServerOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Observer: idleCommands{},
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}, "attack": {PerSecond: 10, Burst: 10}},
	}
	route := func(name string, p Route) Routes {
		return func(r *Server) {
			r.Handle(name, func(*Context, *clientv1.Attack) (*clientv1.Response, error) { return nil, nil }, p)
		}
	}
	pass := Stack{func(next Handler) Handler { return next }}
	for name, p := range map[string]Route{
		"no route":          {},
		"no queue":          {Limit: LimitAttack, Use: pass},
		"no limit":          {Queue: Commands, Use: pass},
		"no stack":          {Queue: Commands, Limit: LimitAttack},
		"a limit of no one": {Queue: Actions, Limit: Limit{group: "nobody"}, Use: pass},
	} {
		if _, err := NewServer(nil, opts, route("Attack", p)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, p := range map[string]Route{
		"a command": {Queue: Commands, Limit: LimitAttack, Use: pass},
		"an action": {Queue: Actions, Limit: LimitAttack, Use: pass},
	} {
		if _, err := NewServer(nil, opts, route("Attack", p)); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	if _, err := NewServer(nil, opts, route("Hello", Route{Queue: Commands, Use: pass})); err != nil {
		t.Errorf("Hello, which is not limited, was refused: %v", err)
	}
}

// A trace starts at a command's ws.<Type> span, and not at a REST route's or a query's.
func TestEntryPointIsTheCommands(t *testing.T) {
	for span, want := range map[string]bool{
		"ws.Hello":             true,
		"ws.InventoryMove":     true,
		"GET /api/characters":  false,
		"POST /api/auth/login": false,
		"GET /readyz":          false,
		"Attack":               false,
		"shop.buy":             false,
		"INSERT item":          false,
	} {
		if got := EntryPoint(span); got != want {
			t.Errorf("EntryPoint(%q) = %v, want %v", span, got, want)
		}
	}
}

// A command runs under its time limit; Hello does not, as its join waits for the world as long as its own timeout says.
func TestOnlyHelloRunsWithoutTheCommandsDeadline(t *testing.T) {
	deadlines := map[string]bool{}
	errs, err := transport.NewErrorTable()
	if err != nil {
		t.Fatal(err)
	}
	opts := ServerOptions{
		Logger: slog.New(slog.DiscardHandler), Traces: noop.NewTracerProvider(), Observer: idleCommands{},
		Errors: errs,
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}, "attack": {PerSecond: 10, Burst: 10}},
	}
	h, err := NewServer(nil, opts, func(r *Server) {
		r.Handle("Hello", func(c *Context, _ *clientv1.Hello) (*clientv1.Response, error) {
			_, deadlines["Hello"] = c.Ctx.Deadline()
			return nil, nil
		}, Route{Queue: Commands, Use: Stack{r.Measured, r.Traced}})
		r.Handle("Attack", func(c *Context, _ *clientv1.Attack) (*clientv1.Response, error) {
			_, deadlines["Attack"] = c.Ctx.Deadline()
			return nil, nil
		}, Route{Queue: Actions, Limit: LimitAttack, Use: r.Hot()})
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]any{"Hello": &clientv1.Hello{}, "Attack": &clientv1.Attack{}} {
		c := &Context{
			Session: &Connection{ctx: t.Context()},
			Message: wsconn.Message{Type: name, Data: data},
			Ctx:     t.Context(),
		}
		h.serve(c, h.routes[name])
	}
	if deadlines["Hello"] || !deadlines["Attack"] {
		t.Fatalf(
			"a deadline on Hello: %v, on Attack: %v; want none, and the command's",
			deadlines["Hello"],
			deadlines["Attack"],
		)
	}
}
