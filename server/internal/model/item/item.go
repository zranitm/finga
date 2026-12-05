// Package item holds the item module's items, inventory slots, item events and errors.
package item

import (
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// The module's errors; the handler sends each as a contract reason.
var (
	ErrNotFound       = errors.New("item: not found")
	ErrSlotTaken      = errors.New("item: slot taken")
	ErrDifferentItem  = errors.New("item: slot holds a different item")
	ErrStackFull      = errors.New("item: the stack in that slot is full")
	ErrEquipTabFull   = errors.New("item: no free slot in the Equip tab")
	ErrUseTabFull     = errors.New("item: no free slot in the Use tab")
	ErrEtcTabFull     = errors.New("item: no free slot in the Etc tab")
	ErrKeyReused      = errors.New("item: idempotency key reused with other arguments")
	ErrBadKey         = errors.New("item: idempotency key is not a UUID")
	ErrBadCause       = errors.New("item: unknown cause type")
	ErrBadQuantity    = errors.New("item: bad quantity")
	ErrBadSlot        = errors.New("item: slot outside the tab")
	ErrWrongTab       = errors.New("item: item moved to another tab")
	ErrUnknownItem    = errors.New("item: unknown item template")
	ErrBadRoll        = errors.New("item: equipment needs a roll within its template's ranges, and nothing else takes one")
	ErrItemWorn       = errors.New("item: the item is worn; unequip it first")
	ErrLevelTooLow    = errors.New("item: the character's level is below the item's")
	ErrWrongClass     = errors.New("item: the item is for another class")
	ErrSTRTooLow      = errors.New("item: the item requires more STR than the character's own")
	ErrDEXTooLow      = errors.New("item: the item requires more DEX than the character's own")
	ErrINTTooLow      = errors.New("item: the item requires more INT than the character's own")
	ErrAGITooLow      = errors.New("item: the item requires more AGI than the character's own")
	ErrVITTooLow      = errors.New("item: the item requires more VIT than the character's own")
	ErrWrongEquipSlot = errors.New("item: the item doesn't go in that equip slot")
	ErrNotEquipment   = errors.New("item: only equipment can be worn")
	ErrNothingWorn    = errors.New("item: nothing is worn in that equip slot")
	ErrBadBatch       = errors.New("item: a batch holds nothing, more than one call takes, or the same item twice")
	ErrNotEnoughItems = errors.New("item: the inventory's stacks hold less than the hand-in asks for")
	ErrNotUsable      = errors.New("item: the item isn't the template named, or can't be used")
	ErrNotAPiece      = errors.New("item: the item holds no wardrobe piece")
	ErrPieceCollected = errors.New("item: the wardrobe has that piece")
	ErrUnknownPiece   = errors.New("item: a look's pick is no piece")
	ErrWrongLookSlot  = errors.New("item: a look's pick is a piece of another slot")
	ErrNotCollected   = errors.New("item: a look's pick is a piece the wardrobe hasn't collected")
	ErrWrongKind      = errors.New("item: a weapon look of a kind the class doesn't hold")
	ErrNotAWeapon     = errors.New("item: only a weapon is enhanced")
	ErrEnhanceStale   = errors.New("item: the weapon isn't at the level the try was asked for")
	ErrMaxEnhanced    = errors.New("item: the weapon is at the highest level")
)

// TabFull is the error for tab having no free slot.
func TabFull(tab gamedata.Tab) error {
	switch tab {
	case gamedata.Equip:
		return ErrEquipTabFull
	case gamedata.Use:
		return ErrUseTabFull
	default:
		return ErrEtcTabFull
	}
}

// SlotsPerTab is the inventory size of each tab.
const SlotsPerTab = 24

// Actor is who acts: the account scopes idempotency keys, the character owns the items.
type Actor struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
}

// Inventory is a character's items, those in its tabs then those it wears, as they stood at Revision, the count of their changes.
type Inventory struct {
	Revision     uint64
	Items        []Item
	Gold         int64 // the character's wallet, read with them
	GoldRevision int64 // the revision of that balance: the id of the wallet event that left it, 0 with none
}

