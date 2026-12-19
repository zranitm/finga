package instance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"finga/internal/model/kernel"
	model "finga/internal/model/world"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// tradeMsg is a player's message about a trade; done hears it once it applies.
type tradeMsg struct {
	id   kernel.CharacterID
	conn string
	act  model.TradeAct
	done chan error
}

// offeredMsg is the item module's answer to what a player asked to offer, which the tick applies.
type offeredMsg struct {
	id     kernel.CharacterID
	caller *player
	run    *tradeRun
	offer  model.TradeOffer
	err    error
	done   chan error
}

// swappedMsg is the item module's answer to a swap, which the tick applies.
type swappedMsg struct {
	run    *tradeRun
	traded model.Traded
	err    error
}

func (m tradeMsg) apply(i *Instance) {
	i.startTrade(m)
}
func (m offeredMsg) apply(i *Instance) {
	i.settleOffered(m)
}
func (m swappedMsg) apply(i *Instance) {
	i.settleSwapped(m)
}

// tradeRun is a trade on this map: the rules' state, and whether its swap runs in the item module.
type tradeRun struct {
	*model.Trade
	swapping bool
	call     model.TradeCall // built once, at the confirm that completed the trade, and sent again unchanged until the item module answers
	callers  [2]*player      // the two players it keeps on the map while the swap is out
	done     chan error      // the confirmer's, answered once the swap has an outcome
	resend   bool            // the swap's last try found every worker busy: the tick sends it again
}

// Trade is a player's message about a trade: an invite, an answer, an offer, a lock, a confirm or a cancel; it returns once it applies. A confirm that finishes the trade waits for the swap.
func (i *Instance) Trade(ctx context.Context, id kernel.CharacterID, conn string, act model.TradeAct) error {
	m := tradeMsg{id: id, conn: conn, act: act, done: make(chan error, 1)}
	return i.askItem(ctx, m, m.done, "a trade")
}

// held is whether p offered any of ids in an open trade.
func (i *Instance) held(p *player, ids ...kernel.ItemID) bool {
	return i.deps.Holds != nil && i.deps.Holds.Any(p.ID, ids...)
}

// startTrade applies one message about a trade, each time checking the player is alive on this map.
func (i *Instance) startTrade(m tradeMsg) {
	p, err := i.alive(m.id, m.conn)
	if err == nil && !i.mode().allows(canTrade) {
		err = kernel.ErrTradeNobody // a match has no trading
	}
	if err != nil {
		m.done <- err
		return
	}
	if m.act.Kind == model.TradeInvite {
		m.done <- i.inviteToTrade(p, m.act.Target)
		return
	}
	run, ok := i.tradeOf(p, m.act.Trade)
	if !ok {
		m.done <- kernel.ErrNoTrade
		return
	}
	if run.swapping {
		m.done <- kernel.ErrTradeBusy // the swap is in the item module's hands
		return
	}
	switch m.act.Kind {
	case model.TradeRespond:
		m.done <- i.answerTrade(run, p, m.act.Accept)
	case model.TradeSet:
		i.askOffer(run, p, m)
	case model.TradeLock:
		err := run.Lock(p.ID)
		if err == nil {
			i.tellTrade(run)
		}
		m.done <- err
	case model.TradeConfirm:
		i.confirmTrade(run, p, m.done)
	case model.TradeCancel:
		i.endTrade(run, model.TradeCancelled)
		m.done <- nil
	default:
		m.done <- kernel.ErrNoTrade
	}
}

// tradeOf is the player's trade, when it is the one named.
func (i *Instance) tradeOf(p *player, id uuid.UUID) (*tradeRun, bool) {
	r := p.trade
	return r, r != nil && r.ID == id
}

