// Package economy is the economy module's handler: the inventory commands, and the shop and market ones, of the client's WebSocket.
package economy

import (
	"context"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/economy"
	"finga/internal/handler/transport/ws"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// Economy is the economy module as the client's messages call it.
type Economy interface {
	Move(ctx context.Context, actor economy.Actor, r economy.MoveRequest) error
	Discard(ctx context.Context, actor economy.Actor, r economy.DiscardRequest) error
	DiscardMany(ctx context.Context, actor economy.Actor, r economy.DiscardManyRequest) error
	AddToWardrobe(ctx context.Context, actor economy.Actor, r economy.WardrobeRequest) error
}

// ws is the module's client messages: client to server.
type wsHandler struct {
	economy Economy
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(e Economy) ws.Routes {
	h := &wsHandler{economy: e}
	return func(r *ws.Server) {
		r.Handle(
			"InventoryMove",
			h.inventoryMove,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"InventoryDiscard",
			h.inventoryDiscard,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"InventoryDiscardMany",
			h.inventoryDiscardMany,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"AddToWardrobe",
			h.addToWardrobe,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
	}
}

func actorOf(c *ws.Context) economy.Actor {
	a := c.Session.Session().Actor()
	return economy.Actor{Account: a.Account, Character: a.Character}
}

func (h *wsHandler) inventoryMove(c *ws.Context, in *clientv1.InventoryMove) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.Move(
		c.Ctx,
		actorOf(c),
		economy.MoveRequest{
			Key:    in.GetIdempotencyKey(),
			ItemID: id,
			Tab:    gamedata.Tab(in.GetTab()),
			Slot:   int(in.GetSlot()),
		},
	)
}

func (h *wsHandler) inventoryDiscard(c *ws.Context, in *clientv1.InventoryDiscard) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.Discard(
		c.Ctx,
		actorOf(c),
		economy.DiscardRequest{Key: in.GetIdempotencyKey(), ItemID: id, Quantity: int(in.GetQuantity())},
	)
}

func (h *wsHandler) inventoryDiscardMany(c *ws.Context, in *clientv1.InventoryDiscardMany) (*clientv1.Response, error) {
	ids := make([]kernel.ItemID, 0, len(in.GetItemIds()))
	for _, raw := range in.GetItemIds() {
		id, err := kernel.ParseItemID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return nil, h.economy.DiscardMany(
		c.Ctx,
		actorOf(c),
		economy.DiscardManyRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids},
	)
}

// addToWardrobe answers ok; the slot it took from and the piece reach the player through the item module's push, as a grant's would.
func (h *wsHandler) addToWardrobe(c *ws.Context, in *clientv1.AddToWardrobe) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.AddToWardrobe(
		c.Ctx,
		actorOf(c),
		economy.WardrobeRequest{Key: in.GetIdempotencyKey(), ItemID: id},
	)
}
