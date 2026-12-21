package ws

import (
	"context"
	"errors"
	"fmt"
	"time"

	"finga/internal/handler/transport"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/observability/operation"
	"finga/pkg/panics"
	"finga/pkg/transient"
	"finga/pkg/wsconn"
)

// needRates fails the build if ws.limits has no usable rates for l's group, once for the group.
func (h *Server) needRates(l Limit) {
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

// serve is the queued part of a message, in the order it runs: dropped if the Hello failed, the handler through its
// route's stack, then the answer, which sits outside the stack so that a step's refusal is answered with its code.
func (h *Server) serve(c *Context, rt route) {
	if c.Session.failed {
		return
	}
	result, err := rt.call(c)
	h.answer(c, result, err)
}

// answer sends the handler's outcome, exactly when the message has a request ID: a Response with ok, or the
// handler's own Response with its data, or the failure's code (nothing else goes out after the answer: the server's own messages come through the players' follower); without one nothing is answered and a failure is logged.
func (h *Server) answer(c *Context, result *clientv1.Response, err error) {
	id := c.Message.ReqID
	switch {
	case err != nil && id == "":
		h.logUnanswered(c, err)
	case err != nil:
		c.Session.out.Reply(id, RefusalResponse(h.publicError(c, err)))
	case id == "":
	case result != nil: // a command whose answer is more than ok, as a TakeLoot's
		c.Session.out.Reply(id, result)
	default:
		c.Session.out.Reply(id, &clientv1.Response{Ok: true})
	}
}

// Measured names the command on the context the rest runs under, and counts and times it by the code it ends with.
func (h *Server) Measured(next Handler) Handler {
	return func(c *Context) (*clientv1.Response, error) {
		start := time.Now()
		c.Ctx = operation.With(c.Ctx, c.Message.Type)
		code := transport.Internal.Name // until next returns: a panic ends it
		defer func() { h.opts.Observer.Command(c.Message.Type, code, time.Since(start)) }()
		result, err := next(c)
		code = transport.NameOf(h.opts.Errors, err)
		return result, err
	}
}

// Traced runs next in a trace of the command's own, which EntryPoint keeps; the span is a server's, as the request a player sent.
func (h *Server) Traced(next Handler) Handler {
	return func(c *Context) (*clientv1.Response, error) {
		ctx, span := h.tracer.Start(
			c.Ctx,
			spanPrefix+c.Message.Type,
			trace.WithNewRoot(),
			trace.WithSpanKind(trace.SpanKindServer),
		)
		c.Ctx = ctx
		panicked := true // until next returns: the panic is then logged under this trace's ID
		var (
			result *clientv1.Response
			err    error
		)
		defer func() {
			if span.IsRecording() {
				annotate(span, c, panicked, err)
			}
			span.End()
		}()
		result, err = next(c)
		panicked = false
		return result, err
	}
}

// Deadline gives next the time d to run in.
func (h *Server) Deadline(d time.Duration) Middleware {
	return func(next Handler) Handler {
		return func(c *Context) (*clientv1.Response, error) {
			ctx, cancel := context.WithTimeout(c.Ctx, d)
			defer cancel()
			c.Ctx = ctx
			return next(c)
		}
	}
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
func (h *Server) refuse(c *Context) {
	if c.Session.failed {
		return
	}
	replyError(c, transport.NotImplemented)
}

// logUnanswered logs an unexpected failure of a message that carries no request ID, sampled, as inputs come 20 a second.
func (h *Server) logUnanswered(c *Context, err error) {
	restarting := errors.Is(err, transient.ErrUnavailable)
	if transport.IsInternal(h.opts.Errors.PublicOf(err)) && !restarting && !closing(c) {
		h.failures.Do(func() { h.logFailure(c, err) })
	}
}

// closing reports whether the connection is closing, which cancels its commands: their failures are no fault.
func closing(c *Context) bool { return c.Session.ctx.Err() != nil }

// recovered turns a panic in a message's chain, or on the read loop, into an internal-error answer and keeps the connection open, but closes it on a Hello, which nothing will answer now.
func (h *Server) recovered(c *Context) {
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
	replyError(c, transport.Internal)
}

// publicError is what the client may see of the command's error; an unexpected one is logged with its cause.
func (h *Server) publicError(c *Context, err error) transport.Public {
	p := h.opts.Errors.PublicOf(err)
	if transport.IsInternal(p) && !closing(c) {
		h.logFailure(c, err)
	}
	return p
}

func (h *Server) logFailure(c *Context, err error) {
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
func RefusalResponse(p transport.Public) *clientv1.Response {
	return &clientv1.Response{Ok: false, Code: int32(p.Code)}
}

// replyError answers p to a message that has a request ID; without one nobody is waiting.
func replyError(c *Context, p transport.Public) {
	if c.Message.ReqID != "" {
		c.Session.out.Reply(c.Message.ReqID, RefusalResponse(p))
	}
}
