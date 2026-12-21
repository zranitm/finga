package account

import (
	"errors"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/online"
	"finga/internal/handler/protocol"
	"finga/internal/handler/transport"
	"finga/internal/infra/push/message"
	"finga/internal/model/kernel"
	"finga/pkg/wsconn"
)

// ws is the module's client messages: client to server.
type ws struct {
	logins *online.Logins
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(logins *online.Logins) transport.WSRoutes {
	h := &ws{logins: logins}
	return func(r *transport.Server) {
		r.Handle("Hello", h.hello, transport.Route{
			Queue: transport.Commands,
			Use:   transport.Stack{r.Measured, r.Traced}, // no deadline: its join has its own
		})
	}
}

// hello checks the protocol version and character ID, then joins; a rejected Hello is kicked.
func (h *ws) hello(c *transport.Context, in *clientv1.Hello) (*clientv1.Response, error) {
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
