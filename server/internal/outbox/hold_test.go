package outbox_test

import (
	"fmt"
	"log/slog"
	"slices"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/players"
	"finga/internal/outbox"
	"finga/internal/wire"
	"finga/pkg/wsconn"
)

// held is an outbox over a socket, whose Welcome carries the token it is given.
func held() (*outbox.Outbox, *socket) {
	s := &socket{}
	welcomes := wire.NewWelcomes()
	welcomes.Fields(func(w model.Welcome, out *clientv1.Welcome) { out.Token = w.Token })
	return outbox.New(s, s, slog.New(slog.DiscardHandler), welcomes), s
}

// pong is a delivery's message, which tells apart the ones a test sends.
func pong(client int64) *clientv1.Pong { return &clientv1.Pong{ClientTime: client} }

// what is each message sent, as "Type tick".
func what(s *socket) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, m := range s.sent {
		out = append(out, fmt.Sprintf("%s %d", m.Type, m.Tick))
	}
	return out
}

// A delivery during a join waits for the join's Welcome, and goes out behind it in the order it came.
func TestDeliveriesHeldDuringAJoinGoOutBehindItsWelcome(t *testing.T) {
	o, s := held()
	o.Hold()
	o.DeliverWorld(model.Delivery{Tick: 1, Event: pong(1)})
	o.Deliver(model.Delivery{Event: pong(2)})
	if got := what(s); len(got) != 0 {
		t.Fatalf("sent %v while holding", got)
	}
	o.Release("town", model.Welcome{Token: "t"})
	if got, want := what(s), []string{"Welcome 0", "Pong 1", "Pong 0"}; !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	o.Deliver(model.Delivery{Event: pong(3)})
	if got := what(s); len(got) != 4 {
		t.Fatalf("a delivery after the release was held: %v", got)
	}
	if o.MapID() != "town" {
		t.Fatalf("map %q, want town", o.MapID())
	}
}

// A join that failed drops what it held.
func TestAbortDropsWhatTheJoinHeld(t *testing.T) {
	o, s := held()
	o.Hold()
	o.Deliver(model.Delivery{Event: pong(1)})
	o.Abort()
	o.Deliver(model.Delivery{Event: pong(2)})
	if got := what(s); !slices.Equal(got, []string{"Pong 0"}) {
		t.Fatalf("sent %v, want only the delivery after the abort", got)
	}
}

// A join holding more than it may ends the connection.
func TestTooManyHeldEndsTheConnection(t *testing.T) {
	o, s := held()
	o.Hold()
	for range 128 {
		o.Deliver(model.Delivery{Event: pong(1)})
	}
	s.mu.Lock()
	closed := s.code
	s.mu.Unlock()
	if closed != 0 {
		t.Fatalf("closed with %d at the limit", closed)
	}
	o.Deliver(model.Delivery{Event: pong(1)})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code != wsconn.CloseInternal || s.why != string(model.EndDeliveryBacklog) {
		t.Fatalf("closed %d %q, want an internal close for delivery_backlog", s.code, s.why)
	}
}

// After a rejoin the world's ticks start again, but the client's never go back: its first Snapshot is shifted past the last tick sent, and the rest with it.
func TestATickNeverGoesBackAcrossARejoin(t *testing.T) {
	o, s := held()
	o.Hold()
	o.DeliverWorld(model.Delivery{Tick: 5, Starts: true, MapID: "town", Event: pong(1)})
	o.Release("town", model.Welcome{})
	o.DeliverWorld(model.Delivery{Tick: 6, Event: pong(2)})
	o.Hold() // the world restarted: its ticks start from 1
	o.DeliverWorld(model.Delivery{Tick: 1, Starts: true, Event: pong(3)})
	o.Release("town", model.Welcome{})
	o.DeliverWorld(model.Delivery{Tick: 2, Event: pong(4)})
	var ticks []uint64
	s.mu.Lock()
	for _, m := range s.sent {
		if m.Type == "Pong" {
			ticks = append(ticks, m.Tick)
		}
	}
	s.mu.Unlock()
	if want := []uint64{5, 6, 7, 8}; !slices.Equal(ticks, want) {
		t.Fatalf("ticks %v, want %v", ticks, want)
	}
}
