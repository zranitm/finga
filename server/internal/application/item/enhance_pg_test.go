package item_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	application "finga/internal/application/item"
	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/repository/item/itemtest"
	"finga/pkg/uuidv7"
)

// script is a Dice that answers from a list and panics when asked for more than it was given, so a call that rolls when it shouldn't fails.
type script struct{ draws []int }

func (s *script) IntN(n int) int {
	d := s.draws[0]
	s.draws = s.draws[1:]
	if d < 0 || d >= n {
		panic("a scripted draw outside its range")
	}
	return d
}

// rolling has the harness's use cases roll from draws.
func (h *harness) rolling(draws ...int) *script {
	d := &script{draws: draws}
	h.svc = application.NewModuleOver(
		application.Deps{Store: h.store, Content: h.data, Logger: slog.New(slog.DiscardHandler), Dice: d},
	)
	return d
}

// supplied gives the harness's character enough gold and materials for every try of a level-1 weapon from +0 to +15, and returns what a try of +level costs.
func (h *harness) supplied(t *testing.T) {
	t.Helper()
	h.funded(t, 100_000)
	h.add(t, uuidv7.NewString(), "rough_whetstone", 60)
	h.add(t, uuidv7.NewString(), "spirit_essence", 10)
}

func (h *harness) enhance(key string, id kernel.ItemID, at int) (application.Changes, error) {
	return h.svc.Enhance(context.Background(), h.actor, application.EnhanceRequest{Key: asKey(key), ItemID: id, At: at})
}

// raise tries successfully until the weapon is at level to, from its own.
func (h *harness) raise(t *testing.T, id kernel.ItemID, from, to int) {
	t.Helper()
	d := h.rolling(slices.Repeat([]int{0}, to-from)...)
	for at := from; at < to; at++ {
		if res, err := h.enhance(
			uuidv7.NewString(),
			id,
			at,
		); err != nil ||
			res.Enhanced.Result != model.EnhanceSucceeded {
			t.Fatalf("raising from +%d: %+v, %v", at, res.Enhanced, err)
		}
	}
	if len(d.draws) != 0 {
		t.Fatalf("%d draws unused", len(d.draws))
	}
}

func (h *harness) level(t *testing.T, id kernel.ItemID) int {
	t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), `SELECT enhancement FROM items WHERE id = $1`, id).
		Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A success takes the gold and the stones, raises the weapon, and keeps the try with its chance and roll.
func TestATrySucceedsAndKeepsItsRoll(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	h.rolling(0)
	before := h.balance(t)
	res, err := h.enhance(uuidv7.NewString(), sword.ID, 0)
	if err != nil || res.Enhanced == nil || res.Enhanced.Result != model.EnhanceSucceeded || res.Enhanced.To != 1 ||
		res.Enhanced.Chance != 100 ||
		res.Enhanced.Roll != 0 {
		t.Fatalf("the try: %+v, %v", res.Enhanced, err)
	}
	if h.level(t, sword.ID) != 1 || h.held(t, sword.ID).Enhancement != 1 {
		t.Fatal("the weapon did not rise")
	}
	if got := h.balance(t); got != before-20 || res.Wallet == nil || res.Wallet.Delta != -20 { // a level-1 weapon's +1
		t.Fatalf("balance %d from %d, wallet %+v; want 20 gold", got, before, res.Wallet)
	}
	if h.quantity(t, "rough_whetstone") != 59 {
		t.Fatalf("%d whetstones; want one taken", h.quantity(t, "rough_whetstone"))
	}
	if h.count(
		t,
		`SELECT count(*) FROM enhance_tries WHERE item_id = $1 AND result = 'succeeded' AND chance = 100 AND roll = 0 AND gold = 20 AND stones = 1 AND NOT essence AND from_level = 0`,
		sword.ID,
	) != 1 ||
		h.count(
			t,
			`SELECT count(*) FROM item_events WHERE item_id = $1 AND kind = 'enhanced' AND cause_type = 'enhance'`,
			sword.ID,
		) != 1 ||
		h.count(
			t,
			`SELECT count(*) FROM item_events WHERE kind = 'used' AND cause_type = 'enhance' AND quantity_delta = -1`,
		) != 1 ||
		h.count(t, `SELECT count(*) FROM wallet_events WHERE cause_type = 'enhance' AND delta = -20`) != 1 ||
		h.count(t, `SELECT count(*) FROM outbox WHERE type = 'ItemEnhanced'`) != 1 {
		t.Fatal("the try left no record, event or notice")
	}
	if len(res.Changed) == 0 || res.Revision == 0 {
		t.Fatalf("changed %+v at revision %d; want the weapon's and the stones' slots", res.Changed, res.Revision)
	}
	checkInvariants(t, h.pool, h.data)
}

