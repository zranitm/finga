package transport

import (
	"errors"
	"net/http"

	"finga/internal/application/online"
	"finga/internal/handler/protocol"
	"finga/internal/infra/push"
	"finga/pkg/wsconn"
)

// ServerOptions tune the WebSocket server: its receiving side. A browser's Origin must be the server's own host.
type ServerOptions struct {
	ReceiveOptions
}

// Server serves /ws.
type Server struct {
	commands     *online.Commands
	subprotocols []wsconn.Subprotocol
	opts         ServerOptions
	receive      *Receiver
}

// Connection is one socket's receiving side and its session: what wsconn calls with the connection's messages and its end.
type Connection struct {
	server  *Server
	id      string
	in      *Inbox
	session *online.Connection
}

// NewServer serves commands' connections: each message is routed as routes say; it fails if two routes take a message.
func NewServer(commands *online.Commands, opts ServerOptions, routes ...WSRoutes) (*Server, error) {
	receive, err := NewReceiver(commands, opts.ReceiveOptions, routes...)
	if err != nil {
		return nil, err
	}
	return &Server{commands: commands, subprotocols: protocol.Subprotocols(), opts: opts, receive: receive}, nil
}

// ServeHTTP upgrades the request and runs the connection until it closes.
func (h *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.commands.Draining() {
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

// OnOpen opens the connection's session, written to through its outbox, and starts its receiving side.
func (h *Server) OnOpen(c wsconn.Conn) wsconn.Receiver {
	out := push.NewOutbox(c, h.opts.Observer, h.opts.Logger)
	s := h.commands.Open(c.ID(), out)
	return &Connection{server: h, id: c.ID(), in: h.receive.Open(out, s), session: s}
}

// OnMessage hands a message to the receiving side, on the read loop.
func (c *Connection) OnMessage(m wsconn.Message) {
	c.server.opts.Observer.MessageIn(m.Type)
	c.server.receive.Dispatch(c.in, m)
}

// OnClose stops the connection's commands before ending its session; a push that failed to encode is logged as a bug.
func (c *Connection) OnClose(err error) {
	h := c.server
	c.in.Stop()
	if errors.Is(err, wsconn.ErrEncode) {
		h.opts.Logger.Error("a message could not be encoded", "conn", c.id, "err", err)
	}
	if ce, ok := errors.AsType[*wsconn.CloseError](err); ok && ce.Code == wsconn.CloseSlowConsumer {
		h.opts.Observer.SlowConsumer()
	}
	h.commands.Closed(c.session)
	h.opts.Logger.Info("ws closed", append([]any{"conn", c.id}, closeAttrs(err)...)...)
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
