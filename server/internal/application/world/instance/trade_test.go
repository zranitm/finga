package instance_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/holds"
	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// fakeTrading is the item module's side of a trade: what it vouches for an offer, and what it answers a swap, each recorded as it came.
type fakeTrading struct {
	mu      sync.Mutex
	offered [][]model.TradeAsk
	swaps   []model.TradeCall
	items   map[kernel.ItemID]model.TradeItem
	gold    int64
	traded  model.Traded
	swapErr error
	lose    int           // the swaps whose answer is lost: each commits, then answers unavailable
	gate    chan struct{} // when set, a swap waits for it to close
}

func (f *fakeTrading) Offered(
	_ context.Context,
	_ kernel.CharacterID,
	asked []model.TradeAsk,
	gold int64,
) ([]model.TradeItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offered = append(f.offered, asked)
	if gold > f.gold {
		return nil, kernel.ErrNotEnoughGold
	}
	var out []model.TradeItem
	for _, a := range asked {
		it, ok := f.items[a.Item]
		if !ok {
			return nil, kernel.ErrItemNotFound
		}
		it.Quantity = a.Quantity
		out = append(out, it)
	}
	return out, nil
}

func (f *fakeTrading) Swap(ctx context.Context, c model.TradeCall) (model.Traded, error) {
	f.mu.Lock()
	f.swaps = append(f.swaps, c)
	gate := f.gate
	lost := f.lose > 0
	if lost {
		f.lose--
	}
	f.mu.Unlock()
	if lost {
		return model.Traded{}, transient.ErrUnavailable
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return model.Traded{}, ctx.Err()
		}
	}
	return f.traded, f.swapErr
}

func (f *fakeTrading) swapCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.swaps)
}

// tradeRun is a town with two players side by side, and the trade fake and holds they run on.
type tradeRun struct {
	inst       *instance.Instance
	ann, bob   model.Player
	annS, bobS *worldtest.Sink
	tr         *fakeTrading
	holds      *holds.Holds
	moves      *transferRecorder
	sword      model.TradeItem
}

func newTradeRun(t *testing.T) *tradeRun {
	t.Helper()
	data := worldtest.LoadData(t)
	return newTradeRunOn(t, data, worldtest.Town(data), 0, nil)
}

// newTradeRunOn is a trade run on from, in its channel, Ayla having found the waypoints.
func newTradeRunOn(
	t *testing.T,
	data *gamedata.Data,
	from *gamedata.Map,
	channel int,
	found model.Waypoints,
) *tradeRun {
	t.Helper()
	r := &tradeRun{tr: &fakeTrading{gold: 1000}, holds: holds.New(), moves: &transferRecorder{}}
	r.sword = model.TradeItem{
		ID:          kernel.NewItemID(),
		Template:    "iron_sword",
		Quantity:    1,
		Stats:       &progression.ItemStats{PhysicalAttack: 12},
		Enhancement: 3,
	}
	r.tr.items = map[kernel.ItemID]model.TradeItem{r.sword.ID: r.sword}
	inst, stop := worldtest.RunMap(
		t,
		data,
		from,
		nil,
		worldtest.Options{
			Trading:            r.tr,
			Holds:              r.holds,
			Transfer:           r.moves,
			ItemCalls:          runningPool(t),
			CheckpointInterval: time.Hour,
			Channel:            channel,
		},
	)
	t.Cleanup(stop)
	r.inst = inst
	r.ann, r.bob = worldtest.NewPlayer(
		"Ayla",
		from.PlayerSpawn.X,
		from.PlayerSpawn.Z,
	), worldtest.NewPlayer(
		"Bruno",
		from.PlayerSpawn.X,
		from.PlayerSpawn.Z,
	)
	r.ann.Connection, r.bob.Connection = "c1", "c2"
	r.ann.Waypoints = found
	sinks := joinAll(t, inst, r.ann, r.bob)
	r.annS, r.bobS = sinks[r.ann.ID], sinks[r.bob.ID]
	tick(2)
	return r
}

