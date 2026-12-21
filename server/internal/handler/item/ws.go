package item

import (
	"context"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/handler/transport/ws"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// Items is the item module as the client's messages call it.
type Items interface {
	Move(ctx context.Context, actor item.Actor, r item.MoveRequest) (item.Result, error)
	Discard(ctx context.Context, actor item.Actor, r item.DiscardRequest) (item.Result, error)
	DiscardMany(ctx context.Context, actor item.Actor, r item.DiscardManyRequest) (item.Result, error)
	AddToWardrobe(ctx context.Context, actor item.Actor, r item.WardrobeRequest) (item.Result, error)
}

// Holds is which items a character offered in an open trade, which no inventory command may touch.
type Holds interface {
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// itemCallFor is all a call to the item module for a command may take: inside the 5 s a command is given, so the command answers unavailable rather than failing at that deadline.
const itemCallFor = 3500 * time.Millisecond

// ws is the module's client messages: client to server.
type wsHandler struct {
	items Items
	holds Holds
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(items Items, holds Holds) ws.Routes {
	h := &wsHandler{items: items, holds: holds}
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

// within bounds a call to the item module by itemCallFor.
func within(
	ctx context.Context,
	what string,
	call func(ctx context.Context) (item.Result, error),
) (item.Result, error) {
	return transient.Within(ctx, itemCallFor, "the item module, asked for "+what, call)
}

func actorOf(c *ws.Context) item.Actor {
	a := c.Session.Session().Actor()
	return item.Actor{Account: a.Account, Character: a.Character}
}

func (h *wsHandler) inventoryMove(c *ws.Context, in *clientv1.InventoryMove) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	_, err = within(c.Ctx, "a move", func(ctx context.Context) (item.Result, error) {
		return h.items.Move(
			ctx,
			actorOf(c),
			item.MoveRequest{
				Key:    in.GetIdempotencyKey(),
				ItemID: id,
				Tab:    gamedata.Tab(in.GetTab()),
				Slot:   int(in.GetSlot()),
			},
		)
	})
	return nil, err
}

func (h *wsHandler) inventoryDiscard(c *ws.Context, in *clientv1.InventoryDiscard) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	_, err = within(c.Ctx, "a discard", func(ctx context.Context) (item.Result, error) {
		return h.items.Discard(
			ctx,
			actorOf(c),
			item.DiscardRequest{Key: in.GetIdempotencyKey(), ItemID: id, Quantity: int(in.GetQuantity())},
		)
	})
	return nil, err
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
	if h.held(c, ids...) {
		return nil, kernel.ErrItemHeld
	}
	_, err := within(c.Ctx, "a discard", func(ctx context.Context) (item.Result, error) {
		return h.items.DiscardMany(ctx, actorOf(c), item.DiscardManyRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids})
	})
	return nil, err
}

// addToWardrobe answers ok; the slot it took from and the piece reach the player through the module's stream, as a grant's would.
func (h *wsHandler) addToWardrobe(c *ws.Context, in *clientv1.AddToWardrobe) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	_, err = within(c.Ctx, "a wardrobe add", func(ctx context.Context) (item.Result, error) {
		return h.items.AddToWardrobe(ctx, actorOf(c), item.WardrobeRequest{Key: in.GetIdempotencyKey(), ItemID: id})
	})
	return nil, err
}

// held is whether the character offered any of ids in an open trade.
func (h *wsHandler) held(c *ws.Context, ids ...kernel.ItemID) bool {
	return h.holds.Held(actorOf(c).Character, ids...)
}
