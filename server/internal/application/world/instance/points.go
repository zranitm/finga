package instance

import (
	"context"
	"errors"
	"fmt"
	"math"

	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/transient"
)

// paidMsg is the item module's answer to a stat reset's charge.
type paidMsg struct {
	id     kernel.CharacterID
	caller *player // only as who called, never read here
	wallet model.Wallet
	err    error
	done   chan error
}

func (m paidMsg) apply(i *Instance) {
	i.settleReset(m)
}

// pointsMsg asks to spend points or, with spend nil, to reset them; done hears the outcome once it applies.
type pointsMsg struct {
	id       kernel.CharacterID
	conn     string
	expected int // the unspent count the client saw
	spend    *gamedata.Stats
	done     chan error
}

func (m pointsMsg) apply(i *Instance) {
	if !i.refused(m.done) {
		i.settlePoints(m)
	}
}

// SpendPoints adds points to the player's stats out of their unspent ones, if expected is still that count, and returns once the new stats apply.
func (i *Instance) SpendPoints(
	ctx context.Context,
	id kernel.CharacterID,
	conn string,
	expected int,
	points gamedata.Stats,
) error {
	m := pointsMsg{id: id, conn: conn, expected: expected, spend: &points, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// ResetPoints returns every spent point to unspent, with the free reset or, once it is used, for gold, if expected is still the unspent count, and returns once the new stats apply.
func (i *Instance) ResetPoints(ctx context.Context, id kernel.CharacterID, conn string, expected int) error {
	m := pointsMsg{id: id, conn: conn, expected: expected, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// settlePoints spends or resets on the tick, then re-derives, tells the player and saves at once.
func (i *Instance) settlePoints(m pointsMsg) {
	p, ok := i.players[m.id]
	if !ok || p.Connection != m.conn {
		m.done <- fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
		return
	}
	var err error
	if m.spend == nil && p.Points.FreeResetUsed {
		i.chargeReset(p, m)
		return
	}
	if m.spend != nil {
		p.Points, err = spend(p.Points, m.expected, *m.spend)
	} else {
		p.Points, err = reset(p.Points, m.expected, i.data.StatRules().PointsPerLevel*(p.Level-1))
	}
	if err != nil {
		m.done <- err
		return
	}
	i.restat(p)
	i.checkpoint(p)
	m.done <- nil
}

// resetCost is the gold a reset after the free one takes: the character's level times the rate.
func (i *Instance) resetCost(p *player) int64 {
	return int64(math.Round(float64(i.data.Economy().Gold.Reset * float64(p.Level))))
}

// chargeReset has a worker take the reset's gold from the wallet, under a key of its own so a retried call takes it once; the answer applies the reset on the tick.
func (i *Instance) chargeReset(p *player, m pointsMsg) {
	switch {
	case m.expected != p.Points.Unspent:
		m.done <- kernel.ErrPointsChanged
		return
	case p.paying:
		m.done <- fmt.Errorf("%w: a reset is being paid for", transient.ErrUnavailable)
		return
	}
	key := model.ResetKey(p.ID, p.Points.PaidResets+1)
	call := model.DebitCall{
		Account:   p.Account,
		Character: p.ID,
		Key:       key,
		Amount:    i.resetCost(p),
		Cause:     "reset",
		CauseID:   key,
	}
	settle := func(ctx context.Context, wallet model.Wallet, err error) {
		i.answerTo(ctx, paidMsg{id: call.Character, caller: p, wallet: wallet, err: err, done: m.done})
	}
	submitted := i.deps.ItemCalls.Submit(func(ctx context.Context) {
		who := []any{"character_id", call.Character, "amount", call.Amount}
		wallet, _, err := retried(
			ctx,
			i.log,
			"reset's charge",
			who,
			func(ctx context.Context) (model.Wallet, error) { return i.deps.Wallet.Debit(ctx, call) },
		)
		if errors.Is(
			err,
			kernel.ErrIdempotencyKeyReused,
		) { // this reset was charged before, at another cost, and never applied: the charge it holds is the one to apply
			if held, found, lookErr := i.deps.Wallet.Charged(
				ctx,
				call.Character,
				call.Cause,
				call.Key,
			); lookErr == nil &&
				found {
				wallet, err = held, nil
			}
		}
		settle(ctx, wallet, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Wallet{}, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
	p.paying = true
}

// settleReset applies a paid reset on the tick: every point the levels earned is unspent again, and the player hears of the gold it took. A refused charge, the wallet short of the cost, changed nothing.
func (i *Instance) settleReset(m paidMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller {
		p.itemCalls--
		p.paying = false
	}
	switch {
	case m.err != nil:
		m.done <- m.err
		return
	case !ok:
		i.log.Warn(
			"a reset was paid for but its character left the map before it applied; the next join applies it",
			"character_id",
			m.id,
			"balance",
			m.wallet.Balance,
			"delta",
			m.wallet.Delta,
		)
		m.done <- fmt.Errorf("%w: the character left the map before the reset applied", transient.ErrUnavailable)
		return
	}
	i.applyPaidReset(p, m.wallet)
	m.done <- nil
}

// applyPaidReset gives back every point the levels earned for a charge the item module holds, and counts it so the next reset's charge has a key of its own; the player hears of the gold it took, and the checkpoint saves at once.
func (i *Instance) applyPaidReset(p *player, charge model.Wallet) {
	p.Points = model.Points{
		Unspent:       i.data.StatRules().PointsPerLevel * (p.Level - 1),
		FreeResetUsed: true,
		PaidResets:    p.Points.PaidResets + 1,
	}
	p.private = append(
		p.private,
		model.WalletChanged{Balance: charge.Balance, Delta: charge.Delta, Cause: "reset", Revision: charge.Revision},
	)
	i.restat(p)
	i.checkpoint(p)
}

// spend moves points from unspent into the stats; none negative, at least one, out of the count the client saw.
func spend(pts model.Points, expected int, add gamedata.Stats) (model.Points, error) {
	switch {
	case add.STR < 0 || add.DEX < 0 || add.INT < 0 || add.AGI < 0 || add.VIT < 0 || add.Total() == 0:
		return pts, kernel.ErrBadPoints
	case expected != pts.Unspent:
		return pts, kernel.ErrPointsChanged
	case add.Total() > pts.Unspent:
		return pts, kernel.ErrNotEnoughPoints
	}
	pts.Spent = progression.AddStats(pts.Spent, add)
	pts.Unspent -= add.Total()
	return pts, nil
}

// reset uses the free reset: every point the levels earned is unspent again.
func reset(pts model.Points, expected, earned int) (model.Points, error) {
	switch {
	case pts.FreeResetUsed:
		return pts, kernel.ErrNoFreeReset
	case expected != pts.Unspent:
		return pts, kernel.ErrPointsChanged
	}
	return model.Points{Unspent: earned, FreeResetUsed: true}, nil
}