func (r *tradeRun) act(p model.Player, a model.TradeAct) error {
	done := asyncErr(func() error { return r.inst.Trade(context.Background(), p.ID, p.Connection, a) })
	tick(3)
	err := <-done
	synctest.Wait() // the tick that answered goes on to tell the sinks
	return err
}

// invited is the trade Ayla opened with Bruno, and accepted by him.
func (r *tradeRun) open(t *testing.T) uuid.UUID {
	t.Helper()
	if err := r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID}); err != nil {
		t.Fatal(err)
	}
	invites := eventsOf[model.TradeInvited](r.bobS)
	id := invites[len(invites)-1].Trade
	if err := r.act(r.bob, model.TradeAct{Kind: model.TradeRespond, Trade: id, Accept: true}); err != nil {
		t.Fatal(err)
	}
	return id
}

func lastTradeState(s *worldtest.Sink) model.TradeState {
	st := eventsOf[model.TradeState](s)
	return st[len(st)-1]
}

// A trade runs from the invite to the swap: the invited hears of it, both see every change, the offered items are held while it's open, and the swap goes to the item module as both sides offered, once both confirmed; each then has the slots and the gold it changed, and hears it ended done.
func TestATradeRunsFromTheInviteToTheSwap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		r.tr.traded = model.Traded{Sides: [2]model.ShopResult{
			{
				Items:  model.Inventory{Revision: 5, Slots: []model.Slot{{Tab: "equip", Slot: 0}}},
				Wallet: &model.Wallet{Balance: 750, Delta: -250, Revision: 11},
			},
			{
				Items:  model.Inventory{Revision: 9, Slots: []model.Slot{{Tab: "equip", Slot: 4}}},
				Wallet: &model.Wallet{Balance: 1250, Delta: 250, Revision: 12},
			},
		}}
		id := r.open(t)
		if inv := eventsOf[model.TradeInvited](
			r.bobS,
		); len(inv) != 1 || inv[0].From != r.ann.ID || inv[0].Name != "Ayla" || inv[0].Expires == 0 ||
			len(eventsOf[model.TradeInvited](r.annS)) != 0 {
			t.Fatalf("invites %+v", inv)
		}
		if st := lastTradeState(
			r.annS,
		); !st.Open || st.Sides[0].Character != r.ann.ID || st.Sides[0].Name != "Ayla" ||
			st.Sides[1].Name != "Bruno" {
			t.Fatalf("state %+v; want it open, Ayla's side first", st)
		}
		if err := r.act(
			r.ann,
			model.TradeAct{
				Kind:  model.TradeSet,
				Trade: id,
				Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}},
				Gold:  250,
			},
		); err != nil {
			t.Fatal(err)
		}
		st := lastTradeState(r.bobS)
		if len(st.Sides[0].Items) != 1 || st.Sides[0].Items[0].Template != "iron_sword" ||
			st.Sides[0].Items[0].Enhancement != 3 ||
			st.Sides[0].Gold != 250 {
			t.Fatalf("Bruno sees %+v; want Ayla's offer with its template and level", st.Sides[0])
		}
		if !r.holds.Any(r.ann.ID, r.sword.ID) || r.holds.Any(r.bob.ID, r.sword.ID) {
			t.Fatal("the offered sword isn't held by Ayla alone")
		}
		for _, p := range []model.Player{r.ann, r.bob} {
			if err := r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id}); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeConfirm, Trade: id},
		); err != nil ||
			r.tr.swapCount() != 0 {
			t.Fatalf("the first confirm: %v, %d swaps; want none yet", err, r.tr.swapCount())
		}
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeConfirm, Trade: id}); err != nil {
			t.Fatal(err)
		}
		if len(r.tr.swaps) != 1 {
			t.Fatalf("%d swaps", len(r.tr.swaps))
		}
		sw := r.tr.swaps[0]
		if sw.Key != id.String() || sw.Gave[0].Character != r.ann.ID || sw.Gave[0].Account != r.ann.Account ||
			sw.Gave[0].Gold != 250 ||
			len(sw.Gave[0].Items) != 1 ||
			sw.Gave[0].Items[0] != (model.TradeAsk{Item: r.sword.ID, Quantity: 1}) ||
			sw.Gave[1].Character != r.bob.ID ||
			len(sw.Gave[1].Items) != 0 {
			t.Fatalf("swap %+v", sw)
		}
		for k, s := range []*worldtest.Sink{r.annS, r.bobS} {
			inv, wallet := eventsOf[model.InventoryChanged](s), eventsOf[model.WalletChanged](s)
			want := r.tr.traded.Sides[k]
			if len(inv) != 1 || inv[0].Revision != want.Items.Revision || len(wallet) != 1 ||
				wallet[0].Balance != want.Wallet.Balance ||
				wallet[0].Delta != want.Wallet.Delta ||
				wallet[0].Cause != "trade" ||
				wallet[0].Revision != want.Wallet.Revision {
				t.Errorf("side %d: inventory %+v, wallet %+v; want %+v", k, inv, wallet, want)
			}
			if end := worldtest.TicksTradeEnded(
				s,
			); len(end) != 1 || end[0].Reason != model.TradeDone ||
				end[0].Trade != id {
				t.Errorf("side %d: ended %+v; want done", k, end)
			}
		}
		if r.holds.Any(r.ann.ID, r.sword.ID) {
			t.Fatal("the sword is still held after the swap")
		}
		if err := r.act(r.ann, model.TradeAct{Kind: model.TradeCancel, Trade: id}); !errors.Is(err, kernel.ErrNoTrade) {
			t.Fatalf("a message to the finished trade: %v; want ErrNoTrade", err)
		}
	})
}

