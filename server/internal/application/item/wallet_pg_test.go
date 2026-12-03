package item_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/shared/kernel"
	"finga/pkg/uuidv7"
)

func (h *harness) gold(key string, amount int64, cause model.GoldCause) application.GoldInput {
	return application.GoldInput{Key: key, Amount: amount, Cause: cause, CauseID: uuidv7.New()}
}

func (h *harness) balance(t *testing.T) int64 {
	t.Helper()
	b, err := h.svc.Balance(context.Background(), h.actor.Character)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A credit is made once per key: a retry gets the stored answer and the balance, and one event, don't double.
func TestACreditIsMadeOncePerKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	in := h.gold(uuidv7.NewString(), 120, model.GoldDrop)
	first, err := h.svc.Credit(ctx, h.actor, in)
	if err != nil || first.Wallet == nil || first.Wallet.Balance != 120 || first.Wallet.Delta != 120 {
		t.Fatalf("credit: %+v, %v", first.Wallet, err)
	}
	if _, err := h.svc.Credit(ctx, h.actor, h.gold(uuidv7.NewString(), 30, model.GoldQuest)); err != nil {
		t.Fatal(err)
	}
	again, err := h.svc.Credit(ctx, h.actor, in)
	if err != nil || again.Wallet == nil || *again.Wallet != *first.Wallet {
		t.Fatalf("the retry: %+v, %v; want the first answer %+v", again.Wallet, err, first.Wallet)
	}
	if got := h.balance(t); got != 150 {
		t.Fatalf("balance %d, want 150: the retry added again", got)
	}
	if n := h.count(t, `SELECT count(*) FROM wallet_events WHERE character_id = $1`, h.actor.Character.String()); n != 2 {
		t.Fatalf("%d events, want 2", n)
	}
	other := in
	other.Amount = 500
	if _, err := h.svc.Credit(ctx, h.actor, other); !errors.Is(err, model.ErrKeyReused) {
		t.Fatalf("the key with another amount: %v, want ErrKeyReused", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// A debit takes what the wallet holds and refuses the rest: nothing changes, no event is written, and the refusal stores no reply, so a retry after a credit goes through.
func TestADebitNeverTakesMoreThanTheWalletHolds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	if _, err := h.svc.Credit(ctx, h.actor, h.gold(uuidv7.NewString(), 100, model.GoldDrop)); err != nil {
		t.Fatal(err)
	}
	big := h.gold(uuidv7.NewString(), 101, model.GoldReset)
	if _, err := h.svc.Debit(ctx, h.actor, big); !errors.Is(err, model.ErrNotEnoughGold) {
		t.Fatalf("a debit of 101 from 100: %v, want ErrNotEnoughGold", err)
	}
	if got := h.balance(t); got != 100 {
		t.Fatalf("balance %d after the refusal, want 100", got)
	}
	if _, err := h.svc.Credit(ctx, h.actor, h.gold(uuidv7.NewString(), 1, model.GoldDrop)); err != nil {
		t.Fatal(err)
	}
	res, err := h.svc.Debit(ctx, h.actor, big)
	if err != nil || res.Wallet.Balance != 0 || res.Wallet.Delta != -101 {
		t.Fatalf("the retry once it holds 101: %+v, %v", res.Wallet, err)
	}
	if n := h.count(t, `SELECT count(*) FROM wallet_events WHERE character_id = $1`, h.actor.Character.String()); n != 3 {
		t.Fatalf("%d events, want 3: two credits and the debit", n)
	}
	if _, err := h.svc.Debit(ctx, h.actor, h.gold(uuidv7.NewString(), 1, model.GoldFee)); !errors.Is(err, model.ErrNotEnoughGold) {
		t.Fatalf("a debit from an empty wallet: %v", err)
	}
	if _, err := h.svc.Debit(ctx, model.Actor{Account: h.actor.Account, Character: kernel.NewCharacterID()}, h.gold(uuidv7.NewString(), 1, model.GoldFee)); !errors.Is(err, model.ErrNotEnoughGold) {
		t.Fatalf("a debit from a character with no wallet: %v", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// Gold moves by a positive whole amount, for a cause the module knows.
func TestGoldRefusesABadAmountOrCause(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	for _, tt := range []struct {
		name string
		in   application.GoldInput
		want error
	}{
		{"zero", h.gold(uuidv7.NewString(), 0, model.GoldDrop), model.ErrBadAmount},
		{"negative", h.gold(uuidv7.NewString(), -5, model.GoldDrop), model.ErrBadAmount},
		{"no cause", h.gold(uuidv7.NewString(), 5, ""), model.ErrBadGoldCause},
		{"an unknown cause", h.gold(uuidv7.NewString(), 5, "loot"), model.ErrBadGoldCause},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := h.svc.Credit(ctx, h.actor, tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("credit: %v, want %v", err, tt.want)
			}
			if _, err := h.svc.Debit(ctx, h.actor, tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("debit: %v, want %v", err, tt.want)
			}
		})
	}
	if got := h.balance(t); got != 0 {
		t.Fatalf("balance %d, want 0", got)
	}
}

// Debits racing on one wallet take turns: of five of 60 from 100, one goes through, and the balance never dips below 0.
func TestDebitsRacingOnOneWalletTakeTurns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	if _, err := h.svc.Credit(ctx, h.actor, h.gold(uuidv7.NewString(), 100, model.GoldDrop)); err != nil {
		t.Fatal(err)
	}
	const n = 5
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { _, errs[i] = h.svc.Debit(ctx, h.actor, h.gold(uuidv7.NewString(), 60, model.GoldShop)) })
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, model.ErrNotEnoughGold):
			t.Fatalf("a debit failed with %v", err)
		}
	}
	if got := h.balance(t); won != 1 || got != 40 {
		t.Fatalf("%d debits went through, balance %d; want one, 40", won, got)
	}
	checkInvariants(t, h.pool, h.data)
}

