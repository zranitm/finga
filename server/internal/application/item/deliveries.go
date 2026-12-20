package item

import "finga/internal/model/kernel"

// Delivery is what the module tells a character on its own, beside the answer to their command.
//
//sumtype:decl
type Delivery interface{ delivery() }

// InventoryChanged says which slots a command changed and the inventory's revision after it.
type InventoryChanged struct {
	Changed  []Slot
	Revision uint64
}

func (InventoryChanged) delivery() {}
func (PiecesAdded) delivery()      {}

// changed tells the character which slots a command changed, if it changed any; a replayed command tells them again.
func (m *Module) changed(actor Actor, res Result) {
	if len(res.Changed) > 0 {
		m.push.Push(kernel.ToCharacter(actor.Character), InventoryChanged{Changed: res.Changed, Revision: res.Revision})
	}
}