// What can't start a trade is refused, and nothing is sent: oneself, a player who isn't there, a trade already open or waiting on either side.
func TestATradeStartsOnlyBetweenTwoFreePlayersOnTheMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		data := worldtest.LoadData(t)
		cy := atSpawn(data, "Cy")
		cy.Connection = "c3"
		joinAll(t, r.inst, cy)
		tick(2)
		for name, c := range map[string]struct {
			by     model.Player
			target kernel.CharacterID
			want   error
		}{
			"oneself":      {r.ann, r.ann.ID, kernel.ErrTradeNobody},
			"a stranger":   {r.ann, kernel.NewCharacterID(), kernel.ErrTradeNobody},
			"a wrong conn": {model.Player{ID: r.ann.ID, Connection: "nope"}, r.bob.ID, nil},
		} {
			err := r.act(c.by, model.TradeAct{Kind: model.TradeInvite, Target: c.target})
			if c.want != nil && !errors.Is(err, c.want) || c.want == nil && err == nil {
				t.Errorf("%s: %v; want %v", name, err, c.want)
			}
		}
		if err := r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID}); err != nil {
			t.Fatal(err)
		}
		for name, c := range map[string]struct {
			by     model.Player
			target kernel.CharacterID
		}{"the inviter again": {r.ann, cy.ID}, "the invited inviting": {r.bob, cy.ID}, "a third inviting the invited": {cy, r.bob.ID}, "a third inviting the inviter": {cy, r.ann.ID}} {
			if err := r.act(
				c.by,
				model.TradeAct{Kind: model.TradeInvite, Target: c.target},
			); !errors.Is(err, kernel.ErrTradeBusy) &&
				!errors.Is(err, kernel.ErrTradeNobody) {
				t.Errorf("%s: %v; want a refusal", name, err)
			}
		}
		if n := len(
			eventsOf[model.TradeInvited](r.bobS),
		) + len(
			eventsOf[model.TradeInvited](r.annS),
		) + len(
			eventsOf[model.TradeInvited](joinSinkOf(t, r)),
		); n != 1 {
			t.Errorf("%d invites went out; want the one", n)
		}
	})
}

// joinSinkOf is a sink nobody reads, for the third player of a test that only counts what the first two heard.
func joinSinkOf(*testing.T, *tradeRun) *worldtest.Sink { return &worldtest.Sink{} }

