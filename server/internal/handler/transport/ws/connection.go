package ws

import (
	"context"
	"errors"
	"time"

	"finga/internal/handler/transport"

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
	conn := &Connection{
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
	conn.ctx, conn.cancel = context.WithCancel(context.Background())
	conn.helloTimer = time.AfterFunc(h.opts.HelloTimeout, func() {
		h.opts.Panics.Do(
			conn.ctx,
			panics.FlowWS,
			func() { out.Close(wsconn.CloseKicked, "no hello") },
			"conn",
			out.ID(),
		)
	})
	h.opts.Panics.Go(conn.ctx, panics.FlowWS, conn.commands, "conn", out.ID())
	h.opts.Panics.Go(conn.ctx, panics.FlowWS, conn.runActions, "conn", out.ID())
	return conn
}

// stop ends the Hello deadline, cancels the connection's commands and actions and waits until none runs.
func (conn *Connection) stop() {
	conn.helloTimer.Stop()
	conn.cancel()
	<-conn.drained
	<-conn.acted
}

// commands runs the queued commands in order until stop.
func (conn *Connection) commands() {
	defer close(conn.drained)
	conn.run(conn.queue)
}

// runActions runs the queued actions in order once Hello is answered, as they once queued behind it, until stop.
func (conn *Connection) runActions() {
	defer close(conn.acted)
	select {
	case <-conn.ctx.Done():
		return
	case <-conn.hello:
	}
	conn.run(conn.actions)
}

// run runs q's chains in order until stop; a panic outside a chain closes the socket, so the player reconnects.
func (conn *Connection) run(q <-chan func()) {
	stopped := false
	defer func() {
		if !stopped {
			conn.out.Close(wsconn.CloseInternal, "internal error")
		}
	}()
	for {
		select {
		case <-conn.ctx.Done():
			stopped = true
			return
		case job := <-q:
			if conn.ctx.Err() != nil {
				stopped = true
				return
			}
			job()
		}
	}
}

// enqueue puts run on the queue q names, for that queue's goroutine to run in its turn, and a full queue refuses with rate_limited.
func (conn *Connection) enqueue(c *Context, q Queue, run func(*Context)) {
	jobs := conn.queue
	if q == Actions {
		jobs = conn.actions
	}
	select {
	case jobs <- func() {
		defer conn.server.recovered(c)
		run(c)
	}:
	default:
		replyError(c, transport.RateLimited)
	}
}

// allow charges the message type's bucket, sized for the world's tick rate as the session knows it; over the limit, the message is refused, as any failure is: with an answer if it has a request ID.
func (conn *Connection) allow(c *Context, l Limit) bool {
	now := time.Now()
	r, burst := conn.server.opts.Limits[l.group].at(conn.session.TickRateHz())
	b, ok := conn.limiters[l.group]
	switch {
	case !ok:
		b = rate.NewLimiter(r, burst)
		conn.limiters[l.group] = b
	case b.Limit() != r:
		b.SetLimitAt(now, r)
		b.SetBurstAt(now, burst)
	}
	if b.AllowN(now, 1) {
		return true
	}
	replyError(c, transport.RateLimited)
	return false
}

// Session is the application's session of the connection, which a handler passes to the use cases.
func (conn *Connection) Session() *online.Connection { return conn.session }

// Out is the connection's outbox, for the replies and the kicks a handler chooses.
func (conn *Connection) Out() *push.Outbox { return conn.out }

// HelloAnswered tells the actions waiting on the Hello that it is answered, and whether it joined; a Hello's handler calls it once, as it returns.
func (conn *Connection) HelloAnswered(joined bool) {
	conn.failed = !joined
	close(conn.hello)
}

// OnMessage counts the message and hands it to the server's routes, on the read loop.
func (conn *Connection) OnMessage(m wsconn.Message) {
	conn.server.opts.Observer.MessageIn(m.Type)
	conn.dispatch(m)
}

// dispatch is the read loop's part of a message, in the order it runs: Hello first and only first, Ping answered here,
// the route looked up, its limit charged, and the rest of the message queued for its turn.
func (conn *Connection) dispatch(m wsconn.Message) {
	h := conn.server
	c := &Context{Session: conn, Message: m, Ctx: conn.ctx}
	defer h.recovered(c)
	switch {
	case !conn.helloSeen && m.Type != helloType:
		conn.out.Close(wsconn.CloseKicked, "hello expected")
		return
	case !conn.helloSeen:
		conn.helloSeen = true
		conn.helloTimer.Stop()
	case m.Type == helloType:
		conn.out.Close(wsconn.CloseKicked, "hello twice")
		return
	}
	if m.Type == pingType {
		conn.ping(c)
		return
	}
	rt, ok := h.routes[m.Type]
	if !ok {
		conn.enqueue(c, Commands, h.refuse) // behind the commands queued before it
		return
	}
	if rt.Limit != (Limit{}) && !conn.allow(c, rt.Limit) {
		return
	}
	conn.enqueue(c, rt.Queue, func(c *Context) { h.serve(c, rt) })
}

// OnClose stops the connection's commands before ending its session; a push that failed to encode is logged as a bug.
func (conn *Connection) OnClose(err error) {
	h := conn.server
	conn.stop()
	if errors.Is(err, wsconn.ErrEncode) {
		h.opts.Logger.Error("a message could not be encoded", "conn", conn.out.ID(), "err", err)
	}
	if ce, ok := errors.AsType[*wsconn.CloseError](err); ok && ce.Code == wsconn.CloseSlowConsumer {
		h.opts.Observer.SlowConsumer()
	}
	h.sessions.Close(conn.session)
	h.opts.Logger.Info("ws closed", append([]any{"conn", conn.out.ID()}, closeAttrs(err)...)...)
}
