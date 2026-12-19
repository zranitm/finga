package push

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	model "finga/internal/model/players"
	"finga/internal/outbox"
	"finga/internal/wire"
)

// Item tells the player one of the item module's deliveries, as its client message; an event that is none of them is an error and tells nothing.
func Item(o *outbox.Outbox, event any) error {
	msg, err := itemMessage(event)
	if err != nil {
		return err
	}
	o.Deliver(model.Delivery{Event: msg})
	return nil
}

func itemMessage(event any) (proto.Message, error) {
	d, ok := event.(item.Delivery)
	if !ok {
		return nil, fmt.Errorf("push: %T is no item delivery", event)
	}
	switch d := d.(type) {
	case item.InventoryChanged:
		return itemsChanged(d), nil
	case item.PiecesAdded:
		return pieceAdded(d), nil
	}
	return nil, fmt.Errorf("push: the item delivery %T has no message", d)
}

// itemsChanged is the message for the slots an item command changed.
func itemsChanged(d item.InventoryChanged) *clientv1.InventoryChanged {
	slots := make([]*clientv1.InventorySlot, 0, len(d.Changed))
	for _, s := range d.Changed {
		slot := &clientv1.InventorySlot{Tab: string(s.Tab), Slot: int32(s.Slot)} //nolint:gosec // a slot is small
		if s.Item != nil {
			slot.Item = wire.ItemView(*s.Item)
		}
		slots = append(slots, slot)
	}
	return &clientv1.InventoryChanged{Slots: slots, Revision: d.Revision}
}

// welcomeInventory fills the Welcome's items, what is worn, the revision they show and the gold read with them.
func welcomeInventory(inv item.Inventory, out *clientv1.Welcome) {
	out.Inventory, out.Equipment, out.InventoryRevision, out.Gold, out.GoldRevision = inventoryItems(
		inv,
	), worn(
		inv,
	), inv.Revision, inv.Gold, inv.GoldRevision
}

// inventoryItems are the items in the character's tabs, an empty list when it has none.
func inventoryItems(inv item.Inventory) []*clientv1.ItemView {
	out := make([]*clientv1.ItemView, 0, len(inv.Items))
	for _, it := range inv.Items {
		if it.EquipSlot == "" {
			out = append(out, wire.ItemView(it))
		}
	}
	return out
}

// worn are the equip slots with what each holds; a worn item is in no tab.
func worn(inv item.Inventory) []*clientv1.EquipSlot {
	var out []*clientv1.EquipSlot
	for _, it := range inv.Items {
		if it.EquipSlot != "" {
			out = append(out, &clientv1.EquipSlot{EquipSlot: it.EquipSlot, Item: wire.ItemView(it)})
		}
	}
	return out
}

// pieceAdded tells of the wardrobe piece an item gave, as the item's.
func pieceAdded(p item.PiecesAdded) *clientv1.PiecesAdded {
	return &clientv1.PiecesAdded{Pieces: []*clientv1.AddedPiece{{Id: p.Piece, Cause: item.PieceFromItem}}}
}
