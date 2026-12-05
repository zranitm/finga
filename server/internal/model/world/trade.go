package world

import (
	"errors"
	"slices"

	"github.com/google/uuid"

	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// The trade rules a player breaks (economy.md section 4).
var (
	ErrTradeNobody   = errors.New("world: the player isn't on this map, near enough, or free to trade")
	ErrTradeBusy     = errors.New("world: one of the two is in a trade, or has an invite waiting")
	ErrNoTrade       = errors.New("world: no such trade is open for the player, or it ended")
	ErrTradeOrder    = errors.New("world: a side locks before the trade confirms, and both lock before either confirms")
	ErrTradeBadOffer = errors.New("world: an offer holds an item twice, a count below one, more items than a side may offer, or gold below nothing")
	ErrTradeApart    = errors.New("world: the two players are farther apart than a trade reaches")
	ErrTradeCombat   = errors.New("world: a player in combat can't invite to a trade")
)

// TradeEnd is why a trade ended.
type TradeEnd string

// The ends of a trade; Done is the swap, the others leave everything as it was.
const (
	TradeDone      TradeEnd = "done"
	TradeCancelled TradeEnd = "cancelled" // a player cancelled, or declined the invite
	TradeExpired   TradeEnd = "expired"   // the invite wasn't answered in time
	TradeCombat    TradeEnd = "combat"    // a player attacked, was hit or used a skill
	TradeDied      TradeEnd = "died"
	TradeLeft      TradeEnd = "left" // a player changed map or channel, or disconnected
	TradeApart     TradeEnd = "apart"
)

// TradeItem is an offered item as the other side sees it: whole, or the count of a stack offered.
type TradeItem struct {
	ID          kernel.ItemID
	Template    string
	Quantity    int
	Stats       *progression.ItemStats
	Enhancement int
}

// TradeOffer is what a side puts up: items from its inventory and gold.
type TradeOffer struct {
	Items []TradeItem
	Gold  int64
}

// TradeSide is one player's side of a trade.
type TradeSide struct {
	Character kernel.CharacterID
	Offer     TradeOffer
	Locked    bool
	Confirmed bool
}

// Trade is two players' trade, from its invite to its end: the invite waits for the other's answer, an open trade holds both offers, and a side locks, then both confirm, and the swap runs once both have.
// A change to either offer unlocks both sides, so a player confirms only what they see.
type Trade struct {
	ID      uuid.UUID
	Sides   [2]TradeSide // the inviter, then the invited
	Open    bool         // the invited accepted
	Expires uint64       // the tick an unanswered invite lapses
}

// Invite is a trade the first player offers the second, waiting for the answer.
func Invite(id uuid.UUID, from, to kernel.CharacterID, expires uint64) *Trade {
	return &Trade{ID: id, Sides: [2]TradeSide{{Character: from}, {Character: to}}, Expires: expires}
}

// Index is the side a character holds, or -1.
func (t *Trade) Index(who kernel.CharacterID) int {
	switch who {
	case t.Sides[0].Character:
		return 0
	case t.Sides[1].Character:
		return 1
	}
	return -1
}

// Other is the character on the other side from who.
func (t *Trade) Other(who kernel.CharacterID) kernel.CharacterID {
	return t.Sides[1-t.Index(who)].Character
}

// Accept opens the trade for the player invited; only they may, and only once.
func (t *Trade) Accept(who kernel.CharacterID) error {
	if t.Index(who) != 1 || t.Open {
		return ErrNoTrade
	}
	t.Open = true
	return nil
}

// Offer replaces who's offer with one already checked, and unlocks both sides.
func (t *Trade) Offer(who kernel.CharacterID, o TradeOffer) error {
	k := t.Index(who)
	if k < 0 || !t.Open {
		return ErrNoTrade
	}
	t.Sides[k].Offer = o
	t.unlock()
	return nil
}

// Lock locks who's side as it stands.
func (t *Trade) Lock(who kernel.CharacterID) error {
	k := t.Index(who)
	if k < 0 || !t.Open {
		return ErrNoTrade
	}
	t.Sides[k].Locked = true
	return nil
}

// Confirm confirms who's side, once both are locked; it reports whether both sides have now confirmed, which is when the swap runs.
func (t *Trade) Confirm(who kernel.CharacterID) (ready bool, err error) {
	k := t.Index(who)
	switch {
	case k < 0 || !t.Open:
		return false, ErrNoTrade
	case !t.Sides[0].Locked || !t.Sides[1].Locked:
		return false, ErrTradeOrder
	}
	t.Sides[k].Confirmed = true
	return t.Sides[0].Confirmed && t.Sides[1].Confirmed, nil
}

// Unlock unlocks both sides, as a change to an offer, or a swap that failed, does.
func (t *Trade) Unlock() { t.unlock() }

func (t *Trade) unlock() {
	for k := range t.Sides {
		t.Sides[k].Locked, t.Sides[k].Confirmed = false, false
	}
}

// Held is the items a character has offered, which they may not use, move, equip, discard, sell or list until the trade ends.
func (t *Trade) Held(who kernel.CharacterID) []kernel.ItemID {
	k := t.Index(who)
	if k < 0 {
		return nil
	}
	ids := make([]kernel.ItemID, 0, len(t.Sides[k].Offer.Items))
	for _, it := range t.Sides[k].Offer.Items {
		ids = append(ids, it.ID)
	}
	return ids
}

// CheckOffer refuses an offer of more than slots items, an item twice, a count below one, or gold below nothing.
func CheckOffer(asked []TradeAsk, gold int64, slots int) error {
	if gold < 0 || len(asked) > slots {
		return ErrTradeBadOffer
	}
	seen := make([]kernel.ItemID, 0, len(asked))
	for _, a := range asked {
		if a.Quantity < 1 || slices.Contains(seen, a.Item) {
			return ErrTradeBadOffer
		}
		seen = append(seen, a.Item)
	}
	return nil
}

// TradeAsk is an item and a count a player asked to offer, before the item module has said what they hold.
type TradeAsk struct {
	Item     kernel.ItemID
	Quantity int
}

// TradeKind is what a player does in a trade.
type TradeKind int

// The things a player does in a trade.
const (
	TradeInvite  TradeKind = iota // asks Target to trade
	TradeRespond                  // answers an invite: Accept
	TradeSet                      // puts up Items and Gold
	TradeLock
	TradeConfirm
	TradeCancel
)

// TradeAct is one message of a player's about a trade.
type TradeAct struct {
	Kind   TradeKind
	Trade  uuid.UUID          // all but an invite
	Target kernel.CharacterID // an invite
	Accept bool               // a response
	Items  []TradeAsk         // an offer
	Gold   int64              // an offer
}

// TradeCall is the swap asked of the item module once both sides confirmed: the trade's id is its key, and each side gives what it offered.
type TradeCall struct {
	Key  string
	Gave [2]TradeGiver
}

// TradeGiver is one side of the swap: who gives, and what.
type TradeGiver struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
	Items     []TradeAsk
	Gold      int64
}