// A batch of drops takes gold lines beside items in its one transaction: each under its own key, a bad one refused alone, a replayed one answered with its stored balance.
func TestAGoldLineRidesAnAddMany(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	gold1, gold2 := uuidv7.NewString(), uuidv7.NewString()
	drops := []application.AddInput{
		{Key: gold1, Gold: 12, Cause: model.Cause{Type: model.CauseDrop, ID: uuidv7.New()}},
		{Key: uuidv7.NewString(), TemplateID: "red_potion", Quantity: 2, Cause: model.Cause{Type: model.CauseDrop, ID: uuidv7.New()}},
		{Key: gold2, Gold: 8, GoldCause: model.GoldBoss, Cause: model.Cause{Type: model.CauseDrop, ID: uuidv7.New()}},
		{Key: uuidv7.NewString(), Gold: -3, Cause: model.Cause{Type: model.CauseDrop, ID: uuidv7.New()}},
	}
	b, err := h.svc.AddMany(ctx, h.actor, drops)
	if err != nil {
		t.Fatal(err)
	}
	if b.Outcomes[0].Err != nil || b.Outcomes[1].Err != nil || b.Outcomes[2].Err != nil || !errors.Is(b.Outcomes[3].Err, model.ErrBadAmount) {
		t.Fatalf("outcomes %+v", b.Outcomes)
	}
	if got := h.balance(t); got != 20 {
		t.Fatalf("balance %d, want 20", got)
	}
	again, err := h.svc.AddMany(ctx, h.actor, drops[:3])
	if err != nil {
		t.Fatal(err)
	}
	if !again.Outcomes[0].Replayed || again.Outcomes[0].Result.Wallet == nil || again.Outcomes[0].Result.Wallet.Balance != 12 || !again.Outcomes[2].Replayed {
		t.Fatalf("the retry's outcomes %+v; want the first answers", again.Outcomes)
	}
	if got := h.balance(t); got != 20 {
		t.Fatalf("balance %d after the retry, want 20", got)
	}
	if n := h.count(t, `SELECT count(*) FROM wallet_events WHERE character_id = $1 AND cause_type = 'boss'`, h.actor.Character.String()); n != 1 {
		t.Fatalf("%d boss events, want 1", n)
	}
	checkInvariants(t, h.pool, h.data)
}

// The database refuses gold made or destroyed by the wrong cause, whatever the module asks.
func TestTheDatabaseHoldsGoldToItsCauses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	insert := `INSERT INTO wallet_events (character_id, delta, balance_after, cause_type, occurred_at, created_at, updated_at) VALUES ($1, $2, 10, $3, now(), now(), now())`
	for _, tt := range []struct {
		delta int64
		cause string
		ok    bool
	}{
		{5, "drop", true}, {5, "boss", true}, {5, "market", true}, {-5, "reset", true}, {-5, "fee", true}, {-5, "trade", true},
		{5, "fee", false}, {5, "reset", false}, {-5, "drop", false}, {-5, "quest", false}, {-5, "boss", false}, {5, "loot", false}, {0, "drop", false},
	} {
		_, err := h.pool.Exec(ctx, insert, uuid.UUID(h.actor.Character), tt.delta, tt.cause)
		if (err == nil) != tt.ok {
			t.Errorf("an event of %d for %q: %v, want accepted %v", tt.delta, tt.cause, err, tt.ok)
		}
	}
}