// Up to +10 a failure costs and nothing else, and rolls no break; from +11 a failure may break the weapon, and a success needs a spirit essence's cost.
func TestAFailureKeepsTheLevelUpToTenAndMayBreakFromEleven(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	h.raise(t, sword.ID, 0, 10)
	checkInvariants(t, h.pool, h.data)

	t.Run("+11 fails and breaks nothing at a roll above the break chance", func(t *testing.T) {
		d := h.rolling(99, 5) // +11 is 30%, and a failure breaks at under 5
		essences := h.quantity(t, "spirit_essence")
		res, err := h.enhance(uuidv7.NewString(), sword.ID, 10)
		if err != nil || res.Enhanced.Result != model.EnhanceFailed || res.Enhanced.To != 10 ||
			res.Enhanced.BreakRoll == nil ||
			*res.Enhanced.BreakRoll != 5 ||
			len(d.draws) != 0 {
			t.Fatalf("the try: %+v, %v", res.Enhanced, err)
		}
		if h.level(t, sword.ID) != 10 || h.quantity(t, "spirit_essence") != essences-1 {
			t.Fatalf(
				"level %d, essences %d from %d; want the level kept and an essence taken",
				h.level(t, sword.ID),
				h.quantity(t, "spirit_essence"),
				essences,
			)
		}
		checkInvariants(t, h.pool, h.data)
	})
	t.Run("+11 fails and breaks at a roll under the break chance", func(t *testing.T) {
		h.rolling(99, 4)
		res, err := h.enhance(uuidv7.NewString(), sword.ID, 10)
		if err != nil || res.Enhanced.Result != model.EnhanceBroke || res.Enhanced.BreakRoll == nil ||
			*res.Enhanced.BreakRoll != 4 {
			t.Fatalf("the try: %+v, %v", res.Enhanced, err)
		}
		if h.count(
			t,
			`SELECT count(*) FROM items WHERE id = $1 AND location = 'destroyed' AND quantity = 0`,
			sword.ID,
		) != 1 ||
			h.count(
				t,
				`SELECT count(*) FROM item_events WHERE item_id = $1 AND kind = 'broken' AND cause_type = 'enhance' AND quantity_delta = -1`,
				sword.ID,
			) != 1 {
			t.Fatal("the weapon is not destroyed with a broken event")
		}
		for _, it := range h.inventory(t) {
			if it.ID == sword.ID {
				t.Fatal("the broken weapon is still in the inventory")
			}
		}
		if len(res.Changed) == 0 {
			t.Fatalf("changed %+v; want the weapon's slot emptied", res.Changed)
		}
		checkInvariants(t, h.pool, h.data)
	})
	t.Run("a failure at +10 draws once: no break roll below +11", func(t *testing.T) {
		h2 := newHarness(t)
		h2.supplied(t)
		axe := h2.added(t, "wooden_sword")
		h2.raise(t, axe.ID, 0, 9)
		d := h2.rolling(99)
		res, err := h2.enhance(uuidv7.NewString(), axe.ID, 9)
		if err != nil || res.Enhanced.Result != model.EnhanceFailed || res.Enhanced.BreakRoll != nil ||
			len(d.draws) != 0 {
			t.Fatalf("the try: %+v, %v", res.Enhanced, err)
		}
	})
}