// Players out of reach can't start a trade, and one who walks out of it ends an open one for both.
func TestPlayersApartCantTradeAndWalkingAwayEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		reach := worldtest.LoadData(t).Economy().Trade.Reach
		seq := worldtest.Walk(r.inst, r.bob.ID, 1, sim.Input{Right: true}, 1)
		seq = walkToX(r.inst, r.bobS, r.bob.ID, seq, r.bob.X+reach+4, 0.5)
		tick(2)
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID},
		); !errors.Is(
			err,
			kernel.ErrTradeApart,
		) {
			t.Fatalf("an invite across %.0f+ m: %v; want ErrTradeApart", reach, err)
		}
		seq = walkToX(r.inst, r.bobS, r.bob.ID, seq, r.bob.X+2, 0.5)
		tick(2)
		id := r.open(t)
		walkToX(r.inst, r.bobS, r.bob.ID, seq, r.bob.X+reach+4, 0.5)
		tick(3)
		for _, s := range []*worldtest.Sink{r.annS, r.bobS} {
			if end := worldtest.TicksTradeEnded(
				s,
			); len(end) != 1 || end[0].Reason != model.TradeApart ||
				end[0].Trade != id {
				t.Errorf("ended %+v; want apart", end)
			}
		}
	})
}

// An offer's every change unlocks both sides, and a confirm waits for both locks; a stranger's message does nothing.
func TestAnOfferChangeUnlocksBothAndAConfirmWaitsForBothLocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		id := r.open(t)
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeConfirm, Trade: id},
		); !errors.Is(
			err,
			kernel.ErrTradeOrder,
		) {
			t.Fatalf("a confirm before any lock: %v", err)
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeLock, Trade: id})
		_ = r.act(r.bob, model.TradeAct{Kind: model.TradeLock, Trade: id})
		if st := lastTradeState(r.bobS); !st.Sides[0].Locked || !st.Sides[1].Locked {
			t.Fatalf("state %+v; want both locked", st)
		}
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeSet, Trade: id, Gold: 5}); err != nil {
			t.Fatal(err)
		}
		if st := lastTradeState(r.annS); st.Sides[0].Locked || st.Sides[1].Locked || st.Sides[1].Gold != 5 {
			t.Fatalf("state %+v; want both unlocked at 5 gold", st)
		}
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeConfirm, Trade: id},
		); !errors.Is(
			err,
			kernel.ErrTradeOrder,
		) {
			t.Fatalf("a confirm after the change: %v", err)
		}
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeLock, Trade: uuidv7.New()},
		); !errors.Is(
			err,
			kernel.ErrNoTrade,
		) {
			t.Fatalf("a lock on another trade: %v", err)
		}
		for name, a := range map[string]model.TradeAct{
			"too many items":            {Kind: model.TradeSet, Trade: id, Items: make([]model.TradeAsk, 9)},
			"gold the wallet lacks":     {Kind: model.TradeSet, Trade: id, Gold: 5000},
			"an item that isn't theirs": {Kind: model.TradeSet, Trade: id, Items: []model.TradeAsk{{Item: kernel.NewItemID(), Quantity: 1}}},
		} {
			want := kernel.ErrTradeBadOffer
			switch name {
			case "gold the wallet lacks":
				want = kernel.ErrNotEnoughGold
			case "an item that isn't theirs":
				want = kernel.ErrItemNotFound
			}
			if err := r.act(r.ann, a); !errors.Is(err, want) {
				t.Errorf("%s: %v; want %v", name, err, want)
			}
		}
	})
}

