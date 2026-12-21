package account

import (
	"errors"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/online"
	"finga/internal/handler/protocol"
	"finga/internal/handler/transport/ws"
	"finga/internal/infra/push/message"
	"finga/internal/model/kernel"
	"finga/pkg/wsconn"
)

// ws is the module's client messages: client to server.
type wsHandler struct {
	logins *online.Logins
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(logins *online.Logins) ws.Routes {
	h := &wsHandler{logins: logins}
	return func(r *ws.Server) {
		r.Handle("Hello", h.hello, ws.Route{
			Queue: ws.Commands,
			Use:   ws.Stack{r.Measured, r.Traced}, // no deadline: its join has its own
		})
	}
}

// hello checks the protocol version and character ID, then joins; a rejected Hello is kicked.
func (h *wsHandler) hello(c *ws.Context, in *clientv1.Hello) (*clientv1.Response, error) {
	inbox := c.Session
	joined := false
	defer func() { inbox.HelloAnswered(joined) }() // the actions wait for it
	if in.GetProtocolVersion() != protocol.Version {
		inbox.Out().Finish(message.Kick(clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL))
		return nil, nil
	}
	id, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		inbox.Out().Finish(message.Kick(clientv1.KickReason_KICK_REASON_UNAUTHENTICATED))
		return nil, nil
	}
	switch err := h.logins.Hello(c.Ctx, inbox.Session(), in.GetToken(), id); {
	case err == nil:
		joined = true
	case errors.Is(err, kernel.ErrHelloRejected):
		inbox.Out().Finish(message.Kick(clientv1.KickReason_KICK_REASON_UNAUTHENTICATED))
	default:
		inbox.Out().Close(wsconn.CloseInternal, "hello")
	}
	return nil, nil
}