// A worn weapon is enhanced as a bagged one, and its break empties the slot and takes it off with an event, so the worn items still match their equip events.
func TestABrokenWornWeaponEmptiesItsSlot(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	if _, err := h.equip(uuidv7.NewString(), sword.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	h.raise(t, sword.ID, 0, 10)
	if got := h.held(t, sword.ID); got.EquipSlot != "weapon" || got.Enhancement != 10 {
		t.Fatalf("the weapon is %+v; want worn at +10", got)
	}
	h.rolling(0) // +11, which a worn weapon's result lists among what is worn
	up, err := h.enhance(uuidv7.NewString(), sword.ID, 10)
	if err != nil || up.Enhanced.Result != model.EnhanceSucceeded || len(up.Worn) != 1 || up.Worn[0].ID != sword.ID ||
		up.Worn[0].Enhancement != 11 ||
		len(up.Equipment) != 1 ||
		up.Equipment[0].Item == nil ||
		up.Equipment[0].Item.Enhancement != 11 {
		t.Fatalf("the try: %+v, worn %+v, equipment %+v, %v", up.Enhanced, up.Worn, up.Equipment, err)
	}
	h.rolling(99, 0)
	res, err := h.enhance(uuidv7.NewString(), sword.ID, 11)
	if err != nil || res.Enhanced.Result != model.EnhanceBroke {
		t.Fatalf("the try: %+v, %v", res.Enhanced, err)
	}
	if len(res.Worn) != 0 {
		t.Fatalf("worn %+v after the weapon broke; want nothing", res.Worn)
	}
	if len(res.Equipment) != 1 || res.Equipment[0].Slot != "weapon" || res.Equipment[0].Item != nil {
		t.Fatalf("equipment %+v; want the weapon slot emptied", res.Equipment)
	}
	for _, it := range h.inventory(t) {
		if it.EquipSlot == "weapon" {
			t.Fatalf("%+v is still worn", it)
		}
	}
	checkInvariants(t, h.pool, h.data)
}

// A try changes nothing when it is refused: nothing taken, nothing rolled, no try kept.
func TestARefusedTryChangesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	var cap model.Item
	for _, it := range h.data.Items() {
		if it.Tab == gamedata.Equip && it.Slot != gamedata.Weapon && it.MinLevel == 1 {
			cap = h.added(t, it.ID)
			break
		}
	}
	other := h.other()
	theirs := h.give(t, other, "wooden_sword", 1)
	h.raise(t, sword.ID, 0, 2)
	snapshot := func() [4]int {
		return [4]int{
			int(h.balance(t)),
			h.quantity(t, "rough_whetstone"),
			h.count(t, `SELECT count(*) FROM enhance_tries`),
			h.count(t, `SELECT count(*) FROM wallet_events WHERE cause_type = 'enhance'`),
		}
	}
	before := snapshot()
	h.rolling() // no draw is allowed
	for _, c := range []struct {
		name string
		id   kernel.ItemID
		at   int
		want error
	}{
		{"a level other than the weapon's", sword.ID, 1, kernel.ErrEnhanceStale},
		{"a level the weapon has passed", sword.ID, 3, kernel.ErrEnhanceStale},
		{"an armour", cap.ID, 0, kernel.ErrNotAWeapon},
		{"another character's weapon", theirs.ID, 0, kernel.ErrItemNotFound},
		{"an item that isn't there", kernel.NewItemID(), 0, kernel.ErrItemNotFound},
		{"a stone", h.inventoryItem(t, "rough_whetstone").ID, 0, kernel.ErrNotAWeapon},
	} {
		if cap.ID == (kernel.ItemID{}) && c.name == "an armour" {
			continue
		}
		if _, err := h.enhance(uuidv7.NewString(), c.id, c.at); !errors.Is(err, c.want) {
			t.Errorf("%s: %v; want %v", c.name, err, c.want)
		}
	}
	if after := snapshot(); after != before {
		t.Fatalf("after the refusals %v; want %v: nothing taken", after, before)
	}
}