// Traded is what the swap changed for each side, in the trade's side order.
type Traded struct {
	Sides [2]ShopResult
}

// ErrItemHeld is a use, move, equip, discard, sale or listing of an item offered in an open trade.
var ErrItemHeld = errors.New("world: the item is offered in an open trade")

// TradeInvited tells a player another invited them to trade, until the tick it lapses.
type TradeInvited struct {
	Tick    uint64
	Trade   uuid.UUID
	From    kernel.CharacterID
	Name    string
	Expires uint64
}

// TradeRefusal is why a swap was refused, and whose problem it was: the trade stays open and unlocked.
type TradeRefusal struct {
	Character kernel.CharacterID
	Reason    TradeRefusalReason
}

// TradeRefusalReason is what the refused side lacks.
type TradeRefusalReason string

// The refusals a swap names a side for; any other refusal is the confirmer's alone.
const (
	RefusedEquipTabFull  TradeRefusalReason = "equip_tab_full"
	RefusedUseTabFull    TradeRefusalReason = "use_tab_full"
	RefusedEtcTabFull    TradeRefusalReason = "etc_tab_full"
	RefusedNotEnoughGold TradeRefusalReason = "not_enough_gold"
)

// TradeState is a trade as both players see it: who is on each side, what they offer, and who has locked and confirmed. It is sent again at every change, to both.
type TradeState struct {
	Tick  uint64
	Trade uuid.UUID
	Open  bool // the invited accepted
	Sides [2]TradeSideView
	// Refused is set on the state a refused swap sends, to both players: whose tab or wallet it was.
	Refused *TradeRefusal
}

// TradeSideView is a side of a trade with its player's name, as the players are told it.
type TradeSideView struct {
	Character kernel.CharacterID
	Name      string
	Items     []TradeItem
	Gold      int64
	Locked    bool
	Confirmed bool
}

// TradeEnded tells a player their trade is over, and why; Done is the swap.
type TradeEnded struct {
	Tick   uint64
	Trade  uuid.UUID
	Reason TradeEnd
}

func (TradeInvited) event() {}
func (TradeState) event()   {}
func (TradeEnded) event()   {}