// An invite ends with nothing swapped when declined, cancelled, or left unanswered past its life; either player cancelling an open trade ends it for both; and every end frees what was held.
func TestATradeEndsWhenDeclinedCancelledOrLapsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		ended := func(s *worldtest.Sink, why model.TradeEnd, n int) {
			t.Helper()
			end := worldtest.TicksTradeEnded(s)
			if len(end) != n || end[n-1].Reason != why {
				t.Fatalf("ended %+v; want %d, the last %s", end, n, why)
			}
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID})
		id := eventsOf[model.TradeInvited](r.bobS)[0].Trade
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeRespond, Trade: id, Accept: true},
		); !errors.Is(
			err,
			kernel.ErrNoTrade,
		) {
			t.Fatalf("the inviter accepting: %v", err)
		}
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeRespond, Trade: id}); err != nil {
			t.Fatal(err)
		}
		ended(r.annS, model.TradeCancelled, 1)
		ended(r.bobS, model.TradeCancelled, 1)

		_ = r.act(r.bob, model.TradeAct{Kind: model.TradeInvite, Target: r.ann.ID})
		time.Sleep(worldtest.LoadData(t).Economy().Trade.Invite + time.Second)
		synctest.Wait()
		ended(r.annS, model.TradeExpired, 2)
		ended(r.bobS, model.TradeExpired, 2)

		id = r.open(t)
		_ = r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeSet, Trade: id, Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}}},
		)
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeCancel, Trade: id}); err != nil {
			t.Fatal(err)
		}
		ended(r.annS, model.TradeCancelled, 3)
		ended(r.bobS, model.TradeCancelled, 3)
		if r.holds.Any(r.ann.ID, r.sword.ID) {
			t.Fatal("the sword is held after the cancel")
		}
		if r.tr.swapCount() != 0 {
			t.Fatal("something swapped")
		}
		if err := r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID}); err != nil {
			t.Fatalf("a new invite after the ends: %v", err)
		}
	})
}

// A player leaving the map ends the trade for the one who stays, and frees what was held.
func TestALeavingPlayerEndsTheTrade(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		id := r.open(t)
		_ = r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeSet, Trade: id, Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}}},
		)
		done := make(chan struct{})
		if err := r.inst.Leave(r.ann.ID, "c1", done); err != nil {
			t.Fatal(err)
		}
		tick(2)
		if end := worldtest.TicksTradeEnded(r.bobS); len(end) != 1 || end[0].Reason != model.TradeLeft {
			t.Fatalf("ended %+v; want left", end)
		}
		if r.holds.Any(r.ann.ID, r.sword.ID) {
			t.Fatal("the sword is held after Ayla left")
		}
	})
}

// A player teleported out of a trade, to another map or another channel, hears it ended left before the map changes, the other side hears it the same tick, and the holds are free.
func TestATeleportingPlayerEndsTheTradeBeforeTheMapChanges(t *testing.T) {
	for _, c := range []struct {
		name     string
		from     string
		channel  int
		waypoint string
	}{
		{"to another map", "town", 0, "palmwater"},
		{"to another channel", "test_region", 2, "west"},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := worldtest.LoadData(t)
				from := worldtest.Town(data)
				if c.from != "town" {
					from, _ = data.Map(c.from)
				}
				r := newTradeRunOn(t, data, from, c.channel, model.Waypoints{c.waypoint: time.Now()})
				id := r.open(t)
				_ = r.act(
					r.ann,
					model.TradeAct{
						Kind:  model.TradeSet,
						Trade: id,
						Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}},
					},
				)
				if !r.holds.Any(r.ann.ID, r.sword.ID) {
					t.Fatal("the sword isn't held in the open trade")
				}
				done := teleportAsync(r.inst, r.ann.ID, c.waypoint, 0)
				tick(1)
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				tick(channelTicks(data))
				ended, moved := -1, -1
				for k, e := range r.annS.All() {
					switch e.(type) {
					case model.TradeEnded:
						ended = k
					case model.Teleport:
						moved = k
					}
				}
				if ended < 0 || moved < 0 || ended > moved {
					t.Fatalf(
						"Ayla's events: the trade ended at %d, the teleport at %d; want it ended first",
						ended,
						moved,
					)
				}
				if end := worldtest.TicksTradeEnded(r.annS); len(end) != 1 || end[0].Reason != model.TradeLeft {
					t.Fatalf("Ayla's ends %+v; want one, left", end)
				}
				mine, theirs := worldtest.TicksTradeEnded(r.annS), worldtest.TicksTradeEnded(r.bobS)
				if len(theirs) != 1 || theirs[0].Reason != model.TradeLeft || theirs[0].Tick != mine[0].Tick {
					t.Fatalf("Bruno's ends %+v; want one, left, on Ayla's tick %d", theirs, mine[0].Tick)
				}
				if r.holds.Any(r.ann.ID, r.sword.ID) {
					t.Fatal("the sword is held after Ayla left")
				}
				if r.moves.mu.Lock(); len(r.moves.dests) != 1 {
					t.Fatalf("handed off %+v; want one", r.moves.dests)
				}
				r.moves.mu.Unlock()
			})
		})
	}
}