func TestATryShortOfGoldOrMaterialsChangesNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		gold  int64
		stone int
		want  error
	}{
		{"short of gold", 19, 5, kernel.ErrNotEnoughGold},
		{"short of stones", 1000, 0, kernel.ErrNotEnoughItems},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.funded(t, c.gold)
			if c.stone > 0 {
				h.add(t, uuidv7.NewString(), "rough_whetstone", c.stone)
			}
			sword := h.added(t, "wooden_sword")
			h.rolling()
			if _, err := h.enhance(uuidv7.NewString(), sword.ID, 0); !errors.Is(err, c.want) {
				t.Fatalf("%v; want %v", err, c.want)
			}
			if h.balance(t) != c.gold || h.quantity(t, "rough_whetstone") != c.stone || h.level(t, sword.ID) != 0 ||
				h.count(t, `SELECT count(*) FROM enhance_tries`) != 0 {
				t.Fatal("a refused try took gold or stones, raised the weapon or kept a try")
			}
		})
	}
	t.Run("a try from +11 needs a spirit essence", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.funded(t, 100_000)
		h.add(t, uuidv7.NewString(), "rough_whetstone", 60)
		h.add(t, uuidv7.NewString(), "spirit_essence", 1)
		sword := h.added(t, "wooden_sword")
		h.raise(t, sword.ID, 0, 10)
		h.rolling(99, 99) // +11 fails, uses the one essence
		if _, err := h.enhance(uuidv7.NewString(), sword.ID, 10); err != nil {
			t.Fatal(err)
		}
		gold, stones := h.balance(t), h.quantity(t, "rough_whetstone")
		h.rolling()
		if _, err := h.enhance(uuidv7.NewString(), sword.ID, 10); !errors.Is(err, kernel.ErrNotEnoughItems) {
			t.Fatalf("%v; want ErrNotEnoughItems with no essence", err)
		}
		if h.balance(t) != gold || h.quantity(t, "rough_whetstone") != stones {
			t.Fatal("a refused try took gold or stones")
		}
	})
}

