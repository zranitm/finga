package transport

import (
	"bytes"
	"finga/internal/wire"
	"log/slog"
	"strings"
	"sync"
	"testing"

	model "finga/internal/model/account"
	"finga/pkg/wsconn"
)

// A push has one encoder: a second registration is an error at startup, not whichever ran last.
func TestASecondEncoderForAPushIsRefused(t *testing.T) {
	e := NewEncoders(wire.NewWelcomes())
	if err := e.Encode(func(pushA) any { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := e.Encode(func(pushA) any { return nil }); err == nil {
		t.Fatal("a second encoder for pushA was accepted")
	}
	if err := e.Encode(func(pushB) any { return nil }); err != nil {
		t.Fatalf("an encoder for another push was refused: %v", err)
	}
}

// A server with no section of the Welcome could not answer a Hello, so it does not start.
func TestNoWelcomeSectionIsRefused(t *testing.T) {
	if err := NewEncoders(wire.NewWelcomes()).Complete(); err == nil {
		t.Fatal("encoders with no Welcome section were complete")
	}
}

// watched is a connection and an observer that keep what the outbox did.
type watched struct {
	mu        sync.Mutex
	sent      int
	unencoded []string
}

func (*watched) ID() string                  { return "c-1" }
func (*watched) Close(int, string)           {}
func (w *watched) Send(wsconn.Message) error { w.mu.Lock(); w.sent++; w.mu.Unlock(); return nil }
func (*watched) MessageIn(string)            {}
func (*watched) MessageOut(string)           {}
func (*watched) WelcomeSent(string, int)     {}
func (*watched) SlowConsumer()               {}
func (w *watched) Unencoded(pushType string) {
	w.mu.Lock()
	w.unencoded = append(w.unencoded, pushType)
	w.mu.Unlock()
}

// A push no handler registered an encoder for is a bug: nothing is sent for it, and it is counted and logged with its type, never dropped silently.
func TestAPushWithoutAnEncoderIsCountedAndLogged(t *testing.T) {
	w := &watched{}
	logs := &bytes.Buffer{}
	NewOutbox(
		w,
		w,
		slog.New(slog.NewJSONHandler(logs, nil)),
		NewEncoders(wire.NewWelcomes()),
	).Deliver(model.Delivery{Tick: 9, Event: unknownPush{}})
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.sent != 0 || len(w.unencoded) != 1 || w.unencoded[0] != "unknownPush" {
		t.Fatalf("sent %d, counted %v; want nothing sent and pushA counted once", w.sent, w.unencoded)
	}
	if got := logs.String(); !strings.Contains(got, `"level":"ERROR"`) ||
		!strings.Contains(got, `"push":"unknownPush"`) {
		t.Fatalf("logged %q, want an error naming the push's type", got)
	}
}

// Two kinds of push no handler knows.
type (
	pushA       struct{}
	pushB       struct{}
	unknownPush struct{}
)

// A delivery with no event is no push either: it is counted and logged as nil, and never panics the outbox.
func TestADeliveryWithNoEventIsCountedAndLogged(t *testing.T) {
	w := &watched{}
	NewOutbox(w, w, slog.New(slog.DiscardHandler), NewEncoders(wire.NewWelcomes())).Deliver(model.Delivery{Tick: 9})
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.sent != 0 || len(w.unencoded) != 1 || w.unencoded[0] != "nil" {
		t.Fatalf("sent %d, counted %v; want nothing sent and nil counted once", w.sent, w.unencoded)
	}
}
