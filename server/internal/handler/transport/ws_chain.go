package transport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/model/kernel"
	"finga/pkg/observability/operation"
	"finga/pkg/panics"
	"finga/pkg/transient"
	"finga/pkg/wsconn"
)

// Dispatch is the read loop's part of a message, in the order it runs: Hello first and only first, Ping answered here,
// the route looked up, its limit charged, and the rest of the message queued for its turn.
func (h *Receiver) Dispatch(in *Inbox, m wsconn.Message) {
	c := &Context{Session: in, Message: m, Ctx: context.Background()}
	defer h.recovered(c)
	switch {
	case !in.helloSeen && m.Type != helloType:
		in.out.Close(wsconn.CloseKicked, "hello expected")
		return
	case !in.helloSeen:
		in.helloSeen = true
		in.helloTimer.Stop()
	case m.Type == helloType:
		in.out.Close(wsconn.CloseKicked, "hello twice")
		return
	}
	if m.Type == pingType {
		h.ping(c)
		return
	}
	rt, ok := h.routes[m.Type]
	if !ok {
		h.enqueue(c, in.queue, h.refuse) // behind the commands queued before it
		return
	}
	if rt.Limit != (Limit{}) && !h.allowed(c, rt.Limit) {
		return
	}
	queue := in.queue
	if rt.Queue == Actions {
		queue = in.actions
	}
	h.enqueue(c, queue, func(c *Context) { h.serve(c, rt) })
}

// allowed charges the message type's bucket; over the limit, the message is refused, as any failure is: with an answer if it has a request ID.
func (h *Receiver) allowed(c *Context, l Limit) bool {
	if c.Session.allow(l, time.Now()) {
		return true
	}
	replyError(c, RateLimited)
	return false
}

// needRates fails the build if ws.limits has no usable rates for l's group, once for the group.
func (h *Receiver) needRates(l Limit) {
	if h.rated[l.group] {
		return
	}
	h.rated[l.group] = true
	if r, ok := h.opts.Limits[l.group]; !ok || !r.valid() {
		h.errs = append(
			h.errs,
			fmt.Errorf("transport: ws.limits has no usable rates for the group %s: %+v", l.group, r),
		)
	}
}

// enqueue puts run on q, for the goroutine of that queue to run under the connection's context; a full q refuses with rate_limited.
func (h *Receiver) enqueue(c *Context, q chan<- func(), run func(*Context)) {
	select {
	case q <- func() {
		c.Ctx = c.Session.ctx
		defer h.recovered(c)
		run(c)
	}:
	default:
		replyError(c, RateLimited)
	}
}

// serve is the rest of a queued message, in the order it runs: measured, traced, dropped if the Hello failed, given the
// command's time (all but Hello, whose join has its own), then the handler and its answer.
func (h *Receiver) serve(c *Context, rt route) {
	h.measured(c, func() error {
		return h.traced(c, func() error {
			if c.Session.failed {
				return nil
			}
			if c.Message.Type == helloType { // no deadline of ours: its join waits as long as the join timeout says
				return h.handle(c, rt)
			}
			ctx, cancel := context.WithTimeout(c.Ctx, commandTimeout)
			defer cancel()
			c.Ctx = ctx
			return h.handle(c, rt)
		})
	})
}

// handle calls the handler and then answers, exactly when the message has a request ID: a Response with ok, or the
// handler's own Response with its data, or the failure's code; without one nothing is answered and a failure is logged.
// It returns the handler's error for the steps around it.
func (h *Receiver) handle(c *Context, rt route) error {
	result, err := rt.call(c)
	id := c.Message.ReqID
	switch {
	case err != nil && id == "":
		h.logUnanswered(c, err)
	case err != nil:
		c.Session.out.Reply(id, RefusalResponse(h.publicError(c, err)))
	case id == "":
	default:
		if r, ok := result.(*clientv1.Response); ok { // a command whose answer is more than ok, as a TakeLoot's
			c.Session.out.Reply(id, r)
			break
		}
		c.Session.out.Reply(id, &clientv1.Response{Ok: true})
		if push, ok := result.(proto.Message); ok { // what the command's own change tells, after its ok
			c.Session.out.Reply("", push)
		}
	}
	return err
}

