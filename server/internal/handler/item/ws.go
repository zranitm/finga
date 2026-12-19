package item

import (
	"context"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/handler/transport"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/wire"
	"finga/pkg/transient"
)

// Items is the item module as the client's messages call it.
type Items interface {
	Move(ctx context.Context, actor item.Actor, r item.MoveRequest) (item.Result, error)
	Discard(ctx context.Context, actor item.Actor, r item.DiscardRequest) (item.Result, error)
	DiscardMany(ctx context.Context, actor item.Actor, r item.DiscardManyRequest) (item.Result, error)
	AddToWardrobe(
		ctx context.Context,
		actor item.Actor,
		r item.WardrobeRequest,
		tell func(msg any),
	) (item.Result, error)
}

// Holds is which items a character offered in an open trade, which no inventory command may touch.
type Holds interface {
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// itemCallFor is all a call to the item module for a command may take: inside the 5 s a command is given, so the command answers unavailable rather than failing at that deadline.
const itemCallFor = 3500 * time.Millisecond

// ws is the module's client messages: client to server.
type ws struct {
	items Items
	holds Holds
}

// WSRoutes adds the module's client messages to a Receiver.
func WSRoutes(items Items, holds Holds) transport.Routes {
	h := &ws{items: items, holds: holds}
	return func(r *transport.Receiver) {
		r.Handle(
			"InventoryMove",
			h.inventoryMove,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"InventoryDiscard",
			h.inventoryDiscard,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"InventoryDiscardMany",
			h.inventoryDiscardMany,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"AddToWardrobe",
			h.addToWardrobe,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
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

func actorOf(c *transport.Context) item.Actor {
	a := c.Session.Session().Actor()
	return item.Actor{Account: a.Account, Character: a.Character}
}

func (h *ws) inventoryMove(c *transport.Context, in *clientv1.InventoryMove) (any, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	res, err := within(c.Ctx, "a move", func(ctx context.Context) (item.Result, error) {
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
	return changed(res, err)
}

func (h *ws) inventoryDiscard(c *transport.Context, in *clientv1.InventoryDiscard) (any, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	res, err := within(c.Ctx, "a discard", func(ctx context.Context) (item.Result, error) {
		return h.items.Discard(
			ctx,
			actorOf(c),
			item.DiscardRequest{Key: in.GetIdempotencyKey(), ItemID: id, Quantity: int(in.GetQuantity())},
		)
	})
	return changed(res, err)
}

func (h *ws) inventoryDiscardMany(c *transport.Context, in *clientv1.InventoryDiscardMany) (any, error) {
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
	res, err := within(c.Ctx, "a discard", func(ctx context.Context) (item.Result, error) {
		return h.items.DiscardMany(ctx, actorOf(c), item.DiscardManyRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids})
	})
	return changed(res, err)
}

// addToWardrobe answers with the slot it took from; the piece is the item's, which the client knows. The connection hears PiecesAdded, as a grant's would; a replayed add repeats it harmlessly.
func (h *ws) addToWardrobe(c *transport.Context, in *clientv1.AddToWardrobe) (any, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	if h.held(c, id) {
		return nil, kernel.ErrItemHeld
	}
	res, err := within(c.Ctx, "a wardrobe add", func(ctx context.Context) (item.Result, error) {
		return h.items.AddToWardrobe(
			ctx,
			actorOf(c),
			item.WardrobeRequest{Key: in.GetIdempotencyKey(), ItemID: id},
			func(msg any) { c.Session.Session().Deliver(model.Delivery{Event: msg}) },
		)
	})
	if err != nil {
		return nil, err
	}
	return changed(res, nil)
}

// changed is an inventory command's follow-up: the changed slots, if any.
func changed(res item.Result, err error) (any, error) {
	if err != nil || len(res.Changed) == 0 {
		return nil, err
	}
	return inventoryChanged(res), nil
}

// held is whether the character offered any of ids in an open trade.
func (h *ws) held(c *transport.Context, ids ...kernel.ItemID) bool {
	return h.holds.Held(actorOf(c).Character, ids...)
}

// inventoryChanged is the message for the slots a command changed.
func inventoryChanged(res item.Result) *clientv1.InventoryChanged {
	slots := make([]*clientv1.InventorySlot, 0, len(res.Changed))
	for _, s := range res.Changed {
		slot := &clientv1.InventorySlot{Tab: string(s.Tab), Slot: int32(s.Slot)} //nolint:gosec // a slot is small
		if s.Item != nil {
			slot.Item = wire.ItemView(*s.Item)
		}
		slots = append(slots, slot)
	}
	return &clientv1.InventoryChanged{Slots: slots, Revision: res.Revision}
}
