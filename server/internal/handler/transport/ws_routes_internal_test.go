package transport

import (
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/trace/noop"

	clientv1 "finga/api/gen/client/v1"
)

// A message has one route: a second registration is an error at startup, not whichever ran last.
func TestASecondRouteForAMessageIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	route := func(r *Receiver) {
		r.Handle(
			"Input",
			func(*Context, *clientv1.Input) (any, error) { return nil, nil },
			Route{Queue: Commands, Limit: LimitPing},
		)
	}
	opts := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Commands: idleCommands{},
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}},
	}
	if _, err := NewReceiver(nil, opts, route); err != nil {
		t.Fatalf("one route for Input: %v", err)
	}
	if _, err := NewReceiver(nil, opts, route, route); err == nil {
		t.Fatal("two routes for Input were accepted")
	}
	if _, err := NewReceiver(nil, opts, func(r *Receiver) {
		r.Handle(
			"Ping",
			func(*Context, *clientv1.Ping) (any, error) { return nil, nil },
			Route{Queue: Commands, Limit: LimitPing},
		)
	}); err == nil {
		t.Fatal("a module's route for Ping, which the transport answers itself, was accepted")
	}
}

// Every limit group a route names has usable rates in ws.limits: a missing group, one with neither rate and one with a
// rate and no burst are refused at startup, not found out by the first message that group meets.
func TestAGroupWithoutUsableRatesIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	route := func(r *Receiver) {
		r.Handle(
			"Attack",
			func(*Context, *clientv1.Attack) (any, error) { return nil, nil },
			Route{Queue: Actions, Limit: LimitAttack})
	}
	ping := Rates{PerSecond: 1, Burst: 3}
	for name, limits := range map[string]map[string]Rates{
		"a group with no rates":       {"ping": ping},
		"neither rate":                {"ping": ping, "attack": {}},
		"a rate and no burst":         {"ping": ping, "attack": {PerSecond: 5}},
		"a burst and no rate":         {"ping": ping, "attack": {Burst: 5}},
		"a per-tick rate and a burst": {"ping": ping, "attack": {PerTick: 1, Burst: 5}},
	} {
		opts := ReceiveOptions{Logger: log, Traces: noop.NewTracerProvider(), Commands: idleCommands{}, Limits: limits}
		if _, err := NewReceiver(nil, opts, route); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	good := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Commands: idleCommands{},
		Limits: map[string]Rates{"ping": ping, "attack": {PerSecond: 10, Burst: 10}},
	}
	if _, err := NewReceiver(nil, good, route); err != nil {
		t.Errorf("usable rates were refused: %v", err)
	}
}

// A route says how it is run, and one that leaves out its queue or its limit is refused at startup: a message can't ship
// unlimited or outside a queue by leaving it out. Hello is the one message with no limit.
func TestARouteWithoutAQueueOrALimitIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	opts := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Commands: idleCommands{},
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}, "attack": {PerSecond: 10, Burst: 10}},
	}
	route := func(name string, p Route) Routes {
		return func(r *Receiver) {
			r.Handle(name, func(*Context, *clientv1.Attack) (any, error) { return nil, nil }, p)
		}
	}
	for name, p := range map[string]Route{
		"no route":          {},
		"no queue":          {Limit: LimitAttack},
		"no limit":          {Queue: Commands},
		"a limit of no one": {Queue: Actions, Limit: Limit{group: "nobody"}},
	} {
		if _, err := NewReceiver(nil, opts, route("Attack", p)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, p := range map[string]Route{
		"a command": {Queue: Commands, Limit: LimitAttack, Traces: true},
		"an action": {Queue: Actions, Limit: LimitAttack},
	} {
		if _, err := NewReceiver(nil, opts, route("Attack", p)); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	if _, err := NewReceiver(nil, opts, route("Hello", Route{Queue: Commands})); err != nil {
		t.Errorf("Hello, which is not limited, was refused: %v", err)
	}
}

// The commands whose traces are kept are the routes that say so, and no others.
func TestTheSampledRoutesAreTheEntryPoints(t *testing.T) {
	entries := NewEntries()
	opts := ReceiveOptions{
		Logger:  slog.New(slog.DiscardHandler),
		Traces:  noop.NewTracerProvider(),
		Limits:  map[string]Rates{"ping": {PerSecond: 1, Burst: 3}, "attack": {PerSecond: 10, Burst: 10}},
		Entries: entries,
	}
	noop1 := func(*Context, *clientv1.Attack) (any, error) { return nil, nil }
	noop2 := func(*Context, *clientv1.Input) (any, error) { return nil, nil }
	_, err := NewReceiver(nil, opts, func(r *Receiver) {
		r.Handle("Attack", noop1, Route{Queue: Commands, Limit: LimitAttack, Traces: true})
		r.Handle("Input", noop2, Route{Queue: Commands, Limit: LimitAttack})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !entries.Point("ws.Attack") || entries.Point("ws.Input") || entries.Point("Attack") ||
		entries.Point("ws.Hello") {
		t.Error("the entry points are not the sampled routes")
	}
}
