package instance

import (
	"context"
	"fmt"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// UseItem drinks a potion and returns once its HP applies, or ctx ends; template is what the client saw in the slot.
func (i *Instance) UseItem(
	ctx context.Context,
	id kernel.CharacterID,
	conn, key string,
	item kernel.ItemID,
	template string,
) error {
	m := useMsg{
		id:   id,
		conn: conn,
		call: model.UseCall{Key: key, Item: item, Template: template},
		done: make(chan error, 1),
	}
	return i.askItem(ctx, m, m.done, "a potion")
}

// startUse checks the potion would restore something, then has a worker take it from the item module; the player stays on the map until its answer settles.
func (i *Instance) startUse(m useMsg) {
	p, ok := i.players[m.id]
	if !ok || p.Connection != m.conn {
		m.done <- fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
		return
	}
	if i.held(p, m.call.Item) {
		m.done <- kernel.ErrItemHeld
		return
	}
	if err := i.canUse(p, m.call.Template); err != nil {
		m.done <- err
		return
	}
	c := m.call
	c.Account, c.Character = p.Account, p.ID
	settle := func(ctx context.Context, result model.Inventory, replayed bool, err error) {
		i.answerTo(
			ctx,
			usedMsg{id: m.id, caller: p, call: c, result: result, replayed: replayed, err: err, done: m.done},
		)
	}
	submitted := i.deps.ItemCalls.Submit(func(ctx context.Context) {
		type used struct {
			inv      model.Inventory
			replayed bool
		}
		u, err := itemCall(ctx, "the potion", func(ctx context.Context) (used, error) {
			inv, replayed, err := i.deps.Potions.Use(ctx, c)
			return used{inv, replayed}, err
		})
		settle(ctx, u.inv, u.replayed, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Inventory{}, false, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
}

// canUse is why the player can't drink the potion now: it isn't one, the player is dead, or it would restore nothing.
func (i *Instance) canUse(p *player, template string) error {
	t, ok := i.data.Item(template)
	switch {
	case !ok || !t.Usable():
		return kernel.ErrNotUsable
	case p.dead:
		return kernel.ErrCharacterDead
	case p.HP >= p.derived.MaxHP:
		return kernel.ErrHPFull
	}
	return nil
}

// settleUse tells the player what the item module took, then restores what the potion does, unless an earlier call under the key already did.
func (i *Instance) settleUse(m usedMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller { // a join again, even through the same connection, starts its own count
		p.itemCalls--
	}
	switch {
	case m.err != nil:
		// A call that fails after the item module took the potion (a timeout, a lost reply) heals nothing, and its retry replays without healing, so the potion is lost; a world-side record of applied keys would be lost on a rejoin, and a key replayed after a map change would heal twice.
		m.done <- m.err
	case !ok:
		m.done <- fmt.Errorf("%w: the character left the map before the potion applied", transient.ErrUnavailable)
	default:
		p.private = append(p.private, model.InventoryChanged{Revision: m.result.Revision, Slots: m.result.Slots})
		if m.replayed { // a retry of a use already applied; healing again would heal for free
			m.done <- nil
			return
		}
		// A player who died while the call was out keeps nothing: the potion was spent when the item module took it, and the dead are not healed. Rare, and simpler than giving it back.
		if p.dead {
			m.done <- kernel.ErrCharacterDead
			return
		}
		i.restore(p, m.call.Template)
		m.done <- nil
	}
}

// restore adds the HP the potion restores, held to the maximum; it rides the Delta and a StatsChanged.
func (i *Instance) restore(p *player, template string) {
	t, _ := i.data.Item(template)
	p.HP = min(p.HP+t.HealHP, p.derived.MaxHP)
	p.changed = true
	p.private = append(p.private, model.StatsChanged{HP: p.HP, MaxHP: p.derived.MaxHP})
}
