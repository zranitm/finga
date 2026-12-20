package item_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/uuidv7"
)

func (h *harness) gold(key string, amount int64, cause model.GoldCause) application.GoldRequest {
	return application.GoldRequest{Key: asKey(key), Amount: amount, Cause: cause, CauseID: uuidv7.New()}
}

// credit puts gold in the wallet as a gold line of a batch does, and answers that line's outcome.
func (h *harness) credit(t *testing.T, in application.GoldRequest) application.DropOutcome {
	t.Helper()
	b, err := h.svc.AddMany(
		context.Background(),
		h.actor,
		[]application.AddRequest{
			{
				Key:       in.Key,
				Gold:      in.Amount,
				GoldCause: in.Cause,
				Cause:     application.Cause{Type: application.CauseDrop, ID: in.CauseID},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return b.Outcomes[0]
}

// credited is credit, refused by nothing.
func (h *harness) credited(t *testing.T, amount int64, cause model.GoldCause) application.DropOutcome {
	t.Helper()
	out := h.credit(t, h.gold(uuidv7.NewString(), amount, cause))
	if out.Err != nil {
		t.Fatalf("credit of %d for %s: %v", amount, cause, out.Err)
	}
	return out
}

func (h *harness) balance(t *testing.T) int64 {
	t.Helper()
	var b int64
	if err := h.pool.QueryRow(context.Background(), `SELECT coalesce((SELECT balance FROM wallets WHERE character_id = $1), 0)`, uuid.UUID(h.actor.Character)).
		Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

// A credit is made once per key: a retry gets the stored answer and the balance, and one event, don't double.
func TestACreditIsMadeOncePerKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in := h.gold(uuidv7.NewString(), 120, model.GoldDrop)
	first := h.credit(t, in)
	if first.Err != nil || first.Wallet == nil || first.Wallet.Balance != 120 || first.Wallet.Delta != 120 {
		t.Fatalf("credit: %+v", first)
	}
	h.credited(t, 30, model.GoldQuest)
	again := h.credit(t, in)
	if again.Err != nil || !again.Replayed || again.Wallet == nil || *again.Wallet != *first.Wallet {
		t.Fatalf("the retry: %+v; want the first answer %+v", again, first.Wallet)
	}
	if got := h.balance(t); got != 150 {
		t.Fatalf("balance %d, want 150: the retry added again", got)
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM wallet_events WHERE character_id = $1`,
		uuid.UUID(h.actor.Character),
	); n != 2 {
		t.Fatalf("%d events, want 2", n)
	}
	other := in
	other.Amount = 500
	if out := h.credit(t, other); !errors.Is(out.Err, kernel.ErrIdempotencyKeyReused) {
		t.Fatalf("the key with another amount: %v, want ErrKeyReused", out.Err)
	}
	checkInvariants(t, h.pool, h.data)
}

// A debit takes what the wallet holds and refuses the rest: nothing changes, no event is written, and the refusal stores no reply, so a retry after a credit goes through.
func TestADebitNeverTakesMoreThanTheWalletHolds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.credited(t, 100, model.GoldDrop)
	big := h.gold(uuidv7.NewString(), 101, model.GoldReset)
	if _, err := h.svc.Debit(ctx, h.actor, big); !errors.Is(err, kernel.ErrNotEnoughGold) {
		t.Fatalf("a debit of 101 from 100: %v, want ErrNotEnoughGold", err)
	}
	if got := h.balance(t); got != 100 {
		t.Fatalf("balance %d after the refusal, want 100", got)
	}
	h.credited(t, 1, model.GoldDrop)
	res, err := h.svc.Debit(ctx, h.actor, big)
	if err != nil || res.Wallet.Balance != 0 || res.Wallet.Delta != -101 {
		t.Fatalf("the retry once it holds 101: %+v, %v", res.Wallet, err)
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM wallet_events WHERE character_id = $1`,
		uuid.UUID(h.actor.Character),
	); n != 3 {
		t.Fatalf("%d events, want 3: two credits and the debit", n)
	}
	if _, err := h.svc.Debit(
		ctx,
		h.actor,
		h.gold(uuidv7.NewString(), 1, model.GoldFee),
	); !errors.Is(
		err,
		kernel.ErrNotEnoughGold,
	) {
		t.Fatalf("a debit from an empty wallet: %v", err)
	}
	if _, err := h.svc.Debit(
		ctx,
		model.Actor{Account: h.actor.Account, Character: kernel.NewCharacterID()},
		h.gold(uuidv7.NewString(), 1, model.GoldFee),
	); !errors.Is(
		err,
		kernel.ErrNotEnoughGold,
	) {
		t.Fatalf("a debit from a character with no wallet: %v", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// Gold moves by a positive whole amount, for a cause its direction takes: a gold line is a credit, which makes gold for a drop, a quest, a boss's box or a shop, and a debit destroys it for a shop, a reset or the fee.
func TestGoldRefusesABadAmountOrCause(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	for _, tt := range []struct {
		name          string
		amount        int64
		cause         model.GoldCause
		credit, debit error
	}{
		{"zero", 0, model.GoldShop, kernel.ErrBadAmount, kernel.ErrBadAmount},
		{"negative", -5, model.GoldShop, kernel.ErrBadAmount, kernel.ErrBadAmount},
		{"no cause, a drop's for a gold line", 5, "", nil, kernel.ErrBadGoldCause},
		{"an unknown cause", 5, "loot", kernel.ErrBadGoldCause, kernel.ErrBadGoldCause},
		{"the fee, which only destroys", 5, model.GoldFee, kernel.ErrBadGoldCause, nil},
		{"a reset, which only destroys", 5, model.GoldReset, kernel.ErrBadGoldCause, nil},
		{"a drop, which only makes", 5, model.GoldDrop, nil, kernel.ErrBadGoldCause},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if out := h.credit(
				t,
				h.gold(uuidv7.NewString(), tt.amount, tt.cause),
			); !errors.Is(out.Err, tt.credit) ||
				(tt.credit == nil && out.Err != nil) {
				t.Fatalf("a gold line: %v, want %v", out.Err, tt.credit)
			}
			h.credited(t, 10, model.GoldDrop) // so a debit that passes the rules has gold to take
			_, err := h.svc.Debit(ctx, h.actor, h.gold(uuidv7.NewString(), tt.amount, tt.cause))
			if tt.debit == nil && err != nil || tt.debit != nil && !errors.Is(err, tt.debit) {
				t.Fatalf("debit: %v, want %v", err, tt.debit)
			}
		})
	}
}

// Debits racing on one wallet take turns: of five of 60 from 100, one goes through, and the balance never dips below 0.
func TestDebitsRacingOnOneWalletTakeTurns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.credited(t, 100, model.GoldDrop)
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
		case !errors.Is(err, kernel.ErrNotEnoughGold):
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
	drops := []application.AddRequest{
		{Key: gold1, Gold: 12, Cause: application.Cause{Type: application.CauseDrop, ID: uuidv7.New()}},
		{
			Key:        uuidv7.NewString(),
			TemplateID: "red_potion",
			Quantity:   2,
			Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
		},
		{
			Key:       gold2,
			Gold:      8,
			GoldCause: model.GoldBoss,
			Cause:     application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
		},
		{Key: uuidv7.NewString(), Gold: -3, Cause: application.Cause{Type: application.CauseDrop, ID: uuidv7.New()}},
	}
	b, err := h.svc.AddMany(ctx, h.actor, drops)
	if err != nil {
		t.Fatal(err)
	}
	if b.Outcomes[0].Err != nil || b.Outcomes[1].Err != nil || b.Outcomes[2].Err != nil ||
		!errors.Is(b.Outcomes[3].Err, kernel.ErrBadAmount) {
		t.Fatalf("outcomes %+v", b.Outcomes)
	}
	if got := h.balance(t); got != 20 {
		t.Fatalf("balance %d, want 20", got)
	}
	again, err := h.svc.AddMany(ctx, h.actor, drops[:3])
	if err != nil {
		t.Fatal(err)
	}
	if !again.Outcomes[0].Replayed || again.Outcomes[0].Result.Wallet == nil ||
		again.Outcomes[0].Result.Wallet.Balance != 12 ||
		!again.Outcomes[2].Replayed {
		t.Fatalf("the retry's outcomes %+v; want the first answers", again.Outcomes)
	}
	if got := h.balance(t); got != 20 {
		t.Fatalf("balance %d after the retry, want 20", got)
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM wallet_events WHERE character_id = $1 AND cause_type = 'boss'`,
		uuid.UUID(h.actor.Character),
	); n != 1 {
		t.Fatalf("%d boss events, want 1", n)
	}
	checkInvariants(t, h.pool, h.data)
}

// A hand-in credits its quest's gold in its own transaction, under the hand-in's ID: a repeat of the completion gets the stored reply and pays nothing more, and the next completion pays again.
func TestAHandInCreditsItsGoldOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	in := application.HandInRequest{Quest: "errand", Completion: 1, Gold: 80}
	first, err := h.svc.HandIn(ctx, h.actor, in)
	if err != nil || first.Wallet == nil || first.Wallet.Balance != 80 || first.Wallet.Delta != 80 {
		t.Fatalf("hand-in: %+v, %v", first.Wallet, err)
	}
	again, err := h.svc.HandIn(ctx, h.actor, in)
	if err != nil || again.Wallet == nil || *again.Wallet != *first.Wallet {
		t.Fatalf("the repeat: %+v, %v; want the stored reply", again.Wallet, err)
	}
	if got := h.balance(t); got != 80 {
		t.Fatalf("balance %d after a repeat, want 80", got)
	}
	var cause string
	var causeID uuid.UUID
	if err := h.pool.QueryRow(ctx, `SELECT cause_type, cause_id FROM wallet_events WHERE character_id = $1`, uuid.UUID(h.actor.Character)).
		Scan(&cause, &causeID); err != nil {
		t.Fatal(err)
	}
	if cause != "quest" || causeID != h.handInID(t, "errand", 1) {
		t.Fatalf("the event is for %s %v; want the quest's hand-in %v", cause, causeID, h.handInID(t, "errand", 1))
	}
	in.Completion = 2
	if res, err := h.svc.HandIn(ctx, h.actor, in); err != nil || res.Wallet.Balance != 160 {
		t.Fatalf("the next completion: %+v, %v; want 160", res.Wallet, err)
	}
	in.Completion, in.Gold = 3, -1
	if _, err := h.svc.HandIn(ctx, h.actor, in); !errors.Is(err, kernel.ErrBadAmount) {
		t.Fatalf("a negative amount: %v", err)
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

// A charge is found by its cause and key: the gold it moved and the balance it left, whichever way it moved; a cause that moved nothing is not found.
func TestAChargeIsFoundByItsCauseID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	credit, debit := h.gold(uuidv7.NewString(), 90, model.GoldQuest), h.gold(uuidv7.NewString(), 40, model.GoldReset)
	if out := h.credit(t, credit); out.Err != nil {
		t.Fatal(out.Err)
	}
	if _, err := h.svc.Debit(ctx, h.actor, debit); err != nil {
		t.Fatal(err)
	}
	got, found, err := h.svc.Charged(ctx, h.actor.Character, model.GoldReset, debit.CauseID)
	if err != nil || !found || got.Balance != 50 || got.Delta != -40 {
		t.Fatalf("the reset's charge: %+v, %v, %v; want -40 leaving 50", got, found, err)
	}
	if got, found, err := h.svc.Charged(
		ctx,
		h.actor.Character,
		model.GoldQuest,
		credit.CauseID,
	); err != nil || !found ||
		got.Delta != 90 {
		t.Fatalf("the quest's credit: %+v, %v, %v", got, found, err)
	}
	if _, found, _ := h.svc.Charged(ctx, h.actor.Character, model.GoldReset, uuidv7.New()); found {
		t.Fatal("a cause that moved nothing was found")
	}
	if _, found, _ := h.svc.Charged(ctx, kernel.NewCharacterID(), model.GoldReset, debit.CauseID); found {
		t.Fatal("another character's wallet was read")
	}
	if _, _, err := h.svc.Charged(
		ctx,
		h.actor.Character,
		"loot",
		debit.CauseID,
	); !errors.Is(
		err,
		kernel.ErrBadGoldCause,
	) {
		t.Fatalf("an unknown cause: %v", err)
	}
}
