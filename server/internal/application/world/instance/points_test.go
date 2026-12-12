package instance_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/transient"
)

// atLevel3 is a level 3 warrior in the town holding points, joined through connection c1.
func atLevel3(
	t *testing.T,
	points model.Points,
	hp int,
) (*instance.Instance, *worldtest.Sink, *worldtest.Checkpoints, model.Player) {
	t.Helper()
	return atLevel3With(t, points, hp, worldtest.Options{})
}

// atLevel3With is atLevel3 on a map with opts, whose checkpoints come every hour.
func atLevel3With(
	t *testing.T,
	points model.Points,
	hp int,
	opts worldtest.Options,
) (*instance.Instance, *worldtest.Sink, *worldtest.Checkpoints, model.Player) {
	t.Helper()
	data := worldtest.LoadData(t)
	cps := &worldtest.Checkpoints{}
	opts.CheckpointInterval = time.Hour
	inst, stop := worldtest.Run(t, data, cps, opts)
	t.Cleanup(stop)
	x, z := worldtest.TownSpawn(t, data)
	p := worldtest.NewPlayer("Ayla", x, z)
	p.Level, p.Connection, p.Points, p.HP = 3, "c1", points, hp
	s := join(t, inst, p)
	cps.Drain()
	return inst, s, cps, p
}

// A level 3 warrior's max HP is 60+18×2, plus 2 a STR and 10 a VIT: 180 with the starting 7 STR and 7 VIT.
func TestSpendingPoints(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, s, cps, p := atLevel3(t, model.Points{Unspent: 10}, 100)
		spend := func(conn string, expected int, add gamedata.Stats) error {
			err := inst.SpendPoints(context.Background(), p.ID, conn, expected, add)
			tick(1)
			return err
		}
		for _, c := range []struct {
			name     string
			expected int
			add      gamedata.Stats
			want     error
		}{
			{"a negative stat", 10, gamedata.Stats{STR: -1, VIT: 2}, kernel.ErrBadPoints},
			{"no points at all", 10, gamedata.Stats{}, kernel.ErrBadPoints},
			{"a count already changed", 9, gamedata.Stats{STR: 1}, kernel.ErrPointsChanged},
			{"more than unspent", 10, gamedata.Stats{STR: 6, AGI: 5}, kernel.ErrNotEnoughPoints},
		} {
			if err := spend("c1", c.expected, c.add); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		if got := eventsOf[model.StatsChanged](s); len(got) != 0 || len(cps.Drain()) != 0 {
			t.Fatalf("refusals changed stats %+v or saved", got)
		}

		if err := spend("c1", 10, gamedata.Stats{STR: 4, VIT: 2}); err != nil {
			t.Fatal(err)
		}
		want := model.Points{Spent: gamedata.Stats{STR: 4, VIT: 2}, Unspent: 4}
		changed := eventsOf[model.StatsChanged](s)
		if len(changed) != 1 || changed[0].Sheet == nil || changed[0].Sheet.Points != want ||
			changed[0].Sheet.Primary != (gamedata.Stats{STR: 11, DEX: 7, INT: 7, AGI: 7, VIT: 9}) ||
			changed[0].MaxHP != 208 {
			t.Fatalf("stats changed %+v; want 4 more STR and 2 more VIT, 208 max HP", changed)
		}
		if saved := cps.Drain(); len(saved) != 1 || saved[0].Points != want {
			t.Fatalf("checkpoints %+v; want the spend saved at once", saved)
		}
		if v, _ := s.Own(p.ID); v.MaxHP != 208 || v.HP > 101 {
			t.Fatalf("view %+v; want the new max HP to everyone, and HP not refilled", v)
		}
		if err := spend("c2", 4, gamedata.Stats{STR: 1}); !errors.Is(err, transient.ErrUnavailable) {
			t.Fatalf("through another connection: %v", err)
		}
	})
}

// The free reset returns every point the levels earned, once; HP falls to a lower maximum.
func TestResettingPoints(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, s, cps, p := atLevel3(t, model.Points{Spent: gamedata.Stats{VIT: 8}, Unspent: 2}, 300)
		reset := func(expected int) error {
			err := inst.ResetPoints(context.Background(), p.ID, "c1", expected)
			tick(1)
			return err
		}
		if err := reset(1); !errors.Is(err, kernel.ErrPointsChanged) {
			t.Fatalf("a changed count: %v", err)
		}
		if err := reset(2); err != nil {
			t.Fatal(err)
		}
		want := model.Points{Unspent: 10, FreeResetUsed: true}
		changed := eventsOf[model.StatsChanged](s)
		if len(changed) != 1 || changed[0].Sheet == nil || changed[0].Sheet.Points != want || changed[0].MaxHP != 180 ||
			changed[0].HP != 180 {
			t.Fatalf("stats changed %+v; want every point unspent and HP down to 180", changed)
		}
		if saved := cps.Drain(); len(saved) != 1 || saved[0].Points != want || saved[0].HP != 180 {
			t.Fatalf("checkpoints %+v; want the reset saved at once", saved)
		}
	})
}

