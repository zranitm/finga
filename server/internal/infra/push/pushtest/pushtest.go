// Package pushtest builds outboxes over a socket that keeps what the players' tests look at: the Welcome sent, and how the connection first ended.
package pushtest

import (
	"log/slog"
	"sync"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/infra/push"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// Conn is an outbox over a socket nobody reads, which keeps the Welcome and the connection's first close.
type Conn struct {
	Out *push.Outbox

	mu      sync.Mutex
	welcome *clientv1.Welcome
	ends    chan model.EndReason
}

// New is a Conn; keepEnds keeps how the connection first ended, for Ended.
func New(keepEnds bool) *Conn {
	c := &Conn{}
	if keepEnds {
		c.ends = make(chan model.EndReason, 1)
	}
	c.Out = push.NewOutbox(c, c, slog.New(slog.DiscardHandler))
	return c
}

// Quiet is an outbox that keeps nothing.
func Quiet() *push.Outbox { return New(false).Out }

// ID names the socket.
func (c *Conn) ID() string { return "c-1" }

// MessageOut counts nothing.
func (c *Conn) MessageOut(string) {}

// WelcomeSent counts nothing.
func (c *Conn) WelcomeSent(string, int) {}

// Send keeps a Welcome, and sends nothing anywhere.
func (c *Conn) Send(m wsconn.Message) error {
	if w, ok := m.Data.(*clientv1.Welcome); ok {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.welcome = w
	}
	return nil
}

// Close keeps how the connection ended: the reason's name is what the session ended with.
func (c *Conn) Close(_ int, why string) {
	select {
	case c.ends <- model.EndReason(why):
	default:
	}
}

// Welcomed is the latest Welcome sent, or nil.
func (c *Conn) Welcomed() *clientv1.Welcome {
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
