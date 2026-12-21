package worldtest

import (
	"context"

	"finga/internal/application/world/instance"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// The commands a test sends a character's map as the world module does: Command for each, whether it waits for the map or only queues.

// Input queues held keys.
func (w *World) Input(id kernel.CharacterID, conn string, seq uint32, in sim.Input, view uint32) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Input(id, seq, in, view) })
}

// Attack queues a basic attack.
func (w *World) Attack(id kernel.CharacterID, conn string, aim float32, target model.EntityRef) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Attack(id, aim, target) })
}

// Say is a map chat line.
func (w *World) Say(id kernel.CharacterID, conn, name, text string) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Chat(id, name, text) })
}

// EnterPortal takes the portal the character stands in, as of input seq.
func (w *World) EnterPortal(ctx context.Context, id kernel.CharacterID, conn string, seq uint32) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.EnterPortal(ctx, id, seq) })
}

// Equip wears an item.
func (w *World) Equip(
	ctx context.Context,
	id kernel.CharacterID,
	conn, key string,
	item kernel.ItemID,
	equipSlot string,
) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Equip(ctx, id, conn, key, item, equipSlot) })
}

// Unequip puts a worn item back.
func (w *World) Unequip(ctx context.Context, id kernel.CharacterID, conn, key, equipSlot string, toSlot *int) error {
	return w.Command(
		id,
		conn,
		func(i *instance.Instance) error { return i.Unequip(ctx, id, conn, key, equipSlot, toSlot) },
	)
}

// Promote moves the character to the class the NPC trains.
func (w *World) Promote(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc string,
	class kernel.Class,
	seq uint32,
) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Promote(ctx, id, conn, npc, class, seq) })
}

// Teleport starts a teleport channel to the waypoint.
func (w *World) Teleport(ctx context.Context, id kernel.CharacterID, conn, waypoint string, seq uint32) error {
	return w.Command(id, conn, func(i *instance.Instance) error { return i.Teleport(ctx, id, conn, waypoint, seq) })
}
