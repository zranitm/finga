package transport

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/trace"

	application "finga/internal/application/account"
	"finga/internal/handler/protocol"
	"finga/internal/wire"
	"finga/pkg/panics"
	"finga/pkg/wsconn"
)

// ServerOptions tune the WebSocket server.
type ServerOptions struct {
	// Origins are browser origins allowed besides the page's own.
	Origins      []string
	HelloTimeout time.Duration
	CommandQueue int
	// Limits are each limit group's rates, by name.
	Limits map[string]Rates
	// Metrics counts the conversation's traffic.
	Metrics Observer
	Logger  *slog.Logger
	// Panics records a panic in a message's chain or a connection's callbacks.
	Panics *panics.Recorder
	// Traces starts each command's trace.
	Traces trace.TracerProvider
	// Entries is filled with the commands whose traces are kept, as the routes name them.
	Entries *Entries
	// Errors says what an error reads as to a client.
	Errors *ErrorTable
}

// Server serves /ws.
type Server struct {
	gw           *application.Commands
	subprotocols []wsconn.Subprotocol
	opts         ServerOptions
	receive      *Receiver
	welcomes     *wire.Welcomes
}

// Connection is one socket's receiving side and its session: the state wsconn hands back to each callback.
type Connection struct {
	in      *Inbox
	session *application.Connection
}

// NewServer serves gw's connections: each message is routed as routes say, and each Welcome is built from welcomes; it fails if two routes take a message, or the Welcome has no section.
func NewServer(
	gw *application.Commands,
	opts ServerOptions,
	welcomes *wire.Welcomes,
	routes ...Routes,
) (*Server, error) {
	if err := welcomes.Complete(); err != nil {
		return nil, err
	}
	receive, err := NewReceiver(
		gw,
		ReceiveOptions{
			HelloTimeout: opts.HelloTimeout,
			CommandQueue: opts.CommandQueue,
			Limits:       opts.Limits,
			Logger:       opts.Logger,
			Panics:       opts.Panics,
			Traces:       opts.Traces,
			Entries:      opts.Entries,
			Errors:       opts.Errors,
			Commands:     opts.Metrics,
		},
		routes...)
	if err != nil {
		return nil, err
	}
	return &Server{gw: gw, subprotocols: protocol.Subprotocols(), opts: opts, welcomes: welcomes, receive: receive}, nil
}

// ServeHTTP upgrades the request and runs the connection until it closes.
func (h *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.gw.Draining() {
		http.Error(w, "server restarting", http.StatusServiceUnavailable)
		return
	}
	wsconn.Serve(
		w,
		r,
		h,
		wsconn.Options{Subprotocols: h.subprotocols, AllowedOrigins: h.opts.Origins, Panics: h.opts.Panics},
	)
}

// OnOpen opens the connection's session, written to through its outbox, and starts its receiving side.
func (h *Server) OnOpen(c wsconn.Conn) Connection {
	out := NewOutbox(c, h.opts.Metrics, h.opts.Logger, h.welcomes)
	s := h.gw.Open(c.ID(), out)
	return Connection{in: h.receive.Open(out, s), session: s}
}

// OnMessage hands a message to the receiving side, on the read loop.
func (h *Server) OnMessage(_ wsconn.Conn, conn Connection, m wsconn.Message) {
	h.opts.Metrics.MessageIn(m.Type)
	h.receive.Dispatch(conn.in, m)
}

// OnClose stops the connection's commands before ending its session; a push that failed to encode is logged as a bug.
func (h *Server) OnClose(c wsconn.Conn, conn Connection, err error) {
	if conn.in == nil {
		return // OnOpen panicked
	}
	conn.in.Stop()
	if errors.Is(err, wsconn.ErrEncode) {
		h.opts.Logger.Error("a message could not be encoded", "conn", c.ID(), "err", err)
	}
	if ce, ok := errors.AsType[*wsconn.CloseError](err); ok && ce.Code == wsconn.CloseSlowConsumer {
		h.opts.Metrics.SlowConsumer()
	}
	h.gw.Closed(conn.session)
	h.opts.Logger.Info("ws closed", append([]any{"conn", c.ID()}, closeAttrs(err)...)...)
}

// closeAttrs says which side ended a connection, with its close frame's code and reason; a drop has no frame, so it logs the code browsers report.
func closeAttrs(err error) []any {
	if ce, ok := errors.AsType[*wsconn.CloseError](err); ok {
		attrs := []any{"end", "server", "code", ce.Code, "reason", ce.Reason}
		if ce.Err != nil {
			attrs = append(attrs, "err", ce.Err)
		}
		return attrs
	}
	if pc, ok := errors.AsType[*wsconn.PeerClose](err); ok {
		return []any{"end", "client", "code", pc.Code, "reason", pc.Reason}
	}
	return []any{"end", "dropped", "code", wsconn.CloseDropped, "err", err}
}
