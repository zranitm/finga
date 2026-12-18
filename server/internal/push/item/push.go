// Package item turns what the item module tells a player into the client's messages, and its part of the Welcome.
package item

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	model "finga/internal/model/account"
	"finga/internal/wire"
)

// Push is the item module's Push.
type Push struct{}

var _ item.Push = Push{}

// New is the item module's Push.
func New() Push { return Push{} }

// PiecesAdded is the wardrobe piece an item gave the account.
func (Push) PiecesAdded(p item.PiecesAdded) any { return pieceAdded(p) }

// Welcome registers the item module's part of the Welcome: the inventory and what is worn.
func Welcome(ws *wire.Welcomes) { ws.Section(welcomeInventory) }

// welcomeInventory fills the Welcome's items, what is worn, the revision they show and the gold read with them.
func welcomeInventory(_ model.Welcome, inv item.Inventory, out *clientv1.Welcome) {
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