// fakeWallet is the item module's wallet: it takes what it holds and refuses the rest, holds each charge under its key, answers a key it holds with the charge it made, as the real one does, and refuses a key used for another amount.
type fakeWallet struct {
	mu      sync.Mutex
	balance int64
	calls   []model.DebitCall
	held    map[uuid.UUID]model.DebitCall
	paid    map[uuid.UUID]model.Wallet
	gate    chan struct{} // when set, each charge waits for it to close
}

func (f *fakeWallet) Debit(ctx context.Context, c model.DebitCall) (model.Wallet, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return model.Wallet{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	if before, ok := f.held[c.Key]; ok {
		if before.Amount != c.Amount {
			return model.Wallet{}, kernel.ErrIdempotencyKeyReused
		}
		return f.paid[c.Key], nil
	}
	if f.balance < c.Amount {
		return model.Wallet{}, kernel.ErrNotEnoughGold
	}
	f.balance -= c.Amount
	if f.held == nil {
		f.held, f.paid = map[uuid.UUID]model.DebitCall{}, map[uuid.UUID]model.Wallet{}
	}
	f.held[c.Key], f.paid[c.Key] = c, model.Wallet{Balance: f.balance, Delta: -c.Amount}
	return f.paid[c.Key], nil
}

func (f *fakeWallet) Charged(
	_ context.Context,
	_ kernel.CharacterID,
	_ string,
	key uuid.UUID,
) (model.Wallet, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w, ok := f.paid[key]
	return w, ok, nil
}

func (f *fakeWallet) made() []model.DebitCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// charges is how many charges the wallet took, each key once.
func (f *fakeWallet) charges() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.held)
}

// After the free reset, a reset costs the character's level times the rate in gold: the wallet is charged under a key, then the reset applies; a wallet that can't cover it, or a count that changed, changes nothing.
func TestAResetAfterTheFreeOneCostsGold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wallet := &fakeWallet{balance: 1000}
		inst, s, cps, p := atLevel3With(
			t,
			model.Points{Spent: gamedata.Stats{VIT: 8}, Unspent: 2, FreeResetUsed: true},
			300,
			worldtest.Options{Wallet: wallet, ItemCalls: runningPool(t)},
		)
		reset := func(expected int) error {
			done := make(chan error, 1)
			go func() { done <- inst.ResetPoints(context.Background(), p.ID, "c1", expected) }()
			tick(3)
			return <-done
		}
		if err := reset(1); !errors.Is(err, kernel.ErrPointsChanged) || len(wallet.made()) != 0 {
			t.Fatalf("a changed count: %v after %d charges; want refused with no charge", err, len(wallet.made()))
		}
		cost := int64(3 * worldtest.LoadData(t).Economy().Gold.Reset)
		wallet.balance = cost - 1
		if err := reset(2); !errors.Is(err, kernel.ErrNotEnoughGold) {
			t.Fatalf("a wallet short of the cost: %v", err)
		}
		if got := eventsOf[model.StatsChanged](s); len(got) != 0 {
			t.Fatalf("stats changed %+v by a refused reset", got)
		}
		wallet.balance = 1000
		if err := reset(2); err != nil {
			t.Fatal(err)
		}
		calls := wallet.made()
		if len(calls) != 2 || calls[1].Amount != cost || calls[1].Cause != "reset" ||
			calls[1].Key != calls[1].CauseID ||
			calls[1].Key != model.ResetKey(p.ID, 1) ||
			calls[1].Character != p.ID {
			t.Fatalf("charges %+v; want the second, of %d for a reset, under the first paid reset's key", calls, cost)
		}
		told := eventsOf[model.WalletChanged](s)
		if len(told) != 1 || told[0].Balance != 1000-cost || told[0].Delta != -cost || told[0].Cause != "reset" {
			t.Fatalf("wallet events %+v; want the reset's cost told", told)
		}
		want := model.Points{Unspent: 10, FreeResetUsed: true, PaidResets: 1}
		if changed := eventsOf[model.StatsChanged](
			s,
		); len(changed) != 1 || changed[0].Sheet == nil ||
			changed[0].Sheet.Points != want {
			t.Fatalf("stats changed %+v; want every point unspent, the reset counted", changed)
		}
		if saved := cps.Drain(); len(saved) != 1 || saved[0].Points != want {
			t.Fatalf("checkpoints %+v; want the reset saved at once", saved)
		}
	})
}