// measured names the command on the context the rest runs under, and counts and times it by the code it ends with.
func (h *Receiver) measured(c *Context, next func() error) {
	start := time.Now()
	c.Ctx = operation.With(c.Ctx, c.Message.Type)
	code := Internal.Name // until next returns: a panic ends it
	defer func() { h.opts.Commands.Command(c.Message.Type, code, time.Since(start)) }()
	code = codeOf(h.opts.Errors, next())
}

// traced runs next in a trace of the command's own, which Entries decides to keep; the span is a server's, as the request a player sent.
func (h *Receiver) traced(c *Context, next func() error) error {
	ctx, span := h.tracer.Start(
		c.Ctx,
		spanPrefix+c.Message.Type,
		trace.WithNewRoot(),
		trace.WithSpanKind(trace.SpanKindServer),
	)
	c.Ctx = ctx
	panicked := true // until next returns: the panic is then logged under this trace's ID
	var err error
	defer func() {
		if span.IsRecording() {
			annotate(span, c, panicked, err)
		}
		span.End()
	}()
	err = next()
	panicked = false
	return err
}

func annotate(span trace.Span, c *Context, panicked bool, err error) {
	span.SetAttributes(attribute.String("conn", c.Session.out.ID()))
	if id := c.Session.session.Character(); !id.IsZero() {
		span.SetAttributes(attribute.String("character_id", id.String()))
	}
	switch {
	case panicked:
		span.SetStatus(codes.Error, "panic")
	case err != nil:
		span.SetStatus(codes.Error, err.Error())
	}
}

// refuse answers a message nothing routes, unless its Hello failed.
func (h *Receiver) refuse(c *Context) {
	if c.Session.failed {
		return
	}
	replyError(c, NotImplemented)
}

// logUnanswered logs an unexpected failure of a message that carries no request ID, sampled, as inputs come 20 a second.
func (h *Receiver) logUnanswered(c *Context, err error) {
	restarting := errors.Is(err, transient.ErrUnavailable) || errors.Is(err, kernel.ErrNotSubscribed)
	if IsInternal(h.opts.Errors.PublicOf(err)) && !restarting && !closing(c) {
		h.failures.Do(func() { h.logFailure(c, err) })
	}
}

// closing reports whether the connection is closing, which cancels its commands: their failures are no fault.
func closing(c *Context) bool { return c.Session.ctx.Err() != nil }

// recovered turns a panic in a message's chain, or on the read loop, into an internal-error answer and keeps the connection open, but closes it on a Hello, which nothing will answer now.
func (h *Receiver) recovered(c *Context) {
	p := recover()
	if p == nil {
		return
	}
	e := panics.Of(p)
	h.opts.Panics.Record(
		c.Ctx,
		panics.FlowWS,
		e,
		"conn",
		c.Session.out.ID(),
		"type",
		c.Message.Type,
		"req_id",
		c.Message.ReqID,
	)
	if c.Message.Type == helloType {
		c.Session.out.Close(wsconn.CloseInternal, "hello")
		return
	}
	replyError(c, Internal)
}

// publicError is what the client may see of the command's error; an unexpected one is logged with its cause.
func (h *Receiver) publicError(c *Context, err error) Public {
	p := h.opts.Errors.PublicOf(err)
	if IsInternal(p) && !closing(c) {
		h.logFailure(c, err)
	}
	return p
}

func (h *Receiver) logFailure(c *Context, err error) {
	h.opts.Logger.ErrorContext(
		c.Ctx,
		"command failed",
		"conn",
		c.Session.out.ID(),
		"character_id",
		c.Session.session.Character(),
		"type",
		c.Message.Type,
		"err",
		err,
	)
}

// RefusalResponse is a command's refusal as the client reads it.
func RefusalResponse(p Public) *clientv1.Response {
	return &clientv1.Response{Ok: false, Code: int32(p.Code)}
}

// replyError answers p to a message that has a request ID; without one nobody is waiting.
func replyError(c *Context, p Public) {
	if c.Message.ReqID != "" {
		c.Session.out.Reply(c.Message.ReqID, RefusalResponse(p))
	}
}
