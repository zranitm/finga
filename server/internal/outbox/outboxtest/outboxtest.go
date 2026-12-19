// Package outboxtest builds outboxes over a socket that keeps what the players' tests look at: the Welcome as its sections were given it, and how the connection first ended.
package outboxtest

import (
	"log/slog"
	"sync"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/players"
	"finga/internal/outbox"
	"finga/internal/wire"
	"finga/pkg/wsconn"
)

// Conn is an outbox over a socket nobody reads, which keeps the Welcome and the connection's first close.
type Conn struct {
	Out *outbox.Outbox

	mu      sync.Mutex
	welcome *model.Welcome
	ends    chan model.EndReason
}

// New is a Conn; keepEnds keeps how the connection first ended, for Ended.
func New(keepEnds bool) *Conn {
	c := &Conn{}
	if keepEnds {
		c.ends = make(chan model.EndReason, 1)
	}
	welcomes := wire.NewWelcomes()
	welcomes.Fields(func(w model.Welcome, _ *clientv1.Welcome) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.welcome = &w
	})
	c.Out = outbox.New(c, c, slog.New(slog.DiscardHandler), welcomes)
	return c
}

// Quiet is an outbox that keeps nothing.
func Quiet() *outbox.Outbox { return New(false).Out }

// ID names the socket.
func (c *Conn) ID() string { return "c-1" }

// MessageOut counts nothing.
func (c *Conn) MessageOut(string) {}

// WelcomeSent counts nothing.
func (c *Conn) WelcomeSent(string, int) {}

// Send sends nothing anywhere.
func (c *Conn) Send(wsconn.Message) error { return nil }

// Close keeps how the connection ended: the reason's name is what the session ended with.
func (c *Conn) Close(_ int, why string) {
	select {
	case c.ends <- model.EndReason(why):
	default:
	}
}

// Welcomed is the latest Welcome the sections were given, or nil.
func (c *Conn) Welcomed() *model.Welcome {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.welcome
}

// Forget drops the Welcome kept, so the next one shows.
func (c *Conn) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.welcome = nil
}

// EndedAlready is how the connection first ended and whether it has, without waiting.
func (c *Conn) EndedAlready() (model.EndReason, bool) {
	select {
	case r := <-c.ends:
		return r, true
	default:
		return "", false
	}
}

// Ended is how the connection first ended, waiting for it up to five seconds.
func (c *Conn) Ended(t *testing.T) model.EndReason {
	t.Helper()
	select {
	case r := <-c.ends:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the session never ended")
		return ""
	}
}
