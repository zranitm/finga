package item

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/wire"
)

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