// A weapon at +15 is refused, and the costs by weapon level and grade are what the data says.
func TestTheCostsFollowTheWeaponsLevelAndTheLevelTried(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.funded(t, 10_000_000)
	h.add(t, uuidv7.NewString(), "starsteel_whetstone", 100)
	h.add(t, uuidv7.NewString(), "spirit_essence", 20)
	var weapon gamedata.Item
	for _, it := range h.data.Items() {
		if it.Tab == gamedata.Equip && it.Slot == gamedata.Weapon && it.MinLevel >= 22 {
			weapon = it
			break
		}
	}
	if weapon.ID == "" {
		t.Skip("no weapon of level 22 or over")
	}
	item := h.added(t, weapon.ID)
	rules := h.data.Enhance()
	for at := range gamedata.MaxEnhancement {
		try, _ := rules.TryFor(weapon.MinLevel, at)
		gold, stones := h.balance(t), h.quantity(t, "starsteel_whetstone")
		h.rolling(0)
		res, err := h.enhance(uuidv7.NewString(), item.ID, at)
		if err != nil || res.Enhanced.Result != model.EnhanceSucceeded {
			t.Fatalf("+%d: %+v, %v", at+1, res.Enhanced, err)
		}
		if got := gold - h.balance(t); got != try.Gold || stones-h.quantity(t, "starsteel_whetstone") != try.Stones {
			t.Fatalf(
				"+%d cost %d gold and %d stones; want %d and %d",
				at+1,
				got,
				stones-h.quantity(t, "starsteel_whetstone"),
				try.Gold,
				try.Stones,
			)
		}
	}
	if h.level(t, item.ID) != 15 {
		t.Fatalf("level %d; want 15", h.level(t, item.ID))
	}
	h.rolling()
	if _, err := h.enhance(uuidv7.NewString(), item.ID, 15); !errors.Is(err, kernel.ErrMaxEnhanced) {
		t.Fatalf("%v; want ErrMaxEnhanced at +15", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// A key sent bare, then with its k- prefix, is one key: the second call replays the first, and the try's unique index never sees it twice.
func TestAKeyWithAndWithoutItsPrefixIsOneKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	d := h.rolling(0)
	key := uuidv7.NewString()
	first, err := h.enhance(key, sword.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.enhance("k-"+key, sword.ID, 0)
	if err != nil || again.Enhanced == nil || again.Enhanced.Roll != first.Enhanced.Roll || len(d.draws) != 0 ||
		h.count(t, `SELECT count(*) FROM enhance_tries`) != 1 {
		t.Fatalf(
			"the prefixed retry: %+v, %v; want the first answer %+v and one try",
			again.Enhanced,
			err,
			first.Enhanced,
		)
	}
}

// A retried key replays the stored answer: no second roll, no second cost.
func TestARetriedKeyReplaysTheTryWithoutRollingAgain(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	sword := h.added(t, "wooden_sword")
	d := h.rolling(0) // one draw only: a second roll would panic
	key := uuidv7.NewString()
	first, err := h.enhance(key, sword.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	gold := h.balance(t)
	again, err := h.enhance(key, sword.ID, 0)
	if err != nil || again.Enhanced == nil || again.Enhanced.Result != first.Enhanced.Result ||
		again.Enhanced.Roll != first.Enhanced.Roll ||
		again.Revision != first.Revision {
		t.Fatalf("the retry: %+v, %v; want %+v", again.Enhanced, err, first.Enhanced)
	}
	if h.balance(t) != gold || h.level(t, sword.ID) != 1 || len(d.draws) != 0 ||
		h.count(t, `SELECT count(*) FROM enhance_tries`) != 1 {
		t.Fatal("the retry took more, rose again, or kept a second try")
	}
	// the same key for another try is a reused key
	if _, err := h.enhance(key, sword.ID, 1); !errors.Is(err, kernel.ErrIdempotencyKeyReused) {
		t.Fatalf("%v; want ErrKeyReused", err)
	}
	// a double click, a second key at the old level, is refused as stale
	if _, err := h.enhance(uuidv7.NewString(), sword.ID, 0); !errors.Is(err, kernel.ErrEnhanceStale) {
		t.Fatalf("%v; want ErrEnhanceStale", err)
	}
	checkInvariants(t, h.pool, h.data)
}

// Check 18 catches a level the tries don't account for, a try's costs left untaken, and a weapon broken but not destroyed.
func TestCheckEighteenCatchesAnEnhancementOutOfStep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct{ name, corrupt string }{
		{"a level no try gave", `UPDATE items SET enhancement = 3 WHERE template_id = 'wooden_sword'`},
		{"a try with no gold taken", `DELETE FROM wallet_events WHERE cause_type = 'enhance'`},
		{"a try with no stones taken", `DELETE FROM item_events WHERE cause_type = 'enhance' AND kind = 'used'`},
		{"a level on an armour", `UPDATE items SET enhancement = 1 WHERE template_id <> 'wooden_sword' AND template_id <> 'rough_whetstone' AND template_id <> 'spirit_essence'`},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.supplied(t)
			sword := h.added(t, "wooden_sword")
			h.added(t, "leather_cap")
			h.raise(t, sword.ID, 0, 1)
			checkInvariants(t, h.pool, h.data)
			if _, err := h.pool.Exec(ctx, c.corrupt); err != nil {
				t.Fatal(err)
			}
			got, err := itemtest.CheckInvariants(ctx, h.pool, h.data)
			if err != nil || !slices.ContainsFunc(got, func(m string) bool { return strings.HasPrefix(m, "18 ") }) {
				t.Fatalf("found %v, %v; want a mismatch of check 18", got, err)
			}
		})
	}
}

// enhancement.md section 2: a listing carries its weapon's level, which travels with it, and a browse can ask for a least level.
func TestAListedWeaponKeepsItsLevelAndABrowseCanAskForAtLeastOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.supplied(t)
	plain, raised := h.added(t, "wooden_sword"), h.added(t, "wooden_sword")
	h.raise(t, raised.ID, 0, 4)
	for _, id := range []kernel.ItemID{plain.ID, raised.ID} {
		if _, err := h.list(h.actor, id, 1, 500); err != nil {
			t.Fatal(err)
		}
	}
	levels := func(min int) []int {
		found, err := h.store.Listings(ctx, model.Search{PageSize: 50, MinEnhancement: min})
		if err != nil {
			t.Fatal(err)
		}
		var out []int
		for _, l := range found {
			out = append(out, l.Enhancement)
		}
		slices.Sort(out)
		return out
	}
	for min, want := range map[int][]int{0: {0, 4}, 1: {4}, 4: {4}, 5: nil} {
		if got := levels(min); !slices.Equal(got, want) {
			t.Errorf("a browse for at least +%d found levels %v; want %v", min, got, want)
		}
	}
	for _, l := range h.mine(t, h.actor) {
		if (l.Item == raised.ID) != (l.Enhancement == 4) {
			t.Errorf("the seller's own listing of %s shows level %d", l.Item, l.Enhancement)
		}
	}
}

