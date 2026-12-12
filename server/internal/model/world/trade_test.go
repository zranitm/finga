package world_test

import (
	"errors"
	"testing"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/pkg/uuidv7"
)

func open(t *testing.T) (*model.Trade, kernel.CharacterID, kernel.CharacterID) {
	t.Helper()
	ann, bob := kernel.NewCharacterID(), kernel.NewCharacterID()
	tr := model.Invite(uuidv7.New(), ann, bob, 100)
	if err := tr.Accept(bob); err != nil {
		t.Fatal(err)
	}
	return tr, ann, bob
}

// Only the player invited accepts, once; nothing is offered, locked or confirmed before.
func TestOnlyTheInvitedAcceptsAndNothingGoesBeforeIt(t *testing.T) {
	ann, bob := kernel.NewCharacterID(), kernel.NewCharacterID()
	tr := model.Invite(uuidv7.New(), ann, bob, 100)
	if err := tr.Offer(ann, model.TradeOffer{Gold: 5}); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("an offer before the answer: %v", err)
	}
	if err := tr.Lock(bob); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("a lock before the answer: %v", err)
	}
	if err := tr.Accept(ann); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("the inviter accepting: %v", err)
	}
	if err := tr.Accept(kernel.NewCharacterID()); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("a stranger accepting: %v", err)
	}
	if err := tr.Accept(bob); err != nil || tr.Accept(bob) == nil {
		t.Errorf("the invited accepting, then again: %v", err)
	}
}

// Both lock before either confirms, and the second confirm is the swap's.
func TestBothLockBeforeEitherConfirmsAndTheSecondConfirmIsTheSwaps(t *testing.T) {
	tr, ann, bob := open(t)
	if _, err := tr.Confirm(ann); !errors.Is(err, kernel.ErrTradeOrder) {
		t.Fatalf("a confirm before any lock: %v", err)
	}
	_ = tr.Lock(ann)
	if _, err := tr.Confirm(ann); !errors.Is(err, kernel.ErrTradeOrder) {
		t.Fatalf("a confirm with only one side locked: %v", err)
	}
	_ = tr.Lock(bob)
	if ready, err := tr.Confirm(bob); err != nil || ready {
		t.Fatalf("the first confirm: %v, ready %v", err, ready)
	}
	if ready, err := tr.Confirm(ann); err != nil || !ready {
		t.Fatalf("the second confirm: %v, ready %v; want the swap", err, ready)
	}
}

// A change to either offer unlocks both sides and drops both confirms, so a player confirms only what they see; a lock alone changes neither.
func TestAnOfferChangeUnlocksBothAndALockDoesnt(t *testing.T) {
	tr, ann, bob := open(t)
	_ = tr.Lock(ann)
	_ = tr.Lock(bob)
	if _, err := tr.Confirm(ann); err != nil {
		t.Fatal(err)
	}
	if err := tr.Offer(bob, model.TradeOffer{Gold: 9}); err != nil {
		t.Fatal(err)
	}
	for k, s := range tr.Sides {
		if s.Locked || s.Confirmed {
			t.Errorf("side %d still locked %v, confirmed %v after the offer changed", k, s.Locked, s.Confirmed)
		}
	}
	_ = tr.Lock(ann)
	if !tr.Sides[0].Locked || tr.Sides[1].Locked {
		t.Error("a lock changed more than its own side")
	}
	_ = tr.Lock(bob)
	_, _ = tr.Confirm(ann)
	tr.Unlock()
	if tr.Sides[0].Confirmed || tr.Sides[0].Locked {
		t.Error("Unlock left a side locked")
	}
}

func TestAStrangerDoesNothingInATrade(t *testing.T) {
	tr, _, _ := open(t)
	eve := kernel.NewCharacterID()
	if err := tr.Offer(eve, model.TradeOffer{}); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("offer: %v", err)
	}
	if err := tr.Lock(eve); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("lock: %v", err)
	}
	if _, err := tr.Confirm(eve); !errors.Is(err, kernel.ErrNoTrade) {
		t.Errorf("confirm: %v", err)
	}
	if tr.Held(eve) != nil || tr.Index(eve) != -1 {
		t.Error("a stranger holds a side")
	}
}

func TestHeldIsTheItemsASideOffered(t *testing.T) {
	tr, ann, bob := open(t)
	a, b := kernel.NewItemID(), kernel.NewItemID()
	_ = tr.Offer(ann, model.TradeOffer{Items: []model.TradeItem{{ID: a, Quantity: 1}, {ID: b, Quantity: 3}}})
	if got := tr.Held(ann); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("held %v", got)
	}
	if len(tr.Held(bob)) != 0 || tr.Other(ann) != bob {
		t.Error("the other side holds none")
	}
}

func TestCheckOfferRefusesWhatCantBeAnOffer(t *testing.T) {
	a, b := kernel.NewItemID(), kernel.NewItemID()
	one := func(it kernel.ItemID) model.TradeAsk { return model.TradeAsk{Item: it, Quantity: 1} }
	for name, c := range map[string]struct {
		asked []model.TradeAsk
		gold  int64
		slots int
		ok    bool
	}{
		"nothing":          {nil, 0, 8, true},
		"gold alone":       {nil, 50, 8, true},
		"two items":        {[]model.TradeAsk{one(a), one(b)}, 0, 8, true},
		"as many as slots": {[]model.TradeAsk{one(a), one(b)}, 0, 2, true},
		"too many":         {[]model.TradeAsk{one(a), one(b)}, 0, 1, false},
		"an item twice":    {[]model.TradeAsk{one(a), one(a)}, 0, 8, false},
		"a count of none":  {[]model.TradeAsk{{Item: a}}, 0, 8, false},
		"negative gold":    {nil, -1, 8, false},
	} {
		if err := model.CheckOffer(
			c.asked,
			c.gold,
			c.slots,
		); (err == nil) != c.ok ||
			(err != nil && !errors.Is(err, kernel.ErrTradeBadOffer)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
