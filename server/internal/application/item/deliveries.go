package item

import (
	"finga/internal/model/kernel"
	"finga/pkg/hub"
)

// pushQueue bounds a node's stream of item pushes.
const pushQueue = 4096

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

// Told is a delivery for one character, which the server hands on if it has them.
type Told struct {
	To       kernel.CharacterID
	Delivery Delivery
}

// Subscribe opens the pushes from now on: every character's, which the server hands to those it has; a newer one closes the older, as a full queue does.
func (m *Module) Subscribe() *hub.Sub[Told] {
	return m.pushes.Subscribe(hub.Sole)
}

// changed tells the character which slots a command changed, if it changed any; a replayed command tells them again.
func (m *Module) changed(actor Actor, res Result) {
	if len(res.Changed) > 0 {
		m.pushes.Broadcast(
			Told{To: actor.Character, Delivery: InventoryChanged{Changed: res.Changed, Revision: res.Revision}},
		)
	}
}