// A player who leaves between the charge and its answer loses nothing: the charge is held once under its key, and the join that follows, which finds it by the key, applies the reset and counts it, so the next press is charged again under the next key.
func TestAChargeThePlayerLeftBeforeItsAnswerIsAppliedAtTheNextJoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wallet := &fakeWallet{balance: 1000, gate: make(chan struct{})}
		inst, _, _, p := atLevel3With(
			t,
			model.Points{Spent: gamedata.Stats{VIT: 8}, Unspent: 2, FreeResetUsed: true},
			300,
			worldtest.Options{Wallet: wallet, ItemCalls: runningPool(t)},
		)
		done := make(chan error, 1)
		go func() { done <- inst.ResetPoints(context.Background(), p.ID, "c1", 2) }()
		tick(1)
		_ = inst.Leave(p.ID, "", nil)
		tick(1)
		close(wallet.gate)
		tick(3)
		if err := <-done; !errors.Is(err, transient.ErrUnavailable) {
			t.Fatalf("a reset answered after the player left: %v", err)
		}
		key := model.ResetKey(p.ID, 1)
		charge, found, _ := wallet.Charged(context.Background(), p.ID, "reset", key)
		if !found || wallet.charges() != 1 || charge.Delta != -300 {
			t.Fatalf(
				"charges %d, found %v %+v; want the one charge held under the first key",
				wallet.charges(),
				found,
				charge,
			)
		}
		// the world's join finds the charge by its key and hands it to the map's join
		rejoin := p
		rejoin.Points = model.Points{Spent: gamedata.Stats{VIT: 8}, Unspent: 2, FreeResetUsed: true}
		rejoin.ResetPaid = &charge
		rejoin.Connection = "c2"
		cps := &worldtest.Checkpoints{}
		inst2, stop := worldtest.Run(
			t,
			worldtest.LoadData(t),
			cps,
			worldtest.Options{Wallet: wallet, ItemCalls: runningPool(t), CheckpointInterval: time.Hour},
		)
		defer stop()
		s := join(t, inst2, rejoin)
		want := model.Points{Unspent: 10, FreeResetUsed: true, PaidResets: 1}
		if saved := cps.Drain(); len(saved) != 1 || saved[0].Points != want {
			t.Fatalf("checkpoints %+v; want the reset applied and counted at the join", saved)
		}
		if told := eventsOf[model.WalletChanged](
			s,
		); len(told) != 1 || told[0].Delta != -300 ||
			told[0].Cause != "reset" {
			t.Fatalf("wallet events %+v", told)
		}
	})
}

// A reset pressed again after a try-again, when its charge was made at another cost (the level rose in between), is not charged twice: the wallet refuses the key's reuse, the world finds the charge it holds, and the reset applies on that.
func TestAChargeMadeAtAnotherCostIsFoundNotTakenAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wallet := &fakeWallet{balance: 1000}
		inst, s, _, p := atLevel3With(
			t,
			model.Points{Spent: gamedata.Stats{VIT: 8}, Unspent: 2, FreeResetUsed: true},
			300,
			worldtest.Options{Wallet: wallet, ItemCalls: runningPool(t)},
		)
		key := model.ResetKey(p.ID, 1)
		wallet.held = map[uuid.UUID]model.DebitCall{key: {Key: key, Amount: 200}} // charged at level 2
		wallet.paid = map[uuid.UUID]model.Wallet{key: {Balance: 800, Delta: -200}}
		done := make(chan error, 1)
		go func() { done <- inst.ResetPoints(context.Background(), p.ID, "c1", 2) }()
		tick(3)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if wallet.charges() != 1 {
			t.Fatalf("%d charges; want the one made before", wallet.charges())
		}
		if told := eventsOf[model.WalletChanged](s); len(told) != 1 || told[0].Delta != -200 {
			t.Fatalf("wallet events %+v; want the held charge's", told)
		}
	})
}

// requiring is the game data with one item needing stats, which items.yaml may not have.
type requiring struct {
	*gamedata.Data
	item  string
	needs gamedata.Stats
}

func (r requiring) Item(id string) (gamedata.Item, bool) {
	it, ok := r.Data.Item(id)
	if id == r.item {
		it.Requires = r.needs
	}
	return it, ok
}