// inviteToTrade starts a trade with a player on this map who is alive, out of any trade and near enough; the inviter must be out of combat.
func (i *Instance) inviteToTrade(p *player, target kernel.CharacterID) error {
	q, ok := i.players[target]
	switch {
	case !ok || q == p || q.dead || i.away(target) || i.inCombat(q):
		return kernel.ErrTradeNobody
	case i.inCombat(p):
		return kernel.ErrTradeCombat
	case p.trade != nil || q.trade != nil || i.holding(p) || i.holding(q):
		return kernel.ErrTradeBusy // holds that are not this map's trade's are a swap on another map still in the item module's hands, which a new trade's end would clear
	case !i.near(p, q):
		return kernel.ErrTradeApart
	}
	expires := i.tick + i.ticksFor(i.data.Economy().Trade.Invite)
	run := &tradeRun{Trade: model.Invite(uuidv7.New(), p.ID, q.ID, expires)}
	p.trade, q.trade = run, run
	i.trading.runs = append(i.trading.runs, run)
	i.only(q, i.deps.Push.TradeInvited(model.TradeInvited{Trade: run.ID, From: p.ID, Name: p.Name, Expires: expires}))
	i.tellTrade(run)
	return nil
}

// holding is whether p's items are held, which for a player in no trade here is a trade elsewhere whose swap is in flight.
func (i *Instance) holding(p *player) bool { return i.deps.Holds != nil && i.deps.Holds.Holding(p.ID) }

// near is whether two players stand within a trade's reach, in 3D.
func (i *Instance) near(p, q *player) bool {
	dx, dy, dz := p.state.X-q.state.X, p.state.Y-q.state.Y, p.state.Z-q.state.Z
	return math.Sqrt(dx*dx+dy*dy+dz*dz) <= i.data.Economy().Trade.Reach
}

// answerTrade opens a trade the player was invited to, or ends it unopened.
func (i *Instance) answerTrade(run *tradeRun, p *player, accept bool) error {
	if !accept {
		if run.Index(p.ID) != 1 || run.Open {
			return kernel.ErrNoTrade
		}
		i.endTrade(run, model.TradeCancelled)
		return nil
	}
	if i.holding(p) {
		return kernel.ErrTradeBusy
	}
	if err := run.Accept(p.ID); err != nil {
		return err
	}
	i.tellTrade(run)
	return nil
}

// askOffer has a worker read what the player holds of the items asked, as the other side will see it, then settles it on the tick; the player stays on the map until it settles.
func (i *Instance) askOffer(run *tradeRun, p *player, m tradeMsg) {
	if !run.Open {
		m.done <- kernel.ErrNoTrade
		return
	}
	asked, gold := m.act.Items, m.act.Gold
	if err := model.CheckOffer(asked, gold, i.data.Economy().Trade.Slots); err != nil {
		m.done <- err
		return
	}
	settle := func(ctx context.Context, items []model.TradeItem, err error) {
		i.answerTo(
			ctx,
			offeredMsg{
				id:     p.ID,
				caller: p,
				run:    run,
				offer:  model.TradeOffer{Items: items, Gold: gold},
				err:    err,
				done:   m.done,
			},
		)
	}
	submitted := i.deps.ItemCalls.Submit("trade_offer", func(ctx context.Context) {
		items, err := itemCall(ctx, "the offer", func(ctx context.Context) ([]model.TradeItem, error) {
			return i.deps.Trading.Offered(ctx, p.ID, asked, gold)
		})
		settle(ctx, items, err)
	}, func(ctx context.Context, err error) { settle(ctx, nil, err) })
	if !submitted {
		m.done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
		return
	}
	p.itemCalls++
}

// settleOffered puts an offer the item module vouched for in its trade, unlocking both sides, and holds its items; an offer for a trade that ended, or whose swap started meanwhile, is dropped.
func (i *Instance) settleOffered(m offeredMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller {
		p.itemCalls--
	}
	switch {
	case m.err != nil:
		m.done <- m.err
	case !ok || !i.running(m.run) || m.run.swapping:
		m.done <- kernel.ErrNoTrade
	default:
		if err := m.run.Offer(m.id, m.offer); err != nil {
			m.done <- err
			return
		}
		if i.deps.Holds != nil {
			i.deps.Holds.Set(m.id, m.run.Held(m.id))
		}
		i.tellTrade(m.run)
		m.done <- nil
	}
}