// A swap the item module refuses leaves the trade open and unlocked, the confirmer hears why, and both see the state again.
func TestARefusedSwapLeavesTheTradeOpenAndUnlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		r.tr.swapErr = kernel.ErrNotEnoughGold
		id := r.open(t)
		for _, p := range []model.Player{r.ann, r.bob} {
			_ = r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id})
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeConfirm, Trade: id})
		if err := r.act(
			r.bob,
			model.TradeAct{Kind: model.TradeConfirm, Trade: id},
		); !errors.Is(
			err,
			kernel.ErrNotEnoughGold,
		) {
			t.Fatalf("the confirm: %v; want the item module's refusal", err)
		}
		for _, s := range []*worldtest.Sink{r.annS, r.bobS} {
			if st := lastTradeState(
				s,
			); !st.Open || st.Sides[0].Locked || st.Sides[1].Locked || st.Sides[0].Confirmed ||
				st.Sides[1].Confirmed {
				t.Fatalf("state %+v; want open and unlocked", st)
			}
			if len(worldtest.TicksTradeEnded(s)) != 0 || len(eventsOf[model.WalletChanged](s)) != 0 {
				t.Fatal("the refusal told of an end or of gold")
			}
		}
		r.tr.swapErr = nil
		for _, p := range []model.Player{r.ann, r.bob} {
			_ = r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id})
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeConfirm, Trade: id})
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeConfirm, Trade: id}); err != nil {
			t.Fatalf("the retry: %v", err)
		}
		if len(worldtest.TicksTradeEnded(r.annS)) != 1 {
			t.Fatal("the retried swap didn't end the trade")
		}
	})
}

// A swap refused for one side's room or gold tells both players, in the same state, whose it was and what they lack; the confirmer, who may be the other side, is not told it was theirs. The trade stays open and unlocked.
func TestARefusedSwapNamesWhoseProblemItWasToBothPlayers(t *testing.T) {
	for name, c := range map[string]struct {
		cause error
		want  model.TradeRefusalReason
	}{
		"an Equip tab full": {kernel.ErrEquipTabFull, model.RefusedEquipTabFull},
		"a Use tab full":    {kernel.ErrUseTabFull, model.RefusedUseTabFull},
		"an Etc tab full":   {kernel.ErrEtcTabFull, model.RefusedEtcTabFull},
		"too little gold":   {kernel.ErrNotEnoughGold, model.RefusedNotEnoughGold},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newTradeRun(t)
				r.tr.swapErr = &kernel.Lacks{
					Character: r.ann.ID,
					Err:       c.cause,
				} // Ayla's problem, and Bruno confirms last
				id := r.open(t)
				for _, p := range []model.Player{r.ann, r.bob} {
					_ = r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id})
				}
				_ = r.act(r.ann, model.TradeAct{Kind: model.TradeConfirm, Trade: id})
				if err := r.act(r.bob, model.TradeAct{Kind: model.TradeConfirm, Trade: id}); err != nil {
					t.Fatalf("the confirmer is told %v; the state tells both, so the confirm answers well", err)
				}
				for who, s := range map[string]*worldtest.Sink{"Ayla": r.annS, "Bruno": r.bobS} {
					st := lastTradeState(s)
					if st.Refused == nil || st.Refused.Character != r.ann.ID || st.Refused.Reason != c.want {
						t.Errorf("%s was sent refused %+v; want Ayla's, %s", who, st.Refused, c.want)
					}
					if !st.Open || st.Sides[0].Locked || st.Sides[1].Locked {
						t.Errorf("%s: state %+v; want open and unlocked", who, st)
					}
				}
				_ = r.act(r.ann, model.TradeAct{Kind: model.TradeLock, Trade: id}) // the next state carries no refusal
				if st := lastTradeState(r.bobS); st.Refused != nil {
					t.Errorf("a later state still names %+v", st.Refused)
				}
			})
		})
	}
}

