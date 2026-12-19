package instance

import (
	"context"
	"fmt"

	"finga/internal/model/kernel"
	model "finga/internal/model/world"
	"finga/pkg/transient"
)

// lookMsg asks to wear a look; done hears the outcome once it applies.
type lookMsg struct {
	id   kernel.CharacterID
	conn string
	call model.LookCall
	done chan error
}

// lookedMsg is the item module's answer, for the tick to apply.
type lookedMsg struct {
	id     kernel.CharacterID
	caller *player // the join that made the call, whose count of calls in flight it ends
	look   model.Look
	err    error
	done   chan error
}

func (m lookMsg) apply(i *Instance) {
	if !i.refused(m.done) {
		i.startLook(m)
	}
}
func (m lookedMsg) apply(i *Instance) {
	i.settleLook(m)
}

// SetLook wears a look, checked by the item module against the account's wardrobe and the player's live class, and returns once everyone sees it.
func (i *Instance) SetLook(ctx context.Context, id kernel.CharacterID, conn, key string, look model.Look) error {
	m := lookMsg{id: id, conn: conn, call: model.LookCall{Key: key, Look: look}, done: make(chan error, 1)}
	return i.askItem(ctx, m, m.done, "a look")
}

// startLook refuses a dead player, one being promoted or one in combat, then hands the call to a worker with the player's live class.
func (i *Instance) startLook(m lookMsg) {
	p, err := i.alive(m.id, m.conn)
	if err == nil && p.promoting {
		err = fmt.Errorf("%w: a promotion is in flight", transient.ErrUnavailable)
	}
	if err == nil && i.inCombat(p) {
		err = kernel.ErrInCombat
	}
	if err != nil {
		m.done <- err
		return
	}
	c := m.call
	c.Account, c.Character, c.Class = p.Account, p.ID, p.Class
	settle := func(ctx context.Context, look model.Look, err error) {
		i.answerTo(ctx, lookedMsg{id: m.id, caller: p, look: look, err: err, done: m.done})
	}
	submitted := i.deps.ItemCalls.Submit("look", func(ctx context.Context) {
		look, err := itemCall(
			ctx,
			"the look",
			func(ctx context.Context) (model.Look, error) { return i.deps.Looks.SetLook(ctx, c) },
		)
		settle(ctx, look, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Look{}, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
	p.looking++
}

// settleLook wears a look newer than the player's, then answers the caller.
func (i *Instance) settleLook(m lookedMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller {
		p.itemCalls--
		p.looking--
	}
	if ok && m.err == nil {
		i.wear(p, m.look)
	}
	m.done <- m.err
}

// wear puts on a look newer than the one p shows, which their next view carries.
func (i *Instance) wear(p *player, look model.Look) {
	if look.Revision > p.Look.Revision {
		p.Look = look
		p.changed = true
	}
}