// running is whether the trade is still one of this map's.
func (i *Instance) running(run *tradeRun) bool { return slices.Contains(i.trading.runs, run) }

// confirmTrade confirms the player's side; the confirm that completes the trade has a worker run the swap, and its caller hears the outcome.
func (i *Instance) confirmTrade(run *tradeRun, p *player, done chan error) {
	ready, err := run.Confirm(p.ID)
	if err != nil {
		done <- err
		return
	}
	if !ready {
		i.tellTrade(run)
		done <- nil
		return
	}
	sides := [2]*player{i.players[run.Sides[0].Character], i.players[run.Sides[1].Character]}
	if sides[0] == nil || sides[1] == nil {
		i.endTrade(run, model.TradeLeft)
		done <- kernel.ErrNoTrade
		return
	}
	run.call = model.TradeCall{Key: run.ID.String()}
	for k, side := range sides {
		run.call.Gave[k] = model.TradeGiver{Account: side.Account, Character: side.ID, Gold: run.Sides[k].Offer.Gold}
		for _, it := range run.Sides[k].Offer.Items {
			run.call.Gave[k].Items = append(run.call.Gave[k].Items, model.TradeAsk{Item: it.ID, Quantity: it.Quantity})
		}
	}
	run.callers, run.done = sides, done
	run.swapping = true
	if !i.sendSwap(run) {
		run.swapping = false
		run.Unlock()
		i.tellTrade(run)
		done <- fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
	}
}

// sendSwap has a worker make the trade's call, the same call each time: the item module keeps its answer under the trade's key, so a swap that committed before its answer was lost is answered again, never made twice. The players stay on the map until it settles; false when every worker is busy.
func (i *Instance) sendSwap(run *tradeRun) bool {
	call := run.call
	settle := func(ctx context.Context, traded model.Traded, err error) {
		i.answerTo(ctx, swappedMsg{run: run, traded: traded, err: err})
	}
	submitted := i.deps.ItemCalls.Submit("trade_swap", func(ctx context.Context) {
		traded, err := itemCall(
			ctx,
			"the trade",
			func(ctx context.Context) (model.Traded, error) { return i.deps.Trading.Swap(ctx, call) },
		)
		settle(ctx, traded, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.Traded{}, err) })
	if submitted {
		for _, c := range run.callers {
			if p, ok := i.players[c.ID]; ok && p == c {
				p.itemCalls++
			}
		}
	}
	return submitted
}

// unanswered is a swap whose outcome isn't known: the item module may have committed it before the answer was lost, or not yet.
func unanswered(err error) bool {
	return errors.Is(err, transient.ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled)
}

// settleSwapped tells each side what the swap changed and ends the trade; a swap the item module refused leaves the trade open and unlocked, and its confirmer hears why.
func (i *Instance) settleSwapped(m swappedMsg) {
	for _, c := range m.run.callers {
		if p, ok := i.players[c.ID]; ok && p == c {
			p.itemCalls--
		}
	}
	if m.err != nil &&
		unanswered(
			m.err,
		) { // the swap stays out, both sides locked and confirmed, and goes again: its answer is the real one
		m.run.resend = !i.sendSwap(m.run)
		return
	}
	m.run.swapping = false
	if m.err != nil {
		refusal, named := refusalOf(m.err)
		if i.running(m.run) {
			m.run.Unlock()
			i.sendTrade(m.run, refusal)
		}
		if named {
			m.run.done <- nil // both sides hear it in the state, each in their own words
		} else {
			m.run.done <- m.err
		}
		return
	}
	for k, c := range m.run.callers {
		p, ok := i.players[c.ID]
		if !ok {
			continue // the item module took what it took: the next join's Welcome holds it
		}
		res := m.traded.Sides[k]
		if len(res.Items.Slots) > 0 {
			i.only(
				p,
				i.deps.Push.InventoryChanged(
					model.InventoryChanged{Revision: res.Items.Revision, Slots: res.Items.Slots},
				),
			)
		}
		if w := res.Wallet; w != nil {
			i.only(
				p,
				i.deps.Push.WalletChanged(
					model.WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: "trade", Revision: w.Revision},
				),
			)
		}
	}
	i.endTrade(m.run, model.TradeDone)
	m.run.done <- nil
}

