package wire

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
)

// ItemView is an item on the wire, in the tab and slot the item module names for it (a worn item's are empty).
func ItemView(it item.Item) *clientv1.ItemView {
	return &clientv1.ItemView{
		ItemId:      it.ID.String(),
		Template:    it.TemplateID,
		Tab:         string(it.Tab),
		Slot:        int32(it.Slot),
		Quantity:    int32(it.Quantity),
		Stats:       ItemStats(it.Stats),
		Enhancement: int32(it.Enhancement),
	} //nolint:gosec // a slot and a stack are small
}
