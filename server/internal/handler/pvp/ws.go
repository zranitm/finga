package pvp

import (
	"context"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/pvp"
	"finga/internal/handler/transport/ws"
	"finga/internal/model/kernel"
)

// Queue is the pvp module as the client's messages call it.
type Queue interface {
	Queue(ctx context.Context, p pvp.Player, mode string) error
	LeaveQueue(ctx context.Context, who kernel.CharacterID) error
	Answer(ctx context.Context, who kernel.CharacterID, offer string, accept bool) error
}

// ws is the module's client messages: client to server. Forfeit is the world's, which holds the matches.
type wsHandler struct {
	pvp Queue
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(q Queue) ws.Routes {
	h := &wsHandler{pvp: q}
	return func(r *ws.Server) {
		r.Handle(
			"PvpQueue",
			h.pvpQueue,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitPvp, Use: r.Default()},
		)
		r.Handle(
			"PvpLeaveQueue",
			h.pvpLeaveQueue,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitPvp, Use: r.Default()},
		)
		r.Handle(
			"PvpAnswer",
			h.pvpAnswer,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitPvp, Use: r.Default()},
		)
	}
}

func (h *wsHandler) pvpQueue(c *ws.Context, in *clientv1.PvpQueue) (*clientv1.Response, error) {
	who := c.Session.Session().Player()
	return nil, h.pvp.Queue(c.Ctx, pvp.Player{ID: who.ID, Name: who.Name, Class: kernel.Class(who.Class)}, in.GetMode())
}

func (h *wsHandler) pvpLeaveQueue(c *ws.Context, _ *clientv1.PvpLeaveQueue) (*clientv1.Response, error) {
	return nil, h.pvp.LeaveQueue(c.Ctx, c.Session.Session().Character())
}

func (h *wsHandler) pvpAnswer(c *ws.Context, in *clientv1.PvpAnswer) (*clientv1.Response, error) {
	return nil, h.pvp.Answer(c.Ctx, c.Session.Session().Character(), in.GetOffer(), in.GetAccept())
}
