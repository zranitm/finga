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
		r.Handle("Input", func(*Context, *clientv1.Input) (any, error) { return nil, nil }, Direct(LimitPing))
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
		r.Handle("Ping", func(*Context, *clientv1.Ping) (any, error) { return nil, nil }, Direct(LimitPing))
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
			Command(LimitAttack, Logs, Unsampled))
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

// A route's policy says how it is run, and one that says nothing is refused at startup: a message can't ship unlimited,
// unanswered or outside a lane by leaving it out.
func TestARouteWithoutAUsablePolicyIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	opts := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(), Commands: idleCommands{},
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}, "attack": {PerSecond: 10, Burst: 10}},
	}
	route := func(p Policy) Routes {
		return func(r *Receiver) {
			r.Handle("Attack", func(*Context, *clientv1.Attack) (any, error) { return nil, nil }, p)
		}
	}
	for name, p := range map[string]Policy{
		"no policy":                {},
		"a command with no limit":  Command(Limit{}, Responds, Sampled),
		"an action with no answer": Action(LimitAttack, 0, Sampled),
		"a command with no answer": Command(LimitAttack, 0, Unsampled),
		"a direct with no limit":   Direct(Limit{}),
	} {
		if _, err := NewReceiver(nil, opts, route(p)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, p := range map[string]Policy{
		"a command":  Command(LimitAttack, Responds, Sampled),
		"an action":  Action(LimitAttack, RespondsOnError, Unsampled),
		"a logged":   Command(LimitAttack, Logs, Unsampled),
		"an opening": Opening(Sampled),
		"a direct":   Direct(LimitPing),
	} {
		if _, err := NewReceiver(nil, opts, route(p)); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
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
		r.Handle("Attack", noop1, Command(LimitAttack, Responds, Sampled))
		r.Handle("Input", noop2, Command(LimitAttack, Logs, Unsampled))
	})
	if err != nil {
		t.Fatal(err)
	}
	if !entries.Point("ws.Attack") || entries.Point("ws.Input") || entries.Point("Attack") ||
		entries.Point("ws.Hello") {
		t.Error("the entry points are not the sampled routes")
	}
}
