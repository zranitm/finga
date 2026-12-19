package instance

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"finga/internal/application/world/promotions"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	model "finga/internal/model/world"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// promoteMsg asks to be promoted to the class the NPC trains; done hears the outcome once it applies.
type promoteMsg struct {
	id    kernel.CharacterID
	conn  string
	npc   string
	class kernel.Class
	seq   uint32 // the input the client pressed during
	done  chan error
}

// giftedMsg is the trainer's gift's answer, for the tick to apply the promotion.
type giftedMsg struct {
	id     kernel.CharacterID
	caller *player // the join that made the call, whose count of calls in flight it ends
	npc    string
	class  kernel.Class
	result model.Gift
	err    error
	done   chan error
}

func (m promoteMsg) apply(i *Instance) {
	i.atSeq(m.id, m.seq, func() { i.promote(m) }, func(err error) { m.done <- err })
}
func (m giftedMsg) apply(i *Instance) {
	i.settlePromotion(m)
}

// Promote moves the character to the class the NPC trains, once the trainer's weapon is given, and returns once it applies.
func (i *Instance) Promote(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc string,
	class kernel.Class,
	seq uint32,
) error {
	m := promoteMsg{id: id, conn: conn, npc: npc, class: class, seq: seq, done: make(chan error, 1)}
	return i.askItem(ctx, m, m.done, "a promotion's gifts")
}

// promote checks the promotion can go, then has a worker ask the item module for the trainer's weapon, whose answer the tick applies.
func (i *Instance) promote(m promoteMsg) {
	p, class, err := i.promotable(m.id, m.conn, m.npc, m.class)
	if err == nil && p.promoting {
		err = fmt.Errorf("%w: a promotion is in flight", transient.ErrUnavailable)
	}
	if err == nil && p.looking > 0 {
		err = fmt.Errorf(
			"%w: a look is in flight, checked against the class the promotion would change",
			transient.ErrUnavailable,
		)
	}
	if err != nil {
		m.done <- err
		return
	}
	call := i.giftOf(p, class)
	settle := func(ctx context.Context, result model.Gift, err error) {
		i.answerTo(
			ctx,
			giftedMsg{
				id:     call.Character,
				caller: p,
				npc:    m.npc,
				class:  class.ID,
				result: result,
				err:    err,
				done:   m.done,
			},
		) // p only as who called, never read here
	}
	submitted := i.deps.ItemCalls.Submit("promote", func(ctx context.Context) {
		result, err := i.callGift(ctx, call)
		settle(ctx, result, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Gift{}, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
	p.promoting = true
}

// promotable is the player and the class the NPC within reach promotes them to, or why not: out of reach, not a class the NPC trains or theirs leads to, or a condition unmet.
func (i *Instance) promotable(
	id kernel.CharacterID,
	conn, npcID string,
	to kernel.Class,
) (*player, gamedata.Class, error) {
	p, err := i.alive(id, conn)
	if err != nil {
		return nil, gamedata.Class{}, err
	}
	npc, ok := i.reachable(p, npcID)
	if !ok {
		return nil, gamedata.Class{}, kernel.ErrNpcOutOfReach
	}
	class, err := i.offered(p, npc, to)
	return p, class, err
}

// offered is the class npc promotes p to, when it is to and p meets every condition.
func (i *Instance) offered(p *player, npc gamedata.NPC, to kernel.Class) (gamedata.Class, error) {
	offer, ok := promotions.Offer(i.data, npc, i.promotionOf(p))
	switch {
	case !ok || offer.Class != to:
		return gamedata.Class{}, kernel.ErrNotYourNextClass
	case !offer.Met():
		return gamedata.Class{}, kernel.ErrPromotionConditionsUnmet
	}
	class, _ := i.data.Class(to)
	return class, nil
}

// promotionOf is what the promotion rules read of p.
func (i *Instance) promotionOf(p *player) promotions.Character {
	return promotions.Character{
		Class:  p.Class,
		Level:  p.Level,
		Own:    i.stats(p).Own,
		Skills: p.Skills.Points,
		Log:    p.Quests,
	}
}

// giftOf is the trainer's weapon for p, under a key of the character and class, so a retry, or a promotion again within the item module's key retention (24 h), gives it once. Its roll is the middle of each range, the same on every try.
func (i *Instance) giftOf(p *player, class gamedata.Class) model.GiftCall {
	weapon := class.Promotion.Weapon
	call := model.GiftCall{
		Account:   p.Account,
		Character: p.ID,
		Key:       uuidv7.Derived(uuid.UUID(p.ID), "promotion:"+class.ID.String()),
		Template:  weapon,
		Promotes:  class.ID,
	}
	if tmpl, ok := i.data.Item(weapon); ok {
		roll := progression.Rolled(tmpl.Rolls, func(r gamedata.Range) int { return (r.Min + r.Max) / 2 })
		call.Stats = &roll
	}
	return call
}

// callGift tries the gift as retried does, as a hand-in is.
func (i *Instance) callGift(ctx context.Context, call model.GiftCall) (model.Gift, error) {
	who := []any{"character_id", call.Character, "template_id", call.Template}
	gift, _, err := retried(
		ctx,
		i.log,
		"trainer's gift",
		who,
		func(ctx context.Context) (model.Gift, error) { return i.deps.Gifts.Give(ctx, call) },
	)
	return gift, err
}

// settlePromotion promotes the character on this map, whatever its connection, once the trainer's weapon is theirs, checking again that they still may: alive, and meeting every condition, though they may have stepped away from the trainer. A refusal of the gift changed nothing anywhere; a later one keeps the weapon, and promoting again within the key retention gives no second one.
func (i *Instance) settlePromotion(m giftedMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller {
		p.itemCalls--
		p.promoting = false
	}
	if m.err != nil {
		m.done <- m.err
		return
	}
	if !ok {
		m.done <- fmt.Errorf("%w: the character left the map before the promotion applied; promoting again soon gives no second weapon", transient.ErrUnavailable)
		return
	}
	npc, _ := i.data.NPC(m.npc)
	class, err := i.offered(p, npc, m.class)
	if err == nil && p.dead {
		err = kernel.ErrCharacterDead
	}
	if err != nil {
		m.done <- err
		return
	}
	if len(m.result.Slots) > 0 {
		i.only(
			p,
			i.deps.Push.InventoryChanged(model.InventoryChanged{Revision: m.result.Revision, Slots: m.result.Slots}),
		)
	}
	i.wear(p, m.result.Look) // a weapon look the new class can't hold went with the gift
	i.promoteTo(p, class)
	i.grantFeats(p, func(w gamedata.FeatWhen) bool { return w.Promoted })
	m.done <- nil
}

// promoteTo changes p's class, with its attack and base values; HP is restored to the new maximum, as at a level-up, and the change is saved at once.
func (i *Instance) promoteTo(p *player, class gamedata.Class) {
	p.Class, p.class = class.ID, class
	s := i.stats(p)
	p.derived = s.Derived
	p.HP = p.derived.MaxHP
	p.changed = true
	i.only(
		p,
		i.deps.Push.Promoted(model.Promoted{
			ID: p.ID, Name: p.Name, Class: p.Class, Level: p.Level, Exp: p.Exp, Stats: s.Own,
			HP: p.HP, MaxHP: p.derived.MaxHP, Sheet: s.Sheet,
		}),
	)
	i.tellParty(p, i.m.ID, i.channel)
	i.checkpoint(p)
}
