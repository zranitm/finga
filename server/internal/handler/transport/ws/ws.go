package ws

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/trace"
	"golang.org/x/time/rate"

	"finga/internal/application/online"
	"finga/internal/handler/protocol"
	"finga/internal/handler/transport"
	"finga/internal/infra/push"
	"finga/pkg/panics"
	"finga/pkg/wsconn"
)

const tracerName = "finga/internal/handler/transport/ws"

const (
	commandTimeout = 5 * time.Second
	failureLogGap  = 10 * time.Second // a command that answers nothing logs its unexpected failures at most this often
)

// ServerOptions tune the WebSocket server; Logger, Panics and Traces are required. A browser's Origin must be the server's own host.
type ServerOptions struct {
	HelloTimeout time.Duration // a connection that sends no Hello in this long is closed
	CommandQueue int           // commands waiting their turn, and as many actions; one more answers rate_limited
	// Limits are each limit group's rates, by name; every group a route uses needs usable ones.
	Limits map[string]Rates
	Logger *slog.Logger
	// Panics records a panic in a message's chain.
	Panics *panics.Recorder
	// Traces starts each queued command's trace.
	Traces trace.TracerProvider
	// Errors says what an error reads as to a client.
	Errors *transport.ErrorTable
	// Observer counts the conversation's traffic.
	Observer Observer
}

// Server serves /ws: it routes every connection's messages as the modules' routes say, through the middleware they share, and opens each connection's Connection.
type Server struct {
	sessions     *online.Connections
	subprotocols []wsconn.Subprotocol
	opts         ServerOptions
	routes       map[string]route
	defaults     Stack // what a route runs through unless it is hot
	hot          Stack
	failures     *rate.Sometimes
	tracer       trace.Tracer
	rated        map[string]bool // the limit groups whose rates were checked
	errs         []error
}

// NewServer serves sessions' connections: each message is routed as routes register them; it fails if two routes take a message.
func NewServer(sessions *online.Connections, opts ServerOptions, routes ...Routes) (*Server, error) {
	h := &Server{
		sessions:     sessions,
		subprotocols: protocol.Subprotocols(),
		opts:         opts,
		failures:     &rate.Sometimes{First: 1, Interval: failureLogGap},
		tracer:       opts.Traces.Tracer(tracerName),
		routes:       map[string]route{},
		rated:        map[string]bool{},
	}
	h.defaults = Stack{h.Measured, h.Traced, h.Deadline(commandTimeout)}
	h.hot = Stack{h.Measured, h.Deadline(commandTimeout)}
	h.needRates(LimitPing)
	for _, add := range routes {
		add(h)
	}
	return h, errors.Join(h.errs...)
}

// Default is the stack a command runs through: measured, in a trace of its own, and under the command's time.
func (h *Server) Default() Stack { return h.defaults }

// Hot is the stack of a hot action that only queues work, as an input or an attack: measured and timed, but opening no trace.
func (h *Server) Hot() Stack { return h.hot }

// ServeHTTP upgrades the request and runs the connection until it closes.
func (h *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.sessions.Draining() {
		http.Error(w, "server restarting", http.StatusServiceUnavailable)
		return
	}
	wsconn.Serve(
		w,
		r,
		h,
		wsconn.Options{Subprotocols: h.subprotocols, Panics: h.opts.Panics},
	)
}

// OnOpen opens the connection's session, written to through its outbox, and starts its Hello deadline and its command goroutines.
func (h *Server) OnOpen(c wsconn.Conn) wsconn.Receiver {
	out := push.NewOutbox(c, h.opts.Observer, h.opts.Logger)
	return h.open(out, h.sessions.Open(c.ID(), out))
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
