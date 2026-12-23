// Package economy adapts the world and item modules, in the same process, to the economy module's ports, one file per module.
package economy

import "finga/internal/model/kernel"

// WorldModule is the world module as the economy adapts it.
type WorldModule interface {
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// World is the world module as the economy module's port.
type World struct{ m WorldModule }

// NewWorld adapts m.
func NewWorld(m WorldModule) World { return World{m: m} }

// Held is whether the character offered any of items in an open trade.
func (w World) Held(character kernel.CharacterID, items ...kernel.ItemID) bool {
	return w.m.Held(character, items...)
}