// A worn item below its requirements stays worn and adds nothing; the own stats alone decide, so another item's STR never unlocks it.
func TestStatsOfCountsOnlyTheWornItemsWhoseRequirementsAreMet(t *testing.T) {
	data := worldtest.LoadData(t)
	content := requiring{data, "wooden_sword", gamedata.Stats{STR: 10}}
	warrior, _ := data.Class(kernel.Class("warrior"))
	worn := model.Worn{Items: []model.WornItem{
		{Template: "wooden_sword", Stats: progression.ItemStats{PhysicalAttack: 10}},
		{Template: "leather_cap", Stats: progression.ItemStats{STR: 5, MaxHP: 30}},
		{Template: "no_such_item", Stats: progression.ItemStats{MaxHP: 1000}},
	}}
	short := instance.StatsOf(
		content,
		warrior,
		3,
		model.Points{Spent: gamedata.Stats{STR: 2}},
		model.Skills{},
		worn,
		progression.ItemStats{},
		worldtest.TickInterval,
	)
	if w := short.Sheet.DerivedWorn; w.PhysicalAttack != 5*1.5 || short.Own.STR != 9 ||
		short.Sheet.PrimaryWorn.STR != 5 {
		t.Fatalf("own STR 9 and the cap's 5: worn share %+v, own %+v; want the sword left out", w, short.Own)
	}
	met := instance.StatsOf(
		content,
		warrior,
		3,
		model.Points{Spent: gamedata.Stats{STR: 3}},
		model.Skills{},
		worn,
		progression.ItemStats{},
		worldtest.TickInterval,
	)
	if w := met.Sheet.DerivedWorn; w.PhysicalAttack != 10+5*1.5 || met.Derived.MaxHP != short.Derived.MaxHP+2 {
		t.Fatalf("own STR 10: worn share %+v; want the sword counted", w)
	}
	if met.Sheet.Points != (model.Points{Spent: gamedata.Stats{STR: 3}}) {
		t.Fatalf("sheet points %+v", met.Sheet.Points)
	}
}

// enhancement.md section 5: a worn weapon's enhancement adds its share of the attack it rolled, rounded down, to the stats; armour and a weapon with none add nothing.
func TestStatsOfAddsAWornWeaponsEnhancementToItsAttack(t *testing.T) {
	data := worldtest.LoadData(t)
	warrior, _ := data.Class(kernel.Class("warrior"))
	mage, _ := data.Class(kernel.Class("magician"))
	of := func(class gamedata.Class, level int, w model.WornItem) progression.Derived {
		s := instance.StatsOf(
			data,
			class,
			3,
			model.Points{},
			model.Skills{},
			model.Worn{Items: []model.WornItem{w}},
			progression.ItemStats{},
			worldtest.TickInterval,
		)
		return s.Sheet.DerivedWorn
	}
	sword := func(level int) model.WornItem {
		return model.WornItem{
			Template:    "wooden_sword",
			Stats:       progression.ItemStats{PhysicalAttack: 100},
			Enhancement: level,
		}
	}
	base := of(warrior, 3, sword(0)).PhysicalAttack
	for level, want := range map[int]int{1: 3, 5: 15, 10: 35, 15: 65} {
		if got := of(warrior, 3, sword(level)).PhysicalAttack - base; got != float64(want) {
			t.Errorf("+%d adds %v to a rolled 100; want %d", level, got, want)
		}
	}
	if got := of(
		warrior,
		3,
		model.WornItem{Template: "wooden_sword", Stats: progression.ItemStats{PhysicalAttack: 17}, Enhancement: 3},
	).PhysicalAttack - 17; got != 1 {
		t.Errorf("+3 adds %v to a rolled 17; want 9%% rounded down to 1", got)
	}
	staff := model.WornItem{Template: "oak_wand", Stats: progression.ItemStats{MagicAttack: 40}, Enhancement: 15}
	if got := of(mage, 3, staff).MagicAttack; got != 40+26 {
		t.Errorf("a +15 staff rolled 40 has magic attack %v; want 66", got)
	}
	cap := model.WornItem{Template: "leather_cap", Stats: progression.ItemStats{MaxHP: 30}, Enhancement: 15}
	if got, plain := of(
		warrior,
		3,
		cap,
	), of(
		warrior,
		3,
		model.WornItem{Template: "leather_cap", Stats: progression.ItemStats{MaxHP: 30}},
	); got != plain {
		t.Errorf("an enhanced cap counts %+v; want what a plain one does, %+v", got, plain)
	}
}
