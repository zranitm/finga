package message

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/model/progression"
)

// Item is the client message of one of the item module's deliveries; an event that is none of them is an error and has none.
func Item(event any) (proto.Message, error) {
	d, ok := event.(item.Delivery)
	if !ok {
		return nil, fmt.Errorf("push: %T is no item delivery", event)
	}
	switch d := d.(type) {
	case item.InventoryChanged:
		return itemsChanged(d), nil
	case item.PiecesAdded:
		return pieceAdded(d), nil
	case item.WalletChanged:
		return itemWallet(d), nil
	case item.MarketSold:
		return itemSold(d), nil
	}
	return nil, fmt.Errorf("push: the item delivery %T has no message", d)
}

// itemsChanged is the message for the slots an item command changed.
func itemsChanged(d item.InventoryChanged) *clientv1.InventoryChanged {
	slots := make([]*clientv1.InventorySlot, 0, len(d.Changed))
	for _, s := range d.Changed {
		slot := &clientv1.InventorySlot{Tab: string(s.Tab), Slot: int32(s.Slot)} //nolint:gosec // a slot is small
		if s.Item != nil {
			slot.Item = itemView(*s.Item)
		}
		slots = append(slots, slot)
	}
	return &clientv1.InventoryChanged{Slots: slots, Revision: d.Revision}
}

// itemWallet is the message for the gold a shop or the market moved.
func itemWallet(d item.WalletChanged) *clientv1.WalletChanged {
	return &clientv1.WalletChanged{Gold: d.Balance, Delta: d.Delta, Cause: d.Cause, Revision: d.Revision}
}

// itemSold is the seller's notice of a sale, with their gold after it.
func itemSold(d item.MarketSold) *clientv1.MarketSold {
	return &clientv1.MarketSold{
		Template: d.Template,
		Quantity: uint32(d.Quantity), //nolint:gosec // a stack is small
		Price:    d.Price,
		Fee:      d.Fee,
		Gold:     d.Balance,
	}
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
			out = append(out, itemView(it))
		}
	}
	return out
}

// worn are the equip slots with what each holds; a worn item is in no tab.
func worn(inv item.Inventory) []*clientv1.EquipSlot {
	var out []*clientv1.EquipSlot
	for _, it := range inv.Items {
		if it.EquipSlot != "" {
			out = append(out, &clientv1.EquipSlot{EquipSlot: it.EquipSlot, Item: itemView(it)})
		}
	}
	return out
}

// pieceAdded tells of the wardrobe piece an item gave, as the item's.
func pieceAdded(p item.PiecesAdded) *clientv1.PiecesAdded {
	return &clientv1.PiecesAdded{Pieces: []*clientv1.AddedPiece{{Id: p.Piece, Cause: item.PieceFromItem}}}
}

// itemView is an item as the client reads it, in the tab and slot the item module names for it (a worn item's are empty).
func itemView(it item.Item) *clientv1.ItemView {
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

// ItemStats is an item's roll as the client reads it; an inventory's items and a pouch's both show one, and the world's handler answers with it.
func ItemStats(s *progression.ItemStats) *clientv1.ItemStats {
	if s == nil {
		return nil
	}
	return &clientv1.ItemStats{
		Str:             int32(s.STR),
		Dex:             int32(s.DEX),
		Int:             int32(s.INT),
		Agi:             int32(s.AGI),
		Vit:             int32(s.VIT),
		PhysicalAttack:  int32(s.PhysicalAttack),
		MagicAttack:     int32(s.MagicAttack),
		PhysicalDefense: int32(s.PhysicalDefense),
		MagicDefense:    int32(s.MagicDefense),
		MaxHp:           int32(s.MaxHP),
		Accuracy:        int32(s.Accuracy),
		Evasion:         int32(s.Evasion),
		CritRate:        int32(s.CritRate),
		CritDamage:      int32(s.CritDamage),
		Penetration:     int32(s.Penetration),
		HpRegen:         int32(s.HPRegen),
		CooldownSpeed:   int32(s.CooldownSpeed),
		MoveSpeed:       int32(s.MoveSpeed),
	}
}
