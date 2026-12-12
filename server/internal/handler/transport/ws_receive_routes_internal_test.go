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
		Handle(r, "Input", func(*Context, *clientv1.Input) (any, error) { return nil, nil })
	}
	opts := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(),
		Limits: map[string]Rates{"ping": {PerSecond: 1, Burst: 3}},
	}
	if _, err := NewReceiver(nil, opts, route); err != nil {
		t.Fatalf("one route for Input: %v", err)
	}
	if _, err := NewReceiver(nil, opts, route, route); err == nil {
		t.Fatal("two routes for Input were accepted")
	}
	if _, err := NewReceiver(nil, opts, func(r *Receiver) {
		Handle(r, "Ping", func(*Context, *clientv1.Ping) (any, error) { return nil, nil })
	}); err == nil {
		t.Fatal("a module's route for Ping, which the transport answers itself, was accepted")
	}
}

// Every limit group a route names has usable rates in ws.limits: a missing group, one with neither rate and one with a
// rate and no burst are refused at startup, not found out by the first message that group meets.
func TestAGroupWithoutUsableRatesIsRefused(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	route := func(r *Receiver) {
		Handle(
			r,
			"Attack",
			func(*Context, *clientv1.Attack) (any, error) { return nil, nil },
			r.Command(LimitAttack)...)
	}
	ping := Rates{PerSecond: 1, Burst: 3}
	for name, limits := range map[string]map[string]Rates{
		"a group with no rates":       {"ping": ping},
		"neither rate":                {"ping": ping, "attack": {}},
		"a rate and no burst":         {"ping": ping, "attack": {PerSecond: 5}},
		"a burst and no rate":         {"ping": ping, "attack": {Burst: 5}},
		"a per-tick rate and a burst": {"ping": ping, "attack": {PerTick: 1, Burst: 5}},
	} {
		opts := ReceiveOptions{Logger: log, Traces: noop.NewTracerProvider(), Limits: limits}
		if _, err := NewReceiver(nil, opts, route); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	good := ReceiveOptions{
		Logger: log,
		Traces: noop.NewTracerProvider(),
		Limits: map[string]Rates{"ping": ping, "attack": {PerSecond: 10, Burst: 10}},
	}
	if _, err := NewReceiver(nil, good, route); err != nil {
		t.Errorf("usable rates were refused: %v", err)
	}
}