// endTrade closes a trade: both players, those still on the map, hear why, and its items are free again.
func (i *Instance) endTrade(run *tradeRun, why model.TradeEnd) {
	if !i.running(run) {
		return
	}
	i.trading.runs = slices.DeleteFunc(i.trading.runs, func(r *tradeRun) bool { return r == run })
	for _, s := range run.Sides {
		if i.deps.Holds != nil {
			i.deps.Holds.Clear(s.Character)
		}
		if p, ok := i.players[s.Character]; ok && p.trade == run {
			p.trade = nil
			i.only(p, i.deps.Push.TradeEnded(model.TradeEnded{Trade: run.ID, Reason: why}))
		}
	}
}

// breakTrade ends the player's trade for why, unless its swap already runs, which the item module finishes.
func (i *Instance) breakTrade(p *player, why model.TradeEnd) {
	if r := p.trade; r != nil && !r.swapping {
		i.endTrade(r, why)
	}
}

// refusalOf is whose problem a refused swap was, when the item module names a side: its tab full or its wallet short.
func refusalOf(err error) (*model.TradeRefusal, bool) {
	lack, ok := errors.AsType[*kernel.Lacks](err)
	if !ok {
		return nil, false
	}
	var why model.TradeRefusalReason
	switch {
	case errors.Is(err, kernel.ErrEquipTabFull):
		why = model.RefusedEquipTabFull
	case errors.Is(err, kernel.ErrUseTabFull):
		why = model.RefusedUseTabFull
	case errors.Is(err, kernel.ErrEtcTabFull):
		why = model.RefusedEtcTabFull
	case errors.Is(err, kernel.ErrNotEnoughGold):
		why = model.RefusedNotEnoughGold
	default:
		return nil, false
	}
	return &model.TradeRefusal{Character: lack.Character, Reason: why}, true
}

// tellTrade sends the trade as it stands to both players on the map; until the invited accepts, to the inviter alone.
func (i *Instance) tellTrade(run *tradeRun) { i.sendTrade(run, nil) }

// sendTrade is tellTrade with the refusal of a swap, which both players are sent with the state.
func (i *Instance) sendTrade(run *tradeRun, refused *model.TradeRefusal) {
	st := model.TradeState{Trade: run.ID, Open: run.Open, Refused: refused}
	for k, s := range run.Sides {
		st.Sides[k] = model.TradeSideView{
			Character: s.Character,
			Items:     s.Offer.Items,
			Gold:      s.Offer.Gold,
			Locked:    s.Locked,
			Confirmed: s.Confirmed,
		}
		if p, ok := i.players[s.Character]; ok {
			st.Sides[k].Name = p.Name
		}
	}
	for k, s := range run.Sides {
		if k == 1 && !run.Open {
			continue // the invited hears of an unopened trade by its invite alone, which is what they answer; the state follows once they accept
		}
		if p, ok := i.players[s.Character]; ok {
			i.only(p, i.deps.Push.TradeState(st))
		}
	}
}

// trading is the trades between a map's players, in the order they began; each player holds the one they are in.
type trading struct{ runs []*tradeRun }

var _ component = (*trading)(nil)

// step ends the trades whose invite lapsed, or whose players moved out of reach.
func (t *trading) step(i *Instance) {
	for _, run := range slices.Clone(t.runs) {
		if run.swapping {
			run.resend = run.resend && !i.sendSwap(run)
			continue
		}
		a, b := i.players[run.Sides[0].Character], i.players[run.Sides[1].Character]
		switch {
		case !run.Open && i.tick >= run.Expires:
			i.endTrade(run, model.TradeExpired)
		case a == nil || b == nil:
			i.endTrade(run, model.TradeLeft)
		case run.Open && !i.near(a, b):
			i.endTrade(run, model.TradeApart)
		}
	}
}
