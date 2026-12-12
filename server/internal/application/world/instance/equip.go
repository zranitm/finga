package instance

import (
	"context"
	"errors"
	"fmt"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/transient"
)

// Equip wears an inventory item, checked against the player's live level and class, and returns once the new stats apply, or ctx ends.
func (i *Instance) Equip(
	ctx context.Context,
	id kernel.CharacterID,
	conn, key string,
	item kernel.ItemID,
	equipSlot string,
) error {
	return i.askEquip(
		ctx,
		equipMsg{id: id, conn: conn, equip: &model.EquipCall{Key: key, Item: item, EquipSlot: equipSlot}},
	)
}

// Unequip puts a worn item back in the Equip tab, in toSlot or, nil, the first free slot, and returns once the new stats apply.
func (i *Instance) Unequip(ctx context.Context, id kernel.CharacterID, conn, key, equipSlot string, toSlot *int) error {
	return i.askEquip(
		ctx,
		equipMsg{id: id, conn: conn, unequip: &model.UnequipCall{Key: key, EquipSlot: equipSlot, ToSlot: toSlot}},
	)
}

// Enhance tries once to raise a weapon at the blacksmith within reach, and returns once the player has what it changed and its outcome.
func (i *Instance) Enhance(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	item kernel.ItemID,
	at int,
) error {
	return i.askEquip(
		ctx,
		equipMsg{id: id, conn: conn, npc: npc, enhance: &model.EnhanceCall{Key: key, Item: item, At: at}},
	)
}

func (i *Instance) askEquip(ctx context.Context, m equipMsg) error {
	m.done = make(chan error, 1)
	return i.askItem(ctx, m, m.done, "an equip")
}

// ask posts m and waits for its outcome on done, ctx's end, or the map stopping.
func (i *Instance) ask(ctx context.Context, m message, done <-chan error) error {
	if err := i.post(m); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-i.stopped:
		return kernel.ErrWorldStopped
	}
}

// askItem is ask for a command whose outcome waits on an item call: it gives up answerRoom before the command's deadline as unavailable, so the command hears why while the server and the client still listen; the call settles on the tick whenever it answers.
func (i *Instance) askItem(ctx context.Context, m message, done <-chan error, what string) error {
	ctx, cancel := answering(ctx, what)
	defer cancel()
	err := i.ask(ctx, m, done)
	if err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return context.Cause(ctx)
	}
	return err
}

// startEquip hands the call to a worker with the player's live level, class and own stats; the player stays on the map until its result settles.
func (i *Instance) startEquip(m equipMsg) {
	p, ok := i.players[m.id]
	switch {
	case !ok || p.Connection != m.conn:
		m.done <- fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
		return
	case p.dead:
		m.done <- kernel.ErrCharacterDead
		return
	case (m.equip != nil && i.held(p, m.equip.Item)) || (m.enhance != nil && i.held(p, m.enhance.Item)):
		m.done <- kernel.ErrItemHeld
		return
	}
	var forge *model.Enhancing                                 // a forge try's answer, written by its worker before it posts its message
	var call func(ctx context.Context) (model.Equipped, error) // its values read here, on the tick
	switch {
	case m.enhance != nil:
		npc, ok := i.reachable(p, m.npc)
		if !ok || !npc.Blacksmith { // an NPC of another sort is no blacksmith
			m.done <- kernel.ErrNpcOutOfReach
			return
		}
		c := *m.enhance
		c.Account, c.Character = p.Account, p.ID
		call = func(ctx context.Context) (model.Equipped, error) {
			res, err := i.deps.Equipment.Enhance(ctx, c)
			forge = &res
			return res.Equipped, err
		}
	case m.unequip != nil:
		c := *m.unequip
		c.Account, c.Character = p.Account, p.ID
		call = func(ctx context.Context) (model.Equipped, error) { return i.deps.Equipment.Unequip(ctx, c) }
	default:
		c := *m.equip
		c.Account, c.Character, c.Level, c.Class, c.Stats = p.Account, p.ID, p.Level, p.Class, i.stats(p).Own
		call = func(ctx context.Context) (model.Equipped, error) { return i.deps.Equipment.Equip(ctx, c) }
	}
	settle := func(ctx context.Context, result model.Equipped, err error) {
		i.answerTo(ctx, equippedMsg{id: m.id, caller: p, result: result, forge: forge, err: err, done: m.done})
	}
	submitted := i.deps.ItemCalls.Submit(func(ctx context.Context) {
		result, err := itemCall(ctx, "the equip", call)
		settle(ctx, result, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Equipped{}, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
}

// settleEquip applies a result newer than what the player wears, then answers the caller.
func (i *Instance) settleEquip(m equippedMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller { // a join again, even through the same connection, starts its own count
		p.itemCalls--
	}
	if ok && m.err == nil && m.result.Worn.Revision > p.Worn.Revision {
		i.putOn(p, m.result)
	}
	if ok && m.err == nil && m.forge != nil { // the gold the try cost, then how it ended
		if w := m.forge.Wallet; w != nil {
			p.private = append(
				p.private,
				model.WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: "enhance", Revision: w.Revision},
			)
		}
		out := m.forge.Outcome
		p.private = append(p.private, out)
	}
	m.done <- m.err
}

// putOn takes what the player now wears, re-derives, and tells the player and the party.
func (i *Instance) putOn(p *player, eq model.Equipped) {
	p.Worn = eq.Worn
	p.private = append(
		p.private,
		model.InventoryChanged{Revision: eq.Worn.Revision, Slots: eq.Slots, Equipment: eq.Equipment},
	)
	i.restat(p)
	i.tellParty(p, i.m.ID, i.channel)
}

// derive is the player's derived stats, from their class, level, points and what they wear.
func (i *Instance) derive(p *player) progression.Derived { return i.stats(p).Derived }
