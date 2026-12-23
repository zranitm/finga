package item_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	application "finga/internal/application/item"
	"finga/internal/infra/repository/item/itemtest"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/uuidv7"
)

// other is a second player: another account and character on the same database.
func (h *harness) other() model.Actor {
	return model.Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
}

// fund gives a player gold, as a drop does.
func (h *harness) fund(t *testing.T, a model.Actor, amount int64) {
	t.Helper()
	b, err := h.svc.AddMany(
		context.Background(),
		a,
		[]application.AddRequest{
			{
				Key:       uuidv7.NewString(),
				Gold:      amount,
				GoldCause: model.GoldDrop,
				Cause:     application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
			},
		},
	)
	if err != nil || b.Outcomes[0].Err != nil {
		t.Fatalf("funding %d: %v, %v", amount, err, b.Outcomes)
	}
}

// goldOf is a player's gold.
func (h *harness) goldOf(t *testing.T, a model.Actor) int64 {
	t.Helper()
	var b int64
	if err := h.pool.QueryRow(context.Background(), `SELECT coalesce((SELECT balance FROM wallets WHERE character_id = $1), 0)`, uuid.UUID(a.Character)).
		Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func (h *harness) give(t *testing.T, a model.Actor, template string, qty int) model.Item {
	t.Helper()
	res, err := h.svc.Add(
		context.Background(),
		a,
		application.AddRequest{
			Key:        uuidv7.NewString(),
			TemplateID: template,
			Quantity:   qty,
			Cause:      application.Cause{Type: application.CauseDrop, ID: uuidv7.New()},
			Stats:      h.roll(template),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return *res.Changed[len(res.Changed)-1].Item
}

func (h *harness) list(a model.Actor, id kernel.ItemID, qty int, price int64) (application.Changes, error) {
	return h.svc.MarketList(
		context.Background(),
		a,
		application.ListRequest{Key: uuidv7.NewString(), ItemID: id, Quantity: qty, Price: price},
	)
}

// mine is the seller's listings as the store keeps them, with the item each holds.
func (h *harness) mine(t *testing.T, a model.Actor) []model.Listing {
	t.Helper()
	l, err := h.store.MyListings(context.Background(), a.Character, h.data.Economy().Market.Page)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (h *harness) buyListing(a model.Actor, id uuid.UUID) (application.Changes, error) {
	return h.svc.MarketBuy(context.Background(), a, application.MarketBuyRequest{Key: uuidv7.NewString(), Listing: id})
}

func (h *harness) heldBy(t *testing.T, a model.Actor, template string) int {
	t.Helper()
	inv, err := h.svc.Inventory(context.Background(), a.Character)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range inv.Items {
		if it.TemplateID == template {
			n += it.Quantity
		}
	}
	return n
}

func (h *harness) locationOf(t *testing.T, id kernel.ItemID) string {
	t.Helper()
	var loc string
	if err := h.pool.QueryRow(context.Background(), `SELECT location FROM items WHERE id = $1`, uuid.UUID(id)).
		Scan(&loc); err != nil {
		t.Fatal(err)
	}
	return loc
}

// Listing takes a whole item out of the inventory into the listed location and keeps one open listing, once per key; a worn item is refused.
func TestAListingTakesTheItemOutOfTheInventoryOncePerKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.give(t, h.actor, "iron_sword", 1)
	key := uuidv7.NewString()
	in := application.ListRequest{Key: asKey(key), ItemID: sword.ID, Quantity: 1, Price: 500}
	first, err := h.svc.MarketList(context.Background(), h.actor, in)
	if err != nil || len(first.Changed) != 1 || first.Changed[0].Item != nil {
		t.Fatalf("the listing: %+v, %v", first.Changed, err)
	}
	if got := h.locationOf(t, sword.ID); got != "listed" || h.heldBy(t, h.actor, "iron_sword") != 0 {
		t.Fatalf("the sword is %s, %d held", got, h.heldBy(t, h.actor, "iron_sword"))
	}
	if _, err := h.svc.MarketList(context.Background(), h.actor, in); err != nil || len(h.mine(t, h.actor)) != 1 {
		t.Fatalf("the retry: %v, %d listings", err, len(h.mine(t, h.actor)))
	}
	l := h.mine(t, h.actor)[0]
	if l.Price != 500 || l.Quantity != 1 || l.Stats == nil || !l.Expires.After(time.Now().Add(6*24*time.Hour)) ||
		l.State != model.ListingOpen {
		t.Fatalf("the listing %+v", l)
	}
	worn := h.give(t, h.actor, "wooden_club", 1)
	if _, err := h.equip(uuidv7.NewString(), worn.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := h.list(h.actor, worn.ID, 1, 10); !errors.Is(err, kernel.ErrItemWorn) {
		t.Fatalf("a worn item: %v, want ErrItemWorn", err)
	}
	if _, err := h.list(h.actor, sword.ID, 1, 10); !errors.Is(err, kernel.ErrItemNotFound) {
		t.Fatalf("an item already listed: %v, want ErrNotFound", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// A part of a stack is listed as an item of its own and the rest stays; a bad price, a bad count and a twenty-first listing are refused.
func TestAPartOfAStackIsListedAndTheRestStays(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	potions := h.give(t, h.actor, "red_potion", 5)
	if _, err := h.list(h.actor, potions.ID, 2, 90); err != nil {
		t.Fatal(err)
	}
	if got := h.heldBy(t, h.actor, "red_potion"); got != 3 {
		t.Fatalf("%d potions held, want the 3 left", got)
	}
	if l := h.mine(t, h.actor)[0]; l.Quantity != 2 || l.Price != 90 {
		t.Fatalf("the listing %+v", l)
	}
	for name, c := range map[string]struct {
		qty   int
		price int64
		want  error
	}{
		"a price of 0":       {1, 0, kernel.ErrBadAmount},
		"a count of 0":       {0, 10, kernel.ErrBadQuantity},
		"more than the held": {4, 10, kernel.ErrBadQuantity},
	} {
		if _, err := h.list(h.actor, potions.ID, c.qty, c.price); !errors.Is(err, c.want) {
			t.Fatalf("%s: %v, want %v", name, err, c.want)
		}
	}
	for i := range 19 { // twenty open in all
		it := h.give(t, h.actor, "wooden_sword", 1)
		if _, err := h.list(h.actor, it.ID, 1, int64(10+i)); err != nil {
			t.Fatalf("listing %d: %v", i+2, err)
		}
	}
	extra := h.give(t, h.actor, "wooden_club", 1)
	if _, err := h.list(h.actor, extra.ID, 1, 10); !errors.Is(err, kernel.ErrTooManyListings) {
		t.Fatalf("a twenty-first: %v, want ErrTooManyListings", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// A buy moves the item with its roll to the buyer, takes the price from them and pays the seller it less the fee, which is destroyed under its own cause; once per key.
func TestABuyPaysTheSellerLessTheFeeAndDestroysTheFee(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	buyer := h.other()
	sword := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, sword.ID, 1, 1000); err != nil {
		t.Fatal(err)
	}
	l := h.mine(t, h.actor)[0]
	h.fund(t, buyer, 1500)
	key := uuidv7.NewString()
	in := application.MarketBuyRequest{Key: asKey(key), Listing: l.ID}
	res, err := h.svc.MarketBuy(context.Background(), buyer, in)
	if err != nil || res.Wallet == nil || res.Wallet.Delta != -1000 || res.Wallet.Balance != 500 {
		t.Fatalf("the buy: %+v, %v", res.Wallet, err)
	}
	if n := res.Sold; n == nil || n.Seller != h.actor.Character || n.Price != 1000 || n.Fee != 50 || n.Balance != 950 ||
		n.Template != "iron_sword" ||
		n.Quantity != 1 {
		t.Fatalf("what the seller is told: %+v", res.Sold)
	}
	if got := h.goldOf(t, h.actor); got != 950 { // the price less 5%
		t.Fatalf("the seller holds %d, want 950", got)
	}
	got := h.heldBy(t, buyer, "iron_sword")
	inv, _ := h.svc.Inventory(context.Background(), buyer.Character)
	var bought model.Item
	for _, it := range inv.Items {
		if it.ID == sword.ID {
			bought = it
		}
	}
	if got != 1 || bought.Stats == nil || *bought.Stats != *sword.Stats {
		t.Fatalf("the buyer holds %d, the sword %+v with the roll %+v", got, bought, sword.Stats)
	}
	if n := h.count(t, `SELECT count(*) FROM wallet_events WHERE cause_type = 'fee' AND delta = -50`); n != 1 {
		t.Fatalf("%d fee events of 50, want 1", n)
	}
	sellerHeard := h.heard.to(h.actor.Character)
	last := sellerHeard[len(sellerHeard)-2:]
	if w, ok := last[0].(application.WalletChanged); !ok || w.Revision == 0 {
		t.Fatalf("the seller was told %+v, want the gold then the notice last", sellerHeard)
	}
	wantSeller := []application.Delivery{
		application.WalletChanged{
			Balance:  950,
			Delta:    950,
			Cause:    "market",
			Revision: last[0].(application.WalletChanged).Revision,
		},
		application.MarketSold{Template: "iron_sword", Quantity: 1, Price: 1000, Fee: 50, Balance: 950},
	}
	if !slices.Equal(last, wantSeller) {
		t.Fatalf("the seller was told %+v, want %+v last", sellerHeard, wantSeller)
	}
	buyerHeard := h.heard.to(buyer.Character)
	w, ok := buyerHeard[len(buyerHeard)-1].(application.WalletChanged)
	if !ok || w.Balance != 500 || w.Delta != -1000 || w.Cause != "market" || w.Revision != res.Wallet.Revision {
		t.Fatalf("the buyer was told %+v last, want the gold under the market's cause", buyerHeard)
	}
	toldBefore, buyerBefore := len(sellerHeard), len(buyerHeard)
	if again, err := h.svc.MarketBuy(context.Background(), buyer, in); err != nil || again.Sold != nil {
		t.Fatalf("the retry tells the seller again: %+v, %v", again.Sold, err)
	}
	if n := len(h.heard.to(h.actor.Character)); n != toldBefore {
		t.Fatalf("the retry told the seller %d more", n-toldBefore)
	}
	if n := len(h.heard.to(buyer.Character)); n <= buyerBefore {
		t.Fatalf("the retry told the buyer nothing: a replayed key tells the player what it told them")
	}
	if _, err := h.svc.MarketBuy(
		context.Background(),
		buyer,
		in,
	); err != nil || h.goldOf(t, buyer) != 500 ||
		h.goldOf(t, h.actor) != 950 {
		t.Fatalf("the retry: %v, buyer %d, seller %d", err, h.goldOf(t, buyer), h.goldOf(t, h.actor))
	}
	if sold := h.mine(t, h.actor)[0]; sold.State != model.ListingSold || sold.Fee != 50 {
		t.Fatalf("the listing after %+v", sold)
	}
	checkInvariants(t, h.pool, h.data)
}

// The fee rounds down: a sale of 19 destroys nothing, and a listing of 1 gold pays its seller 1.
func TestTheFeeRoundsDown(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	buyer := h.other()
	h.fund(t, buyer, 100)
	for _, c := range []struct{ price, seller int64 }{{19, 19}, {1, 1}, {20, 19}} {
		it := h.give(t, h.actor, "slime_gel", 1)
		before := h.goldOf(t, h.actor)
		if _, err := h.list(h.actor, it.ID, 1, c.price); err != nil {
			t.Fatal(err)
		}
		l := h.mine(t, h.actor)[0]
		if _, err := h.buyListing(buyer, l.ID); err != nil {
			t.Fatal(err)
		}
		if got := h.goldOf(t, h.actor) - before; got != c.seller {
			t.Fatalf("a sale of %d paid the seller %d, want %d", c.price, got, c.seller)
		}
	}
	checkInvariants(t, h.pool, h.data)
}

// A buy is refused before any gold moves for an own listing, too little gold, a full tab and a listing that is gone.
func TestABuyIsRefusedBeforeAnyGoldMoves(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	buyer := h.other()
	sword := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, sword.ID, 1, 1000); err != nil {
		t.Fatal(err)
	}
	l := h.mine(t, h.actor)[0]
	if _, err := h.buyListing(h.actor, l.ID); !errors.Is(err, kernel.ErrOwnListing) {
		t.Fatalf("a seller buying their own: %v, want ErrOwnListing", err)
	}
	h.fund(t, buyer, 999)
	if _, err := h.buyListing(buyer, l.ID); !errors.Is(err, kernel.ErrNotEnoughGold) {
		t.Fatalf("999 against 1000: %v, want ErrNotEnoughGold", err)
	}
	h.fund(t, buyer, 1)
	for range model.SlotsPerTab {
		h.give(t, buyer, "wooden_sword", 1)
	}
	if _, err := h.buyListing(buyer, l.ID); !errors.Is(err, kernel.ErrEquipTabFull) {
		t.Fatalf("a full Equip tab: %v, want ErrEquipTabFull", err)
	}
	if h.goldOf(t, buyer) != 1000 || h.goldOf(t, h.actor) != 0 || h.mine(t, h.actor)[0].State != model.ListingOpen {
		t.Fatal("a refused buy changed something")
	}
	if _, err := h.buyListing(buyer, uuidv7.New()); !errors.Is(err, kernel.ErrListingGone) {
		t.Fatalf("no such listing: %v, want ErrListingGone", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// Buyers racing for one listing: exactly one gets it and pays; the rest are told it's gone, and the seller is paid once.
func TestBuyersRacingForOneListingOneWins(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, sword.ID, 1, 400); err != nil {
		t.Fatal(err)
	}
	l := h.mine(t, h.actor)[0]
	const n = 6
	buyers := make([]model.Actor, n)
	for i := range buyers {
		buyers[i] = h.other()
		h.fund(t, buyers[i], 1000)
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { _, errs[i] = h.buyListing(buyers[i], l.ID) })
	}
	wg.Wait()
	won := 0
	for i, err := range errs {
		switch {
		case err == nil:
			won++
			if h.goldOf(t, buyers[i]) != 600 || h.heldBy(t, buyers[i], "iron_sword") != 1 {
				t.Fatalf(
					"the winner holds %d gold and %d swords",
					h.goldOf(t, buyers[i]),
					h.heldBy(t, buyers[i], "iron_sword"),
				)
			}
		case !errors.Is(err, kernel.ErrListingGone):
			t.Fatalf("a buyer lost with %v, want ErrListingGone", err)
		case h.goldOf(t, buyers[i]) != 1000:
			t.Fatalf("a loser holds %d gold", h.goldOf(t, buyers[i]))
		}
	}
	if won != 1 || h.goldOf(t, h.actor) != 380 {
		t.Fatalf("%d won, the seller holds %d, want 1 and 380", won, h.goldOf(t, h.actor))
	}
	checkInvariants(t, h.pool, h.data)
}

// A seller listing an item while a shop sale of it runs: one of the two gets it, and the other finds it gone; the item is in one place.
func TestAListingRacingAShopSaleOfTheSameItem(t *testing.T) {
	t.Parallel()
	for range 5 {
		h := newHarness(t)
		sword := h.give(t, h.actor, "iron_sword", 1)
		var listErr, sellErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, listErr = h.list(h.actor, sword.ID, 1, 300) })
		wg.Go(func() { _, sellErr = h.sell(uuidv7.NewString(), sword.ID) })
		wg.Wait()
		switch {
		case listErr == nil && sellErr == nil:
			t.Fatal("both the listing and the shop sale took the sword")
		case listErr != nil && sellErr != nil:
			t.Fatalf("neither took it: %v, %v", listErr, sellErr)
		case listErr != nil && !errors.Is(listErr, kernel.ErrItemNotFound),
			sellErr != nil && !errors.Is(sellErr, kernel.ErrItemNotFound):
			t.Fatalf("the loser was told %v, %v, want not found", listErr, sellErr)
		}
		checkInvariants(t, h.pool, h.data)
	}
}

// Unlisting brings the item back to the inventory; with the tab full it waits at Collect, and Collect takes what fits and leaves the rest.
func TestUnlistingAFullInventoryLeavesTheItemAtCollect(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, sword.ID, 1, 100); err != nil {
		t.Fatal(err)
	}
	l := h.mine(t, h.actor)[0]
	back, err := h.svc.MarketUnlist(
		context.Background(),
		h.actor,
		application.UnlistRequest{Key: uuidv7.NewString(), Listing: l.ID},
	)
	if err != nil || len(back.Changed) != 1 || back.Changed[0].Item == nil || h.heldBy(t, h.actor, "iron_sword") != 1 {
		t.Fatalf("the unlisting: %+v, %v", back.Changed, err)
	}
	if _, err := h.svc.MarketUnlist(
		context.Background(),
		h.actor,
		application.UnlistRequest{Key: uuidv7.NewString(), Listing: l.ID},
	); !errors.Is(
		err,
		kernel.ErrListingGone,
	) {
		t.Fatalf("a second unlisting: %v, want ErrListingGone", err)
	}
	if _, err := h.svc.MarketUnlist(
		context.Background(),
		h.other(),
		application.UnlistRequest{Key: uuidv7.NewString(), Listing: l.ID},
	); !errors.Is(
		err,
		kernel.ErrListingGone,
	) {
		t.Fatalf("another's unlisting: %v, want ErrListingGone", err)
	}
	// Two more listed, then the tab filled, so both come back to Collect.
	var listed []model.Listing
	for range 2 {
		it := h.give(t, h.actor, "wooden_sword", 1)
		if _, err := h.list(h.actor, it.ID, 1, 50); err != nil {
			t.Fatal(err)
		}
	}
	listed = h.mine(t, h.actor)
	for range model.SlotsPerTab - 1 {
		h.give(t, h.actor, "wooden_club", 1) // one slot is free (the sword's), then none
	}
	for _, l := range listed {
		if l.State == model.ListingOpen {
			if _, err := h.svc.MarketUnlist(
				context.Background(),
				h.actor,
				application.UnlistRequest{Key: uuidv7.NewString(), Listing: l.ID},
			); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM items WHERE owner_id = $1 AND location = 'collect'`,
		h.actor.Character.String(),
	); n == 0 {
		t.Fatal("nothing waits at Collect for a character with a full tab")
	}
	if waiting, err := h.svc.MarketWaiting(
		context.Background(),
		h.actor.Character,
	); err != nil || len(waiting) == 0 ||
		waiting[0].Stats == nil && waiting[0].TemplateID == "iron_sword" {
		t.Fatalf("what waits at Collect: %+v, %v", waiting, err)
	}
	// Free two slots, then collect: those that fit come, the rest stay.
	inv, _ := h.svc.Inventory(context.Background(), h.actor.Character)
	freed := 0
	for _, it := range inv.Items {
		if it.TemplateID == "wooden_club" && freed < 1 {
			if _, err := h.svc.Discard(
				context.Background(),
				h.actor,
				application.DiscardRequest{Key: uuidv7.NewString(), ItemID: it.ID, Quantity: 1},
			); err != nil {
				t.Fatal(err)
			}
			freed++
		}
	}
	before := h.count(
		t,
		`SELECT count(*) FROM items WHERE owner_id = $1 AND location = 'collect'`,
		h.actor.Character.String(),
	)
	res, err := h.svc.MarketCollect(context.Background(), h.actor, application.CollectRequest{Key: uuidv7.NewString()})
	after := h.count(
		t,
		`SELECT count(*) FROM items WHERE owner_id = $1 AND location = 'collect'`,
		h.actor.Character.String(),
	)
	if err != nil || len(res.Changed) != 1 || after != before-1 {
		t.Fatalf(
			"collect: %d changed, %d waiting before and %d after, %v; want one that fit",
			len(res.Changed),
			before,
			after,
			err,
		)
	}
	checkInvariants(t, h.pool, h.data)
}

// A listing past its life is expired by the sweep: its item waits at Collect, though the seller's bag has room, and one sold in the meantime is left alone.
func TestTheSweepExpiresWhatIsPastItsLife(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	buyer := h.other()
	h.fund(t, buyer, 1000)
	old := h.give(t, h.actor, "iron_sword", 1)
	fresh := h.give(t, h.actor, "wooden_sword", 1)
	sold := h.give(t, h.actor, "wooden_club", 1)
	for _, it := range []model.Item{old, fresh, sold} {
		if _, err := h.list(h.actor, it.ID, 1, 100); err != nil {
			t.Fatal(err)
		}
	}
	var soldID uuid.UUID
	for _, l := range h.mine(t, h.actor) {
		if l.Template == "wooden_club" {
			soldID = l.ID
		}
	}
	if _, err := h.buyListing(buyer, soldID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.pool.Exec(
		ctx,
		`UPDATE listings SET expires_at = now() - interval '1 hour' WHERE template_id IN ('iron_sword', 'wooden_club')`,
	); err != nil {
		t.Fatal(err)
	}
	n, err := h.svc.ExpireDue(ctx, time.Now(), 100)
	if err != nil || n != 1 {
		t.Fatalf("the sweep expired %d, %v, want the one open past its life", n, err)
	}
	if h.heldBy(t, h.actor, "iron_sword") != 0 || h.locationOf(t, old.ID) != "collect" ||
		h.heldBy(t, buyer, "wooden_club") != 1 ||
		h.locationOf(t, fresh.ID) != "listed" {
		t.Fatal("the sweep moved the wrong items")
	}
	if n, err := h.svc.ExpireDue(ctx, time.Now(), 100); err != nil || n != 0 {
		t.Fatalf("a second sweep expired %d, %v", n, err)
	}
	checkInvariants(t, h.pool, h.data)
}

// One listing that cannot expire is logged and skipped, and the sweep goes on to those after it.
func TestOneBadListingDoesNotStallTheSweep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	bad := h.give(t, h.actor, "iron_sword", 1)
	good := h.give(t, h.actor, "wooden_sword", 1)
	for _, it := range []model.Item{bad, good} {
		if _, err := h.list(h.actor, it.ID, 1, 100); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.pool.Exec(ctx, `UPDATE items SET template_id = 'no_such_item' WHERE id = $1`, bad.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.pool.Exec(
		ctx,
		`UPDATE listings SET expires_at = CASE item_id WHEN $1 THEN now() - interval '2 hours' ELSE now() - interval '1 hour' END`,
		bad.ID,
	); err != nil {
		t.Fatal(err)
	}
	n, err := h.svc.ExpireDue(ctx, time.Now(), 100)
	if err != nil || n != 1 || h.locationOf(t, good.ID) != "collect" || h.locationOf(t, bad.ID) != "listed" {
		t.Fatalf(
			"the sweep expired %d, %v; the good sword is %s and the bad one %s, want it to go on past the bad listing",
			n,
			err,
			h.locationOf(t, good.ID),
			h.locationOf(t, bad.ID),
		)
	}
}

// An item at Collect the game no longer knows stays there and does not stop the others coming out.
func TestOneUnknownItemAtCollectDoesNotStopTheRest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	ghost := h.give(t, h.actor, "iron_sword", 1)
	fine := h.give(t, h.actor, "wooden_sword", 1)
	for _, it := range []model.Item{ghost, fine} {
		if _, err := h.pool.Exec(
			ctx,
			`UPDATE items SET location = 'collect', tab = NULL, slot = NULL WHERE id = $1`,
			it.ID,
		); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.pool.Exec(
		ctx,
		`UPDATE items SET template_id = 'no_such_item', created_at = created_at - interval '1 hour' WHERE id = $1`,
		ghost.ID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.MarketCollect(ctx, h.actor, application.CollectRequest{Key: uuidv7.NewString()}); err != nil {
		t.Fatal(err)
	}
	if h.locationOf(t, fine.ID) != "inventory" || h.locationOf(t, ghost.ID) != "collect" {
		t.Fatalf(
			"the sword is %s and the unknown item %s, want the one collected and the other left",
			h.locationOf(t, fine.ID),
			h.locationOf(t, ghost.ID),
		)
	}
}

// An item leaves the market two ways, and each goes where the design says (economy.md section 5): a cancel with room in the bag puts it back there, an expiry sends it to Collect whatever room the bag has, from where Collect brings it back.
func TestACancelGoesToTheBagAndAnExpiryToCollect(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	cancelled := h.give(t, h.actor, "iron_sword", 1)
	expiring := h.give(t, h.actor, "wooden_sword", 1)
	for _, it := range []model.Item{cancelled, expiring} {
		if _, err := h.list(h.actor, it.ID, 1, 100); err != nil {
			t.Fatal(err)
		}
	}
	var cancelID uuid.UUID
	for _, l := range h.mine(t, h.actor) {
		if l.Template == "iron_sword" {
			cancelID = l.ID
		}
	}
	if _, err := h.svc.MarketUnlist(
		ctx,
		h.actor,
		application.UnlistRequest{Key: uuidv7.NewString(), Listing: cancelID},
	); err != nil {
		t.Fatal(err)
	}
	if h.locationOf(t, cancelled.ID) != "inventory" || h.heldBy(t, h.actor, "iron_sword") != 1 {
		t.Fatalf(
			"a cancel with room: the sword is %s, %d held; want it back in the bag",
			h.locationOf(t, cancelled.ID),
			h.heldBy(t, h.actor, "iron_sword"),
		)
	}
	if _, err := h.pool.Exec(
		ctx,
		`UPDATE listings SET expires_at = now() - interval '1 hour' WHERE template_id = 'wooden_sword'`,
	); err != nil {
		t.Fatal(err)
	}
	if n, err := h.svc.ExpireDue(ctx, time.Now(), 100); err != nil || n != 1 {
		t.Fatalf("the sweep expired %d, %v", n, err)
	}
	if h.locationOf(t, expiring.ID) != "collect" || h.heldBy(t, h.actor, "wooden_sword") != 0 {
		t.Fatalf(
			"an expiry with room in the bag: the sword is %s, %d held; want it at Collect",
			h.locationOf(t, expiring.ID),
			h.heldBy(t, h.actor, "wooden_sword"),
		)
	}
	if res, err := h.svc.MarketCollect(
		ctx,
		h.actor,
		application.CollectRequest{Key: uuidv7.NewString()},
	); err != nil || len(res.Changed) != 1 ||
		h.locationOf(t, expiring.ID) != "inventory" {
		t.Fatalf(
			"collect: %d changed, the sword %s, %v; want it brought to the bag",
			len(res.Changed),
			h.locationOf(t, expiring.ID),
			err,
		)
	}
	checkInvariants(t, h.pool, h.data)
}

// A buy racing the sweep of the same listing: exactly one of them takes it.
func TestABuyRacingTheSweep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for range 5 {
		h := newHarness(t)
		buyer := h.other()
		h.fund(t, buyer, 1000)
		it := h.give(t, h.actor, "iron_sword", 1)
		if _, err := h.list(h.actor, it.ID, 1, 100); err != nil {
			t.Fatal(err)
		}
		l := h.mine(t, h.actor)[0]
		if _, err := h.pool.Exec(
			ctx,
			`UPDATE listings SET expires_at = now() + interval '200 milliseconds'`,
		); err != nil {
			t.Fatal(err)
		}
		time.Sleep(250 * time.Millisecond)
		var buyErr, sweepErr error
		var expired int
		var wg sync.WaitGroup
		wg.Go(func() { _, buyErr = h.buyListing(buyer, l.ID) })
		wg.Go(func() { expired, sweepErr = h.svc.ExpireDue(ctx, time.Now(), 100) })
		wg.Wait()
		if sweepErr != nil {
			t.Fatal(sweepErr)
		}
		if buyErr == nil && expired != 0 ||
			buyErr != nil && (!errors.Is(buyErr, kernel.ErrListingGone) || expired != 1) {
			t.Fatalf("the buy: %v, the sweep expired %d; exactly one must take it", buyErr, expired)
		}
		checkInvariants(t, h.pool, h.data)
	}
}

// A browse filters by kind, name, level, stars, price and a rolled stat, and sorts by price, unit price and newest.
// A page past what an offset can count is an empty page, not an internal error or a wrapped offset that lands on another page.
func TestABrowsePastTheLastPageFindsNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	it := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, it.ID, 1, 900); err != nil {
		t.Fatal(err)
	}
	for _, page := range []int{math.MaxInt32, math.MaxInt32 / 2, math.MaxInt} {
		found, err := h.svc.MarketSearch(context.Background(), application.SearchRequest{Page: page})
		if err != nil || len(found) != 0 {
			t.Fatalf("page %d: %d listings, %v; want none", page, len(found), err)
		}
	}
}

// A listing asks at most the cap, which keeps its fee inside an int64; one more is a bad amount.
func TestAListingsPriceIsCapped(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	over, at := h.give(t, h.actor, "iron_sword", 1), h.give(t, h.actor, "wooden_sword", 1)
	if _, err := h.list(h.actor, over.ID, 1, model.MaxListingPrice+1); !errors.Is(err, kernel.ErrBadAmount) {
		t.Fatalf("a price over the cap: %v, want ErrBadAmount", err)
	}
	if _, err := h.list(h.actor, at.ID, 1, model.MaxListingPrice); err != nil {
		t.Fatalf("a price at the cap: %v", err)
	}
}

// A browse names each kind once, finds nothing for a kind or a name the game has none of, and so reaches the database with a short list however many a frame carried.
func TestABrowseIsBoundedByWhatTheGameHas(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	it := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, it.ID, 1, 900); err != nil {
		t.Fatal(err)
	}
	count := func(s application.SearchRequest) int {
		found, err := h.svc.MarketSearch(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		return len(found)
	}
	many := slices.Repeat([]string{"weapon"}, 8000)
	if n := count(application.SearchRequest{Kinds: many}); n != 1 {
		t.Errorf("8000 copies of one kind found %d, want the one listing", n)
	}
	if n := count(application.SearchRequest{Kinds: []string{"weapon", "no_such_kind"}}); n != 0 {
		t.Errorf("an unknown kind found %d, want nothing", n)
	}
	if n := count(application.SearchRequest{Name: strings.Repeat("a", 16<<10)}); n != 0 {
		t.Errorf("a name longer than any item's found %d, want nothing", n)
	}
	if n := count(application.SearchRequest{Name: "iron"}); n != 1 {
		t.Errorf("a name in range found %d, want the listing", n)
	}
}

func TestABrowseFiltersAndSorts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	put := func(template string, qty int, price int64) {
		it := h.give(t, h.actor, template, qty)
		if _, err := h.list(h.actor, it.ID, qty, price); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	put("iron_sword", 1, 900)
	put("wooden_sword", 1, 200)
	put("leather_cap", 1, 300)
	put("red_potion", 10, 100) // 10 gold each
	put("slime_gel", 5, 50)    // 10 gold each too
	search := func(s model.Search) []string {
		if s.PageSize == 0 {
			s.PageSize = 50
		}
		found, err := h.store.Listings(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range found {
			out = append(out, l.Template)
		}
		return out
	}
	eq := func(name string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s: %v, want %v", name, got, want)
		}
	}
	eq(
		"by price",
		search(model.Search{Sort: model.SortPrice}),
		"slime_gel",
		"red_potion",
		"wooden_sword",
		"leather_cap",
		"iron_sword",
	)
	eq(
		"by unit price, ties newest first",
		search(model.Search{Sort: model.SortUnitPrice, MaxPrice: 100}),
		"slime_gel",
		"red_potion",
	)
	eq(
		"newest first",
		search(model.Search{Sort: model.SortNewest}),
		"slime_gel",
		"red_potion",
		"leather_cap",
		"wooden_sword",
		"iron_sword",
	)
	eq("potions", search(model.Search{Kinds: []model.Kind{model.KindPotion}}), "red_potion")
	eq(
		"materials and weapons",
		search(model.Search{Kinds: []model.Kind{model.KindMaterial, "weapon"}, Sort: model.SortPrice}),
		"slime_gel",
		"wooden_sword",
		"iron_sword",
	)
	eq("a name", search(model.Search{Name: "SWORD", Sort: model.SortPrice}), "wooden_sword", "iron_sword")
	eq("from level 8", search(model.Search{MinLevel: 8, Sort: model.SortPrice}), "iron_sword")
	eq("two stars up", search(model.Search{MinStars: 2}), "iron_sword")
	eq(
		"a class's weapons and the rest",
		search(model.Search{Class: "warrior", Kinds: []model.Kind{"weapon"}, Sort: model.SortPrice}),
		"wooden_sword",
		"iron_sword",
	)
	eq("another class's", search(model.Search{Class: "bowman", Kinds: []model.Kind{"weapon"}}))
	eq("a price range", search(model.Search{MinPrice: 250, MaxPrice: 500}), "leather_cap")
	eq(
		"a least rolled stat",
		search(model.Search{Stat: "physical_attack", MinStat: 1, Sort: model.SortPrice}),
		"wooden_sword",
		"iron_sword",
	)
	eq(
		"page 2 of a page of 3",
		search(model.Search{Sort: model.SortPrice, Page: 1, PageSize: 3}),
		"leather_cap",
		"iron_sword",
	)
}

// Check 17 sees a sold listing whose fee, price or items were changed behind the module's back.
func TestCheckSeventeenCatchesACorruptedListing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	buyer := h.other()
	h.fund(t, buyer, 1000)
	it := h.give(t, h.actor, "iron_sword", 1)
	if _, err := h.list(h.actor, it.ID, 1, 400); err != nil {
		t.Fatal(err)
	}
	if _, err := h.buyListing(buyer, h.mine(t, h.actor)[0].ID); err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, h.pool, h.data)
	for _, c := range []struct{ name, corrupt, undo, want string }{
		{"the fee part", `UPDATE wallet_events SET delta = delta - 1 WHERE cause_type = 'fee'`, `UPDATE wallet_events SET delta = delta + 1 WHERE cause_type = 'fee'`, "its fee event is"},
		{"the price part", `UPDATE wallet_events SET delta = delta + 1 WHERE cause_type = 'market' AND delta > 0`, `UPDATE wallet_events SET delta = delta - 1 WHERE cause_type = 'market' AND delta > 0`, "its market events sum to"},
	} {
		if _, err := h.pool.Exec(ctx, c.corrupt); err != nil {
			t.Fatal(err)
		}
		got, err := itemtest.CheckInvariants(ctx, h.pool, h.data)
		if err != nil || len(got) == 0 ||
			!strings.Contains(strings.Join(got, "\n"), "17 listings match their gold and items") ||
			!strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Fatalf("%s: found %v, want check 17's %q", c.name, got, c.want)
		}
		if _, err := h.pool.Exec(ctx, c.undo); err != nil {
			t.Fatal(err)
		}
	}
	checkInvariants(t, h.pool, h.data)
}

// A wallet's revision only grows: each change's is the id of its event, a Welcome's read of the inventory holds the last, and a retried cause finds the revision it made.
func TestAWalletsRevisionOnlyGrows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	first := h.credited(t, 100, model.GoldDrop)
	second, err := h.svc.Debit(ctx, h.actor, h.gold(uuidv7.NewString(), 30, model.GoldShop))
	if err != nil || first.Wallet == nil || second.Wallet == nil || first.Wallet.Revision < 1 ||
		second.Wallet.Revision <= first.Wallet.Revision {
		t.Fatalf("revisions %+v then %+v, %v", first.Wallet, second.Wallet, err)
	}
	third := h.credited(t, 5, model.GoldQuest)
	if third.Wallet.Revision <= second.Wallet.Revision {
		t.Fatalf("a third change at %d after %d", third.Wallet.Revision, second.Wallet.Revision)
	}
	inv, err := h.svc.Inventory(ctx, h.actor.Character)
	if err != nil || inv.GoldRevision != third.Wallet.Revision || inv.Gold != 75 {
		t.Fatalf(
			"the inventory read holds %d gold at %d, want 75 at %d, %v",
			inv.Gold,
			inv.GoldRevision,
			third.Wallet.Revision,
			err,
		)
	}
	other := h.other()
	if inv, err := h.svc.Inventory(ctx, other.Character); err != nil || inv.GoldRevision != 0 {
		t.Fatalf("a character with no wallet holds revision %d, %v", inv.GoldRevision, err)
	}
	cause := uuidv7.New()
	made, err := h.svc.Debit(
		ctx,
		h.actor,
		application.GoldRequest{Key: uuidv7.NewString(), Amount: 1, Cause: model.GoldShop, CauseID: cause},
	)
	if err != nil {
		t.Fatal(err)
	}
	got, found, err := h.svc.Charged(ctx, h.actor.Character, model.GoldShop, cause)
	if err != nil || !found || got.Revision != made.Wallet.Revision {
		t.Fatalf("the charge found at %d, want %d, %v", got.Revision, made.Wallet.Revision, err)
	}
	checkInvariants(t, h.pool, h.data)
}
