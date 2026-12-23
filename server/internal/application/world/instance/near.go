package instance

import (
	"context"

	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// nearMsg asks whether a player is alive on this map and within reach of an NPC of a role; done hears it once the tick has looked.
type nearMsg struct {
	id   kernel.CharacterID
	conn string
	npc  string
	role model.NpcRole
	done chan error
}

func (m nearMsg) apply(i *Instance) { m.done <- i.npcNear(m) }

// Near is nil when the character is alive on this map through the connection and within reach of the NPC, which is a shopkeeper or a broker as the role says; kernel.ErrNpcOutOfReach when the NPC stands too far, is on another map or is no such, and kernel.ErrCharacterDead for the dead. It is judged on the tick, as a talk is.
func (i *Instance) Near(ctx context.Context, id kernel.CharacterID, conn, npc string, role model.NpcRole) error {
	m := nearMsg{id: id, conn: conn, npc: npc, role: role, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// npcNear checks the player is alive and within reach of an NPC of the right sort, each time: an NPC of the wrong sort is no shopkeeper, or no broker, within reach.
func (i *Instance) npcNear(m nearMsg) error {
	p, err := i.alive(m.id, m.conn)
	if err != nil {
		return err
	}
	npc, ok := i.reachable(p, m.npc)
	if !ok || (m.role == model.Shopkeeper && npc.Shop == nil) || (m.role == model.Broker && !npc.Broker) {
		return kernel.ErrNpcOutOfReach
	}
	return nil
}