// A sold listing shows the level its weapon had when it was sold, however the buyer enhances it after.
func TestASoldListingKeepsTheLevelItWasSoldAt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.supplied(t)
	buyer := h.other()
	h.fund(t, buyer, 1000)
	sword := h.added(t, "wooden_sword")
	h.raise(t, sword.ID, 0, 4)
	if _, err := h.list(h.actor, sword.ID, 1, 500); err != nil {
		t.Fatal(err)
	}
	listing := h.mine(t, h.actor)[0]
	if _, err := h.buyListing(buyer, listing.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.RaiseEnhancement(context.Background(), buyer.Character, sword.ID, 9); err != nil {
		t.Fatal(err)
	}
	sold := h.mine(t, h.actor)
	if len(sold) != 1 || sold[0].State != model.ListingSold || sold[0].Enhancement != 4 {
		t.Fatalf("the seller's listings %+v, want one sold at +4", sold)
	}
}

// The admin API raises a weapon's level with no try, only up: a worn one and a bagged one, never lower, never an armour, never past +15, never another character's; check 18 holds after it, and a try goes on from the raised level.
func TestRaisingAnEnhancementForTheAdminOnlyRaises(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	h.supplied(t)
	sword, spare := h.added(t, "wooden_sword"), h.added(t, "wooden_sword")
	if _, err := h.equip(uuidv7.NewString(), sword.ID, "weapon", 1); err != nil {
		t.Fatal(err)
	}
	cap := h.added(t, "leather_cap")
	theirs := h.give(t, h.other(), "wooden_sword", 1)
	raise := func(id kernel.ItemID, level int) (application.Changes, error) {
		return h.svc.RaiseEnhancement(ctx, h.actor.Character, id, level)
	}
	res, err := raise(sword.ID, 15)
	if err != nil || len(res.Equipment) != 1 || res.Equipment[0].Item.Enhancement != 15 || h.level(t, sword.ID) != 15 {
		t.Fatalf("a worn weapon raised: %+v, %v", res, err)
	}
	if _, err := raise(spare.ID, 7); err != nil || h.level(t, spare.ID) != 7 {
		t.Fatalf("a bagged weapon raised: %v, level %d", err, h.level(t, spare.ID))
	}
	events := h.count(t, `SELECT count(*) FROM item_events WHERE kind = 'enhanced' AND cause_type = 'admin'`)
	if res, err := raise(
		sword.ID,
		3,
	); err != nil || res.Revision != 0 || h.level(t, sword.ID) != 15 ||
		h.count(t, `SELECT count(*) FROM item_events WHERE kind = 'enhanced' AND cause_type = 'admin'`) != events {
		t.Fatalf("a lower level: %+v, %v; want it left as it is, with no event", res, err)
	}
	for name, c := range map[string]struct {
		id    kernel.ItemID
		level int
		want  error
	}{
		"an armour":              {cap.ID, 3, kernel.ErrNotAWeapon},
		"another's weapon":       {theirs.ID, 3, kernel.ErrItemNotFound},
		"past the highest level": {spare.ID, 16, kernel.ErrMaxEnhanced},
		"an item that isn't":     {kernel.NewItemID(), 3, kernel.ErrItemNotFound},
	} {
		if _, err := raise(c.id, c.level); !errors.Is(err, c.want) {
			t.Errorf("%s: %v; want %v", name, err, c.want)
		}
	}
	checkInvariants(t, h.pool, h.data)
	h.rolling(0) // a certain-or-not roll of 0 succeeds at any chance
	if res, err := h.enhance(uuidv7.NewString(), spare.ID, 7); err != nil || res.Enhanced.To != 8 {
		t.Fatalf("a try from the raised level: %+v, %v", res.Enhanced, err)
	}
	checkInvariants(t, h.pool, h.data)
}
