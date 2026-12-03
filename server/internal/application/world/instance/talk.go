package instance

import (
	"context"
	"fmt"
	"math"
	"slices"

	"finga/internal/application/world/promotions"
	"finga/internal/application/world/quests"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/nav"
	"finga/pkg/transient"
)

// talkMsg asks for an NPC's dialog; done hears whether it was sent.
type talkMsg struct {
	id   kernel.CharacterID
	conn string
	npc  string
	seq  uint32 // the input the client pressed during
	done chan error
}

func (talkMsg) message() {}

// Talk sends the player the dialog of an NPC within reach on this map, and returns once it is queued.
func (i *Instance) Talk(ctx context.Context, id kernel.CharacterID, conn, npc string, seq uint32) error {
	m := talkMsg{id: id, conn: conn, npc: npc, seq: seq, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

func (i *Instance) talk(m talkMsg) {
	p, err := i.alive(m.id, m.conn)
	if err != nil {
		m.done <- err
		return
	}
	npc, ok := i.reachable(p, m.npc)
	if !ok {
		m.done <- model.ErrNpcOutOfReach
		return
	}
	i.progress(p, gamedata.TalkTo, npc.ID)
	d := quests.Dialog(i.data, npc, i.questsOf(p))
	if offer, ok := promotions.Offer(i.data, npc, i.promotionOf(p)); ok {
		d.Promotion = &offer
	}
	d.Tick = i.tick
	p.private = append(p.private, d)
	m.done <- nil
}

// shopMsg asks for the shop of an NPC within reach; done hears it, or why not.
type shopMsg struct {
	id   kernel.CharacterID
	conn string
	npc  string
	done chan shopAnswer
}

type shopAnswer struct {
	shop model.Shop
	err  error
}

func (shopMsg) message() {}

// Shop is the shop of an NPC within reach of the player on this map: a shop call checks it each time, so a player who walked away is refused, and its stock is the NPC's.
func (i *Instance) Shop(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.Shop, error) {
	m := shopMsg{id: id, conn: conn, npc: npc, done: make(chan shopAnswer, 1)}
	if err := i.post(m); err != nil {
		return model.Shop{}, err
	}
	select {
	case a := <-m.done:
		return a.shop, a.err
	case <-ctx.Done():
		return model.Shop{}, ctx.Err()
	case <-i.stopped:
		return model.Shop{}, model.ErrStopped
	}
}

func (i *Instance) shop(m shopMsg) {
	p, err := i.alive(m.id, m.conn)
	if err != nil {
		m.done <- shopAnswer{err: err}
		return
	}
	npc, ok := i.reachable(p, m.npc)
	if !ok || npc.Shop == nil { // an NPC that keeps no shop is no shopkeeper within reach
		m.done <- shopAnswer{err: model.ErrNpcOutOfReach}
		return
	}
	var shop model.Shop
	for _, id := range append(slices.Clone(npc.Shop.Potions), npc.Shop.Gear...) {
		it, _ := i.data.Item(id)
		shop.Items = append(shop.Items, model.ShopItem{Template: id, Price: it.Price})
	}
	m.done <- shopAnswer{shop: shop}
}

// alive is a living player on this map through conn.
func (i *Instance) alive(id kernel.CharacterID, conn string) (*player, error) {
	p, ok := i.players[id]
	switch {
	case !ok || p.Connection != conn:
		return nil, fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
	case p.dead:
		return nil, model.ErrCharacterDead
	}
	return p, nil
}

// reachable is the NPC named id, if it stands on this map within talk reach of p's middle, in 3D.
func (i *Instance) reachable(p *player, id string) (gamedata.NPC, bool) {
	npc, ok := i.data.NPC(id)
	if !ok || npc.MapID != i.m.ID {
		return gamedata.NPC{}, false
	}
	ground := groundUnder(i.m, i.params, npc.At.X, npc.At.Z, math.Inf(-1))
	across := nav.Distance(nav.Point(npc.At), nav.Point{X: p.state.X, Z: p.state.Z})
	return npc, nav.Length(across, p.state.Y+i.params.Height/2-ground) <= i.data.TalkReach()
}

// questsOf is what the quest rules read of p.
func (i *Instance) questsOf(p *player) quests.Character {
	return quests.Character{Level: p.Level, Class: p.Class, Log: p.Quests}
}