// While the swap runs in the item module, nothing else touches the trade: a cancel, an offer or a leave waits out its answer; the swap still applies.
func TestWhileTheSwapRunsTheTradeCantBeCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		r.tr.gate = make(chan struct{})
		id := r.open(t)
		for _, p := range []model.Player{r.ann, r.bob} {
			_ = r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id})
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeConfirm, Trade: id})
		last := asyncErr(func() error {
			return r.inst.Trade(
				context.Background(),
				r.bob.ID,
				"c2",
				model.TradeAct{Kind: model.TradeConfirm, Trade: id},
			)
		})
		tick(3)
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeCancel, Trade: id},
		); !errors.Is(
			err,
			kernel.ErrTradeBusy,
		) {
			t.Fatalf("a cancel during the swap: %v; want ErrTradeBusy", err)
		}
		close(r.tr.gate)
		tick(3)
		if err := <-last; err != nil {
			t.Fatal(err)
		}
		synctest.Wait() // the tick that answered goes on to tell the sinks
		if end := worldtest.TicksTradeEnded(r.annS); len(end) != 1 || end[0].Reason != model.TradeDone {
			t.Fatalf("ended %+v; want done", end)
		}
	})
}

// An offered item can't be worn, used, sold or listed while its trade is open.
func TestAnOfferedItemIsRefusedElsewhereInTheMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		id := r.open(t)
		_ = r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeSet, Trade: id, Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}}},
		)
		done := asyncErr(
			func() error { return r.inst.Equip(context.Background(), r.ann.ID, "c1", "k-e", r.sword.ID, "weapon") },
		)
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrItemHeld) {
			t.Fatalf("an equip of the offered sword: %v; want ErrItemHeld", err)
		}
		done = asyncErr(func() error {
			return r.inst.UseItem(context.Background(), r.ann.ID, "c1", "k-u", r.sword.ID, "red_potion")
		})
		tick(3)
		if err := <-done; !errors.Is(err, kernel.ErrItemHeld) {
			t.Fatalf("a use of the offered item: %v; want ErrItemHeld", err)
		}
	})
}

// A swap whose answer is lost (the item module may have committed it) stays out, both sides locked and confirmed, and goes again unchanged: the replay's answer is the trade's end, once, with each side's slots and gold and the holds freed; the players never see it unlocked or refused.
func TestASwapWhoseAnswerIsLostIsSentAgainAndEndsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		r.tr.lose = 2
		r.tr.gate = make(
			chan struct{},
		) // the swap that goes through waits here, so the trade stays pending as long as the test says
		r.tr.traded = model.Traded{Sides: [2]model.ShopResult{
			{
				Items:  model.Inventory{Revision: 5, Slots: []model.Slot{{Tab: "equip", Slot: 0}}},
				Wallet: &model.Wallet{Balance: 750, Delta: -250, Revision: 11},
			},
			{
				Items:  model.Inventory{Revision: 9, Slots: []model.Slot{{Tab: "equip", Slot: 4}}},
				Wallet: &model.Wallet{Balance: 1250, Delta: 250, Revision: 12},
			},
		}}
		id := r.open(t)
		_ = r.act(
			r.ann,
			model.TradeAct{
				Kind:  model.TradeSet,
				Trade: id,
				Items: []model.TradeAsk{{Item: r.sword.ID, Quantity: 1}},
				Gold:  250,
			},
		)
		for _, p := range []model.Player{r.ann, r.bob} {
			_ = r.act(p, model.TradeAct{Kind: model.TradeLock, Trade: id})
		}
		_ = r.act(r.ann, model.TradeAct{Kind: model.TradeConfirm, Trade: id})
		states := len(eventsOf[model.TradeState](r.annS))
		done := asyncErr(func() error {
			return r.inst.Trade(
				context.Background(),
				r.bob.ID,
				"c2",
				model.TradeAct{Kind: model.TradeConfirm, Trade: id},
			)
		})
		for range 100 { // a lost answer costs the map its tick; judged by the swaps made, not the ticks passed
			if r.tr.swapCount() == 3 {
				break
			}
			tick(1)
		}
		if r.tr.swapCount() != 3 {
			t.Fatalf("%d swaps; want the one and two more", r.tr.swapCount())
		}
		if len(worldtest.TicksTradeEnded(r.annS)) != 0 || r.holds.Any(r.ann.ID, r.sword.ID) == false {
			t.Fatal("the trade ended or freed its items before the swap had an answer")
		}
		close(r.tr.gate) // the third swap, held at the gate, is answered
		synctest.Wait()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		synctest.Wait() // the tick that answered goes on to tell the sinks, before the test reads them
		if r.tr.swapCount() != 3 {
			t.Fatalf("%d swaps; want the one and two more", r.tr.swapCount())
		}
		for k, sw := range r.tr.swaps {
			if k > 0 &&
				(sw.Key != r.tr.swaps[0].Key || sw.Gave[0].Gold != r.tr.swaps[0].Gave[0].Gold || len(sw.Gave[0].Items) != 1) {
				t.Fatalf("swap %d was %+v; want the first call again", k, sw)
			}
		}
		for k, s := range []*worldtest.Sink{r.annS, r.bobS} {
			if end := worldtest.TicksTradeEnded(s); len(end) != 1 || end[0].Reason != model.TradeDone {
				t.Errorf("side %d: ended %+v; want done once", k, end)
			}
			if inv, w := eventsOf[model.InventoryChanged](
				s,
			), eventsOf[model.WalletChanged](
				s,
			); len(inv) != 1 ||
				len(w) != 1 {
				t.Errorf("side %d: %d inventory and %d wallet changes; want one each", k, len(inv), len(w))
			}
		}
		for _, st := range eventsOf[model.TradeState](r.annS)[states:] {
			if !st.Sides[0].Locked || !st.Sides[1].Locked {
				t.Fatalf("the trade was shown unlocked while its swap was out: %+v", st)
			}
		}
		if r.holds.Any(r.ann.ID, r.sword.ID) {
			t.Fatal("the sword is held after the trade ended")
		}
	})
}

