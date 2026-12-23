// Package economy adapts the world and item modules, in the same process, to the economy module's ports, one file per module.
package economy

import (
	"context"

	"finga/internal/application/economy"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
)

// WorldModule is the world module as the economy adapts it.
type WorldModule interface {
	Near(ctx context.Context, p world.Presence, npc string, role world.NpcRole) error
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// World is the world module as the economy module's port.
type World struct{ m WorldModule }

// NewWorld adapts m.
func NewWorld(m WorldModule) World { return World{m: m} }

// roles are the world's roles by the economy's.
var roles = map[economy.Role]world.NpcRole{economy.Shopkeeper: world.Shopkeeper, economy.Broker: world.Broker}

// Near is nil when the character is alive on their map, through the connection, within reach of an NPC that keeps the role's counter.
func (w World) Near(ctx context.Context, who economy.Actor, npc string, role economy.Role) error {
	return w.m.Near(ctx, world.Presence{Character: who.Character, Conn: who.Conn}, npc, roles[role])
}

// Held is whether the character offered any of items in an open trade.
func (w World) Held(character kernel.CharacterID, items ...kernel.ItemID) bool {
	return w.m.Held(character, items...)
}