// Item is an item instance in an inventory slot, or worn in an equip slot.
type Item struct {
	ID          kernel.ItemID
	TemplateID  string
	Owner       kernel.CharacterID
	Tab         gamedata.Tab
	Slot        int
	Quantity    int
	Stats       *progression.ItemStats // what it rolled; nil for anything but equipment
	EquipSlot   string                 // where it is worn; empty in the inventory, where Tab and Slot say where it is
	Enhancement int                    // a weapon's level, 0 to 15; 0 for anything else
}

// Worn reports whether the item is worn.
func (it Item) Worn() bool { return it.EquipSlot != "" }

// CauseType says what caused an item change.
type CauseType string

// The cause types.
const (
	CauseDrop      CauseType = "drop"
	CausePlayer    CauseType = "player"
	CauseStarter   CauseType = "starter"
	CauseQuest     CauseType = "quest"
	CausePromotion CauseType = "promotion" // a trainer's gift; the cause ID is the gift's key
	CauseMarket    CauseType = "market"    // listed, unlisted, sold or moved by the marketplace; the cause ID is the listing
	CauseShop      CauseType = "shop"      // bought from a shop or bought back, sold to one; the cause ID is the call's key, a buy-back's the sale's
	CauseTrade     CauseType = "trade"     // given or taken in a direct trade; the cause ID is the trade
	CauseEnhance   CauseType = "enhance"   // a forge try's whetstones and essence, its weapon's new level or breaking; the cause ID is the try's key
	CauseAdmin     CauseType = "admin"     // a level the admin API raised a weapon to, which no try gave
)

// Cause is the origin of a change: a drop, a player action, character creation, a quest handed in, or a promotion's gift.
type Cause struct {
	Type  CauseType
	ID    uuid.UUID // optional: the drop or request; a hand-in's key
	Quest string    // the quest handed in; set for CauseQuest alone
}

// EventKind is an item event's kind.
type EventKind string

// The event kinds.
const (
	EventCreated    EventKind = "created"
	EventStacked    EventKind = "stacked"
	EventSplit      EventKind = "split"
	EventMoved      EventKind = "moved"
	EventDiscarded  EventKind = "discarded"
	EventEquipped   EventKind = "equipped"
	EventUnequipped EventKind = "unequipped"
	EventHandedIn   EventKind = "handed_in"
	EventUsed       EventKind = "used"
	EventCollected  EventKind = "collected" // its last one, added to the wardrobe
	EventSold       EventKind = "sold"      // sold to a shop, which leaves it destroyed; on the marketplace, to its buyer, with no change of quantity
	EventTraded     EventKind = "traded"    // given to the other side of a direct trade, whole or the part of a stack
	EventListed     EventKind = "listed"    // offered on the marketplace: no change of quantity
	EventUnlisted   EventKind = "unlisted"  // back from the marketplace, to the inventory or to Collect
	EventEnhanced   EventKind = "enhanced"  // a weapon's level rose: no change of quantity
	EventBroken     EventKind = "broken"    // a weapon broke in a forge try, which leaves it destroyed
)

// Event is one line of an item's history.
type Event struct {
	ItemID        kernel.ItemID
	Kind          EventKind
	QuantityDelta int
	FromOwner     *kernel.CharacterID
	ToOwner       *kernel.CharacterID
	Cause         Cause
	OccurredAt    time.Time
}

// Slot is one changed inventory slot: Item is nil when it emptied.
type Slot struct {
	Tab  gamedata.Tab
	Slot int
	Item *Item
}

// WornSlot is one changed equip slot: Item is nil when it emptied.
type WornSlot struct {
	Slot string
	Item *Item
}

// Grant is a starter item for a class (classes.yaml).
type Grant = gamedata.Grant

// SortInventory orders an inventory by tab then slot, the worn items last by equip slot.
func SortInventory(inv []Item) {
	sort.Slice(inv, func(a, b int) bool {
		x, y := inv[a], inv[b]
		switch {
		case x.Worn() != y.Worn():
			return y.Worn()
		case x.Worn():
			return x.EquipSlot < y.EquipSlot
		case x.Tab != y.Tab:
			return x.Tab < y.Tab
		}
		return x.Slot < y.Slot
	})
}