// The invited hears of an unopened trade by its invite alone, and the state only once they accept: a state before it opens a window with nothing to answer in, and the invite could never be accepted.
func TestTheInvitedHearsTheInviteAloneUntilTheyAccept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		if err := r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID}); err != nil {
			t.Fatal(err)
		}
		if got := len(eventsOf[model.TradeInvited](r.bobS)); got != 1 {
			t.Fatalf("%d invites for the invited", got)
		}
		if got := eventsOf[model.TradeState](r.bobS); len(got) != 0 {
			t.Fatalf("the invited heard %d trade states before accepting: %+v", len(got), got)
		}
		if got := eventsOf[model.TradeState](r.annS); len(got) != 1 || got[0].Open {
			t.Fatalf("the inviter's states %+v; want the one, unopened", got)
		}
		id := eventsOf[model.TradeInvited](r.bobS)[0].Trade
		if err := r.act(r.bob, model.TradeAct{Kind: model.TradeRespond, Trade: id, Accept: true}); err != nil {
			t.Fatal(err)
		}
		for name, s := range map[string]*worldtest.Sink{"the inviter": r.annS, "the invited": r.bobS} {
			if st := lastTradeState(s); !st.Open {
				t.Errorf("%s's last state %+v; want it open", name, st)
			}
		}
		if got := eventsOf[model.TradeState](r.bobS); len(got) != 1 {
			t.Errorf("the invited heard %d states; want the open one alone", len(got))
		}
	})
}

// A character whose items are held by a swap still in flight on another map is in no new trade: the new trade's end would clear the holds the swap still needs.
func TestATradeIsRefusedWhileTheCharactersSwapIsPendingElsewhere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTradeRun(t)
		r.holds.Set(r.bob.ID, []kernel.ItemID{kernel.NewItemID()}) // Bruno's swap, on another map
		if err := r.act(
			r.ann,
			model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID},
		); !errors.Is(
			err,
			kernel.ErrTradeBusy,
		) {
			t.Fatalf("an invite to Bruno: %v, want ErrTradeBusy", err)
		}
		r.holds.Clear(r.bob.ID)
		if err := r.act(r.ann, model.TradeAct{Kind: model.TradeInvite, Target: r.bob.ID}); err != nil {
			t.Fatalf("an invite once his swap settled: %v", err)
		}
	})
}
