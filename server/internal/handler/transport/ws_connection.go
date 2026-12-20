package transport

import (
	"context"
	"errors"
	"time"

	"golang.org/x/time/rate"

	"finga/internal/application/online"
	"finga/internal/infra/push"
	"finga/pkg/panics"
	"finga/pkg/wsconn"
)

// Connection is one socket's side of the server and its session, and what wsconn calls with its messages and its end: Hello first, the rate limits, and two queues, each run in order on its own goroutine: commands, and actions, which a command waiting on a module never holds.
type Connection struct {
	server     *Server
	out        *push.Outbox
	session    *online.Connection
	helloTimer *time.Timer

	// Owned by the read loop.
	helloSeen bool
	limiters  map[string]*rate.Limiter

	// One goroutine runs queued commands in order, another the actions once Hello is answered; stop cancels ctx and waits for both.
	queue   chan func()
	actions chan func()
	ctx     context.Context
	cancel  context.CancelFunc
	drained chan struct{} // the command goroutine ended
	acted   chan struct{} // the action goroutine ended
	hello   chan struct{} // closed once Hello is answered, joined or not
	failed  bool          // set by Hello before hello closes, when it didn't join; read after it
}

// open starts a connection for s: its Hello deadline and its command goroutines.
func (h *Server) open(out *push.Outbox, s *online.Connection) *Connection {
	in := &Connection{
		server:   h,
		out:      out,
		session:  s,
		limiters: map[string]*rate.Limiter{},
		queue:    make(chan func(), h.opts.CommandQueue),
		actions:  make(chan func(), h.opts.CommandQueue),
		drained:  make(chan struct{}),
		acted:    make(chan struct{}),
		hello:    make(chan struct{}),
	}
	in.ctx, in.cancel = context.WithCancel(context.Background())
	in.helloTimer = time.AfterFunc(h.opts.HelloTimeout, func() {
		h.opts.Panics.Do(in.ctx, panics.FlowWS, func() { out.Close(wsconn.CloseKicked, "no hello") }, "conn", out.ID())
	})
	h.opts.Panics.Go(in.ctx, panics.FlowWS, in.commands, "conn", out.ID())
	h.opts.Panics.Go(in.ctx, panics.FlowWS, in.runActions, "conn", out.ID())
	return in
}

// stop ends the Hello deadline, cancels the connection's commands and actions and waits until none runs.
func (in *Connection) stop() {
	in.helloTimer.Stop()
	in.cancel()
	<-in.drained
	<-in.acted
}

// commands runs the queued commands in order until stop.
func (in *Connection) commands() {
	defer close(in.drained)
	in.run(in.queue)
}

// runActions runs the queued actions in order once Hello is answered, as they once queued behind it, until stop.
func (in *Connection) runActions() {
	defer close(in.acted)
	select {
	case <-in.ctx.Done():
		return
	case <-in.hello:
	}
	in.run(in.actions)
}

// run runs q's chains in order until stop; a panic outside a chain closes the socket, so the player reconnects.
func (in *Connection) run(q <-chan func()) {
	stopped := false
	defer func() {
		if !stopped {
			in.out.Close(wsconn.CloseInternal, "internal error")
		}
	}()
	for {
		select {
		case <-in.ctx.Done():
			stopped = true
			return
		case rest := <-q:
			if in.ctx.Err() != nil {
				stopped = true
				return
			}
			rest()
		}
	}
}

// allow takes a token from the connection's bucket for l's group, sized for the world's tick rate as the session knows it.
func (in *Connection) allow(l Limit, now time.Time) bool {
	r, burst := in.server.opts.Limits[l.group].at(in.session.TickRateHz())
	b, ok := in.limiters[l.group]
	switch {
	case !ok:
		b = rate.NewLimiter(r, burst)
		in.limiters[l.group] = b
	case b.Limit() != r:
		b.SetLimitAt(now, r)
		b.SetBurstAt(now, burst)
	}
	return b.AllowN(now, 1)
}

// Session is the application's session of the connection, which a handler passes to the use cases.
func (in *Connection) Session() *online.Connection { return in.session }

// Out is the connection's outbox, for the replies and the kicks a handler chooses.
func (in *Connection) Out() *push.Outbox { return in.out }

// HelloAnswered tells the actions waiting on the Hello that it is answered, and whether it joined; a Hello's handler calls it once, as it returns.
func (in *Connection) HelloAnswered(joined bool) {
	in.failed = !joined
	close(in.hello)
}

// OnMessage counts the message and hands it to the server's routes, on the read loop.
func (in *Connection) OnMessage(m wsconn.Message) {
	in.server.opts.Observer.MessageIn(m.Type)
	in.server.dispatch(in, m)
}

// OnClose stops the connection's commands before ending its session; a push that failed to encode is logged as a bug.
func (in *Connection) OnClose(err error) {
	h := in.server
	in.stop()
	if errors.Is(err, wsconn.ErrEncode) {
		h.opts.Logger.Error("a message could not be encoded", "conn", in.out.ID(), "err", err)
	}
	if ce, ok := errors.AsType[*wsconn.CloseError](err); ok && ce.Code == wsconn.CloseSlowConsumer {
		h.opts.Observer.SlowConsumer()
	}
	h.commands.Closed(in.session)
	h.opts.Logger.Info("ws closed", append([]any{"conn", in.out.ID()}, closeAttrs(err)...)...)
}
