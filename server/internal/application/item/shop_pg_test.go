package item_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	application "finga/internal/application/item"
	"finga/internal/infra/repository/item/itemtest"
	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/uuidv7"
)

// funded gives the harness's character gold from a drop.
func (h *harness) funded(t *testing.T, amount int64) {
	t.Helper()
	h.credited(t, amount, model.GoldDrop)
}

func (h *harness) buy(key, template string, qty int) (application.Changes, error) {
	return h.svc.ShopBuy(
		context.Background(),
		h.actor,
		application.ShopBuyRequest{Key: asKey(key), TemplateID: template, Quantity: qty},
	)
}

func (h *harness) sell(key string, ids ...kernel.ItemID) (application.Changes, error) {
	return h.svc.ShopSell(context.Background(), h.actor, application.ShopSellRequest{Key: asKey(key), ItemIDs: ids})
}

func (h *harness) buyBack(key string, sale uuid.UUID) (application.Changes, error) {
	return h.svc.BuyBack(context.Background(), h.actor, application.BuyBackRequest{Key: asKey(key), Sale: sale})
}

func (h *harness) sales(t *testing.T) []application.Sale {
	t.Helper()
	s, err := h.svc.Sales(context.Background(), h.actor.Character)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (h *harness) price(template string) int64 {
	tmpl, _ := h.data.Item(template)
	return tmpl.Price
}

// A buy takes the price and gives the items in one transaction, once per key; a retry gets the stored answer and the wallet doesn't pay twice.
func TestAShopBuyPaysOncePerKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.funded(t, 1000)
	key := uuidv7.NewString()
	first, err := h.buy(key, "red_potion", 3)
	if err != nil || first.Wallet == nil || first.Wallet.Delta != -3*h.price("red_potion") ||
		first.Wallet.Balance != 1000-3*h.price("red_potion") {
		t.Fatalf("the buy: %+v, %v", first.Wallet, err)
	}
	if got := h.quantity(t, "red_potion"); got != 3 {
		t.Fatalf("%d potions, want 3", got)
	}
	again, err := h.buy(key, "red_potion", 3)
	if err != nil || again.Wallet == nil || *again.Wallet != *first.Wallet {
		t.Fatalf("the retry: %+v, %v; want the first answer %+v", again.Wallet, err, first.Wallet)
	}
	if got, want := h.balance(t), 1000-3*h.price("red_potion"); got != want || h.quantity(t, "red_potion") != 3 {
		t.Fatalf("balance %d (want %d) and %d potions after a retry", got, want, h.quantity(t, "red_potion"))
	}
	if _, err := h.buy(key, "red_potion", 4); !errors.Is(err, kernel.ErrIdempotencyKeyReused) {
		t.Fatalf("the key with another count: %v, want ErrKeyReused", err)
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM wallet_events WHERE character_id = $1 AND cause_type = 'shop' AND delta < 0`,
		h.actor.Character.String(),
	); n != 1 {
		t.Fatalf("%d shop debits, want 1", n)
	}
	checkInvariants(t, h.pool, h.data)
}

// Too little gold, or no room, changes nothing: no gold leaves, no item arrives, and the refusal stores no reply.
func TestAShopBuyIsAllOrNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.funded(t, 10)
	if _, err := h.buy(uuidv7.NewString(), "red_potion", 1); !errors.Is(err, kernel.ErrNotEnoughGold) {
		t.Fatalf("a 30-gold potion with 10: %v, want ErrNotEnoughGold", err)
	}
	if h.balance(t) != 10 || h.quantity(t, "red_potion") != 0 {
		t.Fatalf("balance %d and %d potions after the refusal", h.balance(t), h.quantity(t, "red_potion"))
	}
	if _, err := h.buy(uuidv7.NewString(), "red_potion", 0); !errors.Is(err, kernel.ErrBadQuantity) {
		t.Fatalf("a count of 0: %v", err)
	}
	if _, err := h.buy(uuidv7.NewString(), "no_such_item", 1); !errors.Is(err, kernel.ErrUnknownItem) {
		t.Fatalf("an unknown item: %v", err)
	}
	h.funded(t, 100000)
	for range model.SlotsPerTab {
		h.added(t, "wooden_sword")
	}
	before := h.balance(t)
	if _, err := h.buy(uuidv7.NewString(), "iron_sword", 1); !errors.Is(err, kernel.ErrEquipTabFull) {
		t.Fatalf("a sword with a full Equip tab: %v, want ErrEquipTabFull", err)
	}
	if got := h.balance(t); got != before {
		t.Fatalf("balance %d after a refused buy, want %d: the gold left", got, before)
	}
	checkInvariants(t, h.pool, h.data)
}

// Gear from a shop has every stat at the bottom of its range, so a drop is never worse.
func TestShopGearComesAtItsLowestRoll(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.funded(t, 100000)
	res, err := h.buy(uuidv7.NewString(), "iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	tmpl, _ := h.data.Item("iron_sword")
	bought := *res.Changed[0].Item
	want := progression.Lowest(tmpl.Rolls)
	if bought.Stats == nil || *bought.Stats != want {
		t.Fatalf("the sword rolled %+v, want the lowest %+v", bought.Stats, want)
	}
	if held := h.held(t, bought.ID); held.Stats == nil || *held.Stats != want {
		t.Fatalf("held with %+v", held.Stats)
	}
	checkInvariants(t, h.pool, h.data)
}

// A sale pays a share of the price, takes the whole stack, and refuses a worn item, all or none.
func TestAShopSellPaysAShareAndRefusesWhatIsWorn(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.add(t, uuidv7.NewString(), "red_potion", 5)
	sword := h.added(t, "wooden_sword")
	worn := h.added(t, "wooden_club")
	if _, err := h.equip(uuidv7.NewString(), worn.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	potions := h.inventoryItem(t, "red_potion")
	econ := h.data.Economy()
	tmpl, _ := h.data.Item("red_potion")
	if _, err := h.sell(uuidv7.NewString(), potions.ID, worn.ID); !errors.Is(err, kernel.ErrItemWorn) {
		t.Fatalf("a batch with a worn item: %v, want ErrItemWorn", err)
	}
	if h.balance(t) != 0 || h.quantity(t, "red_potion") != 5 || len(h.sales(t)) != 0 {
		t.Fatal("the refused batch changed something")
	}
	key := uuidv7.NewString()
	res, err := h.sell(key, potions.ID, sword.ID)
	want := econ.SellPrice(tmpl)*5 + econ.SellPrice(gamedata.Item{Price: h.price("wooden_sword")})
	if err != nil || res.Wallet == nil || res.Wallet.Delta != want || res.Wallet.Balance != want {
		t.Fatalf("the sale: %+v, %v; want %d", res.Wallet, err, want)
	}
	if h.quantity(t, "red_potion") != 0 || h.quantity(t, "wooden_sword") != 0 {
		t.Fatal("the items are still held")
	}
	if got := len(h.sales(t)); got != 2 {
		t.Fatalf("%d sales to buy back, want 2", got)
	}
	again, err := h.sell(key, potions.ID, sword.ID)
	if err != nil || again.Wallet == nil || *again.Wallet != *res.Wallet || h.balance(t) != want {
		t.Fatalf("the retry: %+v, %v, balance %d", again.Wallet, err, h.balance(t))
	}
	checkInvariants(t, h.pool, h.data)
}

func (h *harness) inventoryItem(t *testing.T, template string) model.Item {
	t.Helper()
	for _, it := range h.inventory(t) {
		if it.TemplateID == template && !it.Worn() {
			return it
		}
	}
	t.Fatalf("no %s held", template)
	return model.Item{}
}

// A buy-back makes the item again with the roll it had, for the gold the shop paid, once.
func TestABuyBackRestoresTheRollAndTakesWhatTheShopPaid(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.added(t, "iron_sword")
	if sword.Stats == nil {
		t.Fatal("the sword has no roll")
	}
	if _, err := h.sell(uuidv7.NewString(), sword.ID); err != nil {
		t.Fatal(err)
	}
	sales := h.sales(t)
	if len(sales) != 1 || sales[0].Price != h.balance(t) || sales[0].Stats == nil || *sales[0].Stats != *sword.Stats {
		t.Fatalf("the sales %+v, balance %d", sales, h.balance(t))
	}
	sale := sales[0]
	h.funded(t, 1)
	key := uuidv7.NewString()
	res, err := h.buyBack(key, sale.ID)
	if err != nil || res.Wallet == nil || res.Wallet.Delta != -sale.Price {
		t.Fatalf("the buy-back: %+v, %v", res.Wallet, err)
	}
	back := h.inventoryItem(t, "iron_sword")
	if back.Stats == nil || *back.Stats != *sword.Stats || back.ID != sword.ID {
		t.Fatalf("the sword came back as %+v (sold %+v)", back, sword)
	}
	if h.balance(t) != 1 || len(h.sales(t)) != 0 {
		t.Fatalf("balance %d with %d sales open", h.balance(t), len(h.sales(t)))
	}
	if _, err := h.buyBack(key, sale.ID); err != nil || h.quantity(t, "iron_sword") != 1 {
		t.Fatalf("the retry: %v with %d swords", err, h.quantity(t, "iron_sword"))
	}
	if _, err := h.buyBack(uuidv7.NewString(), sale.ID); !errors.Is(err, kernel.ErrItemNotFound) {
		t.Fatalf("a second buy-back of the sale: %v, want ErrNotFound", err)
	}
	if _, err := h.buyBack(uuidv7.NewString(), uuidv7.New()); !errors.Is(err, kernel.ErrItemNotFound) {
		t.Fatalf("a buy-back of no sale: %v, want ErrNotFound", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// An enhanced weapon sold and bought back is what was sold: the same item, with its roll and its level.
func TestABuyBackGivesAnEnhancedWeaponBackAtItsLevel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.added(t, "iron_sword")
	if _, err := h.svc.RaiseEnhancement(context.Background(), h.actor.Character, sword.ID, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sell(uuidv7.NewString(), sword.ID); err != nil {
		t.Fatal(err)
	}
	h.funded(t, 1)
	if _, err := h.buyBack(uuidv7.NewString(), h.sales(t)[0].ID); err != nil {
		t.Fatal(err)
	}
	back := h.inventoryItem(t, "iron_sword")
	if back.ID != sword.ID || back.Enhancement != 7 || back.Stats == nil || *back.Stats != *sword.Stats ||
		h.level(t, sword.ID) != 7 {
		t.Fatalf("the sword came back as %+v at level %d, want %+v at 7", back, h.level(t, sword.ID), sword)
	}
	checkInvariants(t, h.pool, h.data)
}

// A buy-back with too little gold leaves the sale open; one after the list is cleared finds nothing; the list keeps the newest ten.
func TestTheBuyBackListIsTenLongAndEndsWithTheLogOut(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	var ids []kernel.ItemID
	for range 12 {
		ids = append(ids, h.added(t, "wooden_sword").ID)
	}
	for _, id := range ids {
		if _, err := h.sell(uuidv7.NewString(), id); err != nil {
			t.Fatal(err)
		}
	}
	sales := h.sales(t)
	if len(sales) != h.data.Economy().Buyback {
		t.Fatalf("%d sales listed, want %d", len(sales), h.data.Economy().Buyback)
	}
	if n := h.count(
		t,
		`SELECT count(*) FROM shop_sales WHERE character_id = $1 AND state = 'open'`,
		h.actor.Character.String(),
	); n != len(
		sales,
	) {
		t.Fatalf("%d open sales stored, want the %d listed", n, len(sales))
	}
	spent, bal := h.balance(t), h.balance(t)
	if _, err := h.svc.Debit(
		context.Background(),
		h.actor,
		h.gold(uuidv7.NewString(), bal, model.GoldShop),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := h.buyBack(uuidv7.NewString(), sales[0].ID); !errors.Is(err, kernel.ErrNotEnoughGold) {
		t.Fatalf("a buy-back with no gold: %v, want ErrNotEnoughGold (spent %d)", err, spent)
	}
	if len(h.sales(t)) != len(sales) || h.quantity(t, "wooden_sword") != 0 {
		t.Fatal("the refused buy-back changed something")
	}
	if err := h.svc.ClearBuyBack(context.Background(), h.actor.Character); err != nil {
		t.Fatal(err)
	}
	h.funded(t, 100000)
	if len(h.sales(t)) != 0 {
		t.Fatalf("%d sales after the log-out", len(h.sales(t)))
	}
	if _, err := h.buyBack(uuidv7.NewString(), sales[0].ID); !errors.Is(err, kernel.ErrItemNotFound) {
		t.Fatalf("a buy-back after the log-out: %v, want ErrNotFound", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// Two buy-backs of one sale racing: one gets the item and pays, the other is told it's gone.
func TestTwoBuyBacksOfOneSaleRace(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sword := h.added(t, "iron_sword")
	if _, err := h.sell(uuidv7.NewString(), sword.ID); err != nil {
		t.Fatal(err)
	}
	sale := h.sales(t)[0]
	h.funded(t, 10*sale.Price)
	before := h.balance(t)
	const n = 4
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { _, errs[i] = h.buyBack(uuidv7.NewString(), sale.ID) })
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, kernel.ErrItemNotFound):
			t.Fatalf("a buy-back lost with %v, want ErrNotFound", err)
		}
	}
	if won != 1 || h.quantity(t, "iron_sword") != 1 || h.balance(t) != before-sale.Price {
		t.Fatalf(
			"%d won, %d swords, balance %d (want %d)",
			won,
			h.quantity(t, "iron_sword"),
			h.balance(t),
			before-sale.Price,
		)
	}
	checkInvariants(t, h.pool, h.data)
}

// A buy-back racing a sale of the same character's other item takes turns, and neither is lost.
func TestABuyBackRacingASale(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	first := h.added(t, "wooden_sword")
	if _, err := h.sell(uuidv7.NewString(), first.ID); err != nil {
		t.Fatal(err)
	}
	sale := h.sales(t)[0]
	second := h.added(t, "wooden_club")
	h.funded(t, 10*sale.Price)
	var wg sync.WaitGroup
	var backErr, sellErr error
	wg.Go(func() { _, backErr = h.buyBack(uuidv7.NewString(), sale.ID) })
	wg.Go(func() { _, sellErr = h.sell(uuidv7.NewString(), second.ID) })
	wg.Wait()
	if backErr != nil || sellErr != nil {
		t.Fatalf("buy-back %v, sale %v", backErr, sellErr)
	}
	if h.quantity(t, "wooden_sword") != 1 || h.quantity(t, "wooden_club") != 0 {
		t.Fatalf("%d swords and %d clubs", h.quantity(t, "wooden_sword"), h.quantity(t, "wooden_club"))
	}
	checkInvariants(t, h.pool, h.data)
}

// Check 16 sees a sale whose price, gold or item was changed behind the module's back.
func TestCheckSixteenCatchesACorruptedSale(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	sword := h.added(t, "iron_sword")
	if _, err := h.sell(uuidv7.NewString(), sword.ID); err != nil {
		t.Fatal(err)
	}
	sale := h.sales(t)[0]
	h.funded(t, 10*sale.Price)
	if _, err := h.buyBack(uuidv7.NewString(), sale.ID); err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, h.pool, h.data)
	if _, err := h.pool.Exec(ctx, `UPDATE shop_sales SET price = price + 1`); err != nil {
		t.Fatal(err)
	}
	got, err := itemtest.CheckInvariants(ctx, h.pool, h.data)
	if err != nil || len(got) == 0 || !strings.HasPrefix(got[len(got)-1], "16 ") {
		t.Fatalf("found %v, want check 16's mismatches", got)
	}
}
