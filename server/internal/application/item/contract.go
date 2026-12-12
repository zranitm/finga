package item

import (
	"strings"
	"time"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"

	"github.com/google/uuid"
)

// Actor is who a command acts for: the account, and the character whose inventory it changes.
type Actor struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
}

// CauseType says what caused an item change.
type CauseType string

// The causes a caller names; a quest's hand-in names its own.
const (
	CauseDrop      CauseType = "drop"
	CausePlayer    CauseType = "player"
	CauseStarter   CauseType = "starter"
	CausePromotion CauseType = "promotion" // a trainer's gift; the cause ID is the gift's key
)

// Cause is why items change, and the drop or request they changed for, if any.
type Cause struct {
	Type CauseType
	ID   uuid.UUID
}

// Item is an item in an inventory slot, or worn in an equip slot.
type Item struct {
	ID          kernel.ItemID
	TemplateID  string
	Tab         gamedata.Tab
	Slot        int
	Quantity    int
	Stats       *progression.ItemStats // what it rolled; nil for anything but equipment
	EquipSlot   string                 // where it is worn; empty in the inventory, where Tab and Slot say where it is
	Enhancement int                    // a weapon's level, 0 to 15
}

// Inventory is a character's items as they stood at Revision, the count of their changes.
type Inventory struct {
	Items        []Item
	Revision     uint64
	Gold         int64 // the character's wallet, read with them
	GoldRevision int64 // the revision of that balance, 0 with none
}

// Slot is one changed inventory slot; Item is nil when it emptied.
type Slot struct {
	Tab  gamedata.Tab
	Slot int
	Item *Item
}

// EquipSlot is one changed equip slot; Item is nil when it emptied.
type EquipSlot struct {
	Slot string
	Item *Item
}

// Result is what a command changed and the inventory's revision after it, 0 when it changed nothing.
type Result struct {
	Changed   []Slot
	Equipment []EquipSlot // the equip slots an equip, an unequip or a starter grant changed
	Worn      []Item      // after an equip or unequip, every item worn
	Revision  uint64
	Piece     string    // the piece an add to the wardrobe made
	Pieces    []string  // the pieces a hand-in gave, each new to the account
	Look      *Look     // a look worn, or the one a trainer's gift left
	Wallet    *Wallet   // the gold a credit or a debit moved, a gold line of an AddMany included
	Sold      *Sold     // a market buy: what its seller is to hear
	Enhanced  *Enhanced // a forge try's outcome
}

// Enhanced is a forge try's outcome, as the model keeps it.
type Enhanced = model.Enhanced

// EnhanceRequest tries to raise a weapon one level: the level At is the one its window showed, so a double click never tries twice.
type EnhanceRequest struct {
	Key    string
	ItemID kernel.ItemID
	At     int
}

// Sold is what a market sale's seller is told: what sold, for how much, the fee destroyed and their gold after.
type Sold struct {
	Seller   kernel.CharacterID
	Listing  uuid.UUID
	Template string
	Quantity int
	Price    int64
	Fee      int64
	Balance  int64
	Revision int64
}

// Wallet is a character's gold after a change, and the change: positive for a credit, negative for a debit.
type Wallet struct {
	Balance  int64
	Delta    int64
	Revision int64 // the id of the wallet event that left this balance, which only grows
}

// GoldCause says what moved gold; a caller names the one its change is for.
type GoldCause = model.GoldCause

// The gold causes (economy.md section 6).
const (
	GoldDrop    = model.GoldDrop
	GoldQuest   = model.GoldQuest
	GoldBoss    = model.GoldBoss
	GoldShop    = model.GoldShop
	GoldTrade   = model.GoldTrade
	GoldMarket  = model.GoldMarket
	GoldFee     = model.GoldFee
	GoldReset   = model.GoldReset
	GoldEnhance = model.GoldEnhance
)

// GoldRequest credits or debits gold, under an idempotency key; CauseID is the drop, quest, trade or listing it is for.
type GoldRequest struct {
	Key     string
	Amount  int64
	Cause   GoldCause
	CauseID uuid.UUID
}

// ShopBuyRequest buys a quantity of a template from a shop.
type ShopBuyRequest struct {
	Key        string
	TemplateID string
	Quantity   int
}

// ShopSellRequest sells whole items or stacks to a shop, all or none.
type ShopSellRequest struct {
	Key     string
	ItemIDs []kernel.ItemID
}

// BuyBackRequest takes back the item of an open sale.
type BuyBackRequest struct {
	Key  string
	Sale uuid.UUID
}

// Sale is an item the character sold to a shop and may buy back at Price, the gold the shop paid.
type Sale struct {
	ID       uuid.UUID
	Template string
	Quantity int
	Price    int64
	Stats    *progression.ItemStats // what it rolled; nil for anything but equipment
}

// Look is a character's five picks, each a piece id, "" keeping the class's own, at the count of its changes.
type Look struct {
	Outfit       string
	Headwear     string
	Face         string
	Weapon       string
	Wings        string
	HideHeadwear bool
	Revision     uint64 // 0 for a character that never set one; a request's is ignored
}

// The causes of pieces, as Piece.Cause and PieceGrant.Cause name them: an item added, a PvP rank reached, a quest handed in, a feat done, or an admin's unlock (which GrantPieces refuses: only UnlockPieces gives it).
const (
	PieceFromItem  = string(model.PieceFromItem)
	PieceFromRank  = string(model.PieceFromRank)
	PieceFromQuest = string(model.PieceFromQuest)
	PieceFromFeat  = string(model.PieceFromFeat)
	PieceFromAdmin = string(model.PieceFromAdmin)
)

// PieceGrant is a piece given outright for Cause, Ref naming which rank.
type PieceGrant struct {
	Piece string
	Cause string
	Ref   string
}

// Piece is a wardrobe entry: a piece the account collected, what gave it, and when.
type Piece struct {
	ID      string
	Cause   string         // item or rank; quest and feat come with their sources
	Item    *kernel.ItemID // the item added, for an item alone
	AddedAt time.Time
}

// WardrobeRequest adds an item's piece to the account's wardrobe.
type WardrobeRequest struct {
	Key    string
	ItemID kernel.ItemID
}

// LookRequest wears five picks, each a piece the account has collected or "" for the class's own.
type LookRequest struct {
	Key   string
	Look  Look
	Class kernel.Class // the character's live class, whose kind a weapon look must be
}

// AddRequest puts a quantity of a template in the inventory, under an idempotency key.
type AddRequest struct {
	Key        string // a UUID, optionally k- prefixed, as every key here
	TemplateID string
	Quantity   int
	Cause      Cause
	Stats      *progression.ItemStats // the drop's roll: required for equipment, refused on anything else
	Promotes   kernel.Class           // a trainer's gift: the class it promotes to; a weapon look it can't hold is cleared with the gift
	Gold       int64                  // a gold line of an AddMany: no template, the gold credited in the batch's transaction
	GoldCause  GoldCause              // what the gold is for; a drop's when empty
}

// Outcome is how one drop of an AddMany went: refused by the rule in Err, granted, or granted before under its key.
type Outcome struct {
	Err      error
	Replayed bool
	Result   Result  // a replayed drop's stored reply
	Wallet   *Wallet // a gold line's: the gold it moved and the balance it left, new or replayed
}

// Batch is what an AddMany did: each drop's outcome, in order, and the slots its new grants changed at the revision they took.
type Batch struct {
	Outcomes []Outcome
	Changed  []Slot
	Revision uint64 // 0 when nothing was granted
}

// MoveRequest moves an item to a slot of its tab.
type MoveRequest struct {
	Key    string
	ItemID kernel.ItemID
	Tab    gamedata.Tab
	Slot   int
}

// DiscardRequest destroys a whole item or part of a stack.
type DiscardRequest struct {
	Key      string
	ItemID   kernel.ItemID
	Quantity int
}

// DiscardManyRequest destroys whole items or stacks, all or none.
type DiscardManyRequest struct {
	Key     string
	ItemIDs []kernel.ItemID
}

// UseRequest takes one of a usable item from its stack; Template is what the caller believes it is.
type UseRequest struct {
	Key      string
	ItemID   kernel.ItemID
	Template string
}

// EquipRequest wears an inventory item.
type EquipRequest struct {
	Key       string
	ItemID    kernel.ItemID
	EquipSlot string // rings only: empty, the first empty slot of the item's kind, else the first
	Level     int    // the character's live level, class and own stats, which the item's requirements are checked against
	Class     kernel.Class
	Stats     gamedata.Stats
}

// UnequipRequest puts a worn item back in the Equip tab.
type UnequipRequest struct {
	Key       string
	EquipSlot string
	ToSlot    *int // nil: the first free slot
}

// HandInRequest takes what a quest's collect objectives ask for and gives its item rewards and its pieces, for the completion-th time it is handed in.
type HandInRequest struct {
	Quest      string
	Completion int
	Take       []gamedata.Grant
	Give       []Give
	Pieces     []string
	Gold       int64 // the quest's gold, credited with its rewards
}

// Give is one reward line; equipment comes one per line, with its roll.
type Give struct {
	TemplateID string
	Quantity   int
	Stats      *progression.ItemStats
}

// Completion names one completion of a quest.
type Completion struct {
	Quest      string
	Completion int
}

// HandedIn is one completion of a quest handed in, with the reply it got.
type HandedIn struct {
	Quest      string
	Completion int
	Result     Result
}

// checkKey accepts a canonical UUID, optionally k- prefixed, kept as sent so a retry across a deploy still finds it.
func checkKey(key string) error {
	id := strings.TrimPrefix(key, "k-")
	if len(id) != 36 {
		return kernel.ErrBadIdempotencyKey
	}
	if _, err := uuid.Parse(id); err != nil {
		return kernel.ErrBadIdempotencyKey
	}
	return nil
}

var causeTypes = map[CauseType]model.CauseType{
	CauseDrop:      model.CauseDrop,
	CausePlayer:    model.CausePlayer,
	CauseStarter:   model.CauseStarter,
	CausePromotion: model.CausePromotion,
}

// input checks the request's key and cause, in the order its handler does, so a request malformed both ways names the same fault.
func (r AddRequest) input(keyFirst bool) (AddInput, error) {
	t, ok := causeTypes[r.Cause.Type]
	err := checkKey(r.Key)
	switch {
	case err != nil && (keyFirst || ok):
		return AddInput{}, err
	case !ok:
		return AddInput{}, kernel.ErrBadCause
	}
	return AddInput{
		Key:        r.Key,
		TemplateID: r.TemplateID,
		Quantity:   r.Quantity,
		Cause:      model.Cause{Type: t, ID: r.Cause.ID},
		Stats:      r.Stats,
		Promotes:   r.Promotes,
		Gold:       r.Gold,
		GoldCause:  r.GoldCause,
	}, nil
}

func (r HandInRequest) input() HandInInput {
	in := HandInInput{Quest: r.Quest, Completion: r.Completion, Take: r.Take, Pieces: r.Pieces, Gold: r.Gold}
	for _, g := range r.Give {
		in.Give = append(in.Give, RewardLine(g))
	}
	return in
}

func itemOf(it model.Item) Item {
	return Item{
		ID:          it.ID,
		TemplateID:  it.TemplateID,
		Tab:         it.Tab,
		Slot:        it.Slot,
		Quantity:    it.Quantity,
		Stats:       it.Stats,
		EquipSlot:   it.EquipSlot,
		Enhancement: it.Enhancement,
	}
}

func itemsOf(its []model.Item) []Item {
	out := make([]Item, 0, len(its))
	for _, it := range its {
		out = append(out, itemOf(it))
	}
	return out
}

func itemAt(it *model.Item) *Item {
	if it == nil {
		return nil
	}
	out := itemOf(*it)
	return &out
}

func slotsOf(slots []model.Slot) []Slot {
	out := make([]Slot, 0, len(slots))
	for _, s := range slots {
		out = append(out, Slot{Tab: s.Tab, Slot: s.Slot, Item: itemAt(s.Item)})
	}
	return out
}

func resultOf(res Changes) Result {
	out := Result{
		Changed:  slotsOf(res.Changed),
		Worn:     itemsOf(res.Worn),
		Revision: res.Revision,
		Piece:    res.Piece,
		Pieces:   res.Pieces,
	}
	if w := res.Wallet; w != nil {
		out.Wallet = &Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}
	}
	if n := res.Sold; n != nil {
		out.Sold = &Sold{
			Seller:   n.Seller,
			Listing:  n.Listing,
			Template: n.Template,
			Quantity: n.Quantity,
			Price:    n.Price,
			Fee:      n.Fee,
			Balance:  n.Balance,
			Revision: n.Revision,
		}
	}
	out.Enhanced = res.Enhanced
	if res.Look != nil {
		look := Look(*res.Look)
		out.Look = &look
	}
	for _, s := range res.Equipment {
		out.Equipment = append(out.Equipment, EquipSlot{Slot: s.Slot, Item: itemAt(s.Item)})
	}
	return out
}

// ListRequest offers a quantity of an inventory item on the marketplace, the price the whole listing's.
type ListRequest struct {
	Key      string
	ItemID   kernel.ItemID
	Quantity int
	Price    int64
}

// UnlistRequest takes a listing back before it sells.
type UnlistRequest struct {
	Key     string
	Listing uuid.UUID
}

// MarketBuyRequest buys a whole listing.
type MarketBuyRequest struct {
	Key     string
	Listing uuid.UUID
}

// CollectRequest moves what waits at Collect into the inventory.
type CollectRequest struct{ Key string }

// SearchRequest is a browse: every filter optional, the page counted from 0.
type SearchRequest struct {
	Kinds          []string // equipment by its slot kind, potion, material or piece
	Name           string
	MinLevel       int
	MaxLevel       int
	MinStars       int
	MaxStars       int
	Class          kernel.Class
	MinPrice       int64
	MaxPrice       int64
	Stat           string // a rolled stat's name
	MinStat        int
	MinEnhancement int    // a weapon enhanced to at least this level
	Sort           string // price, unit_price or newest
	Page           int
}

func (r SearchRequest) model() model.Search {
	kinds := make([]model.Kind, 0, len(r.Kinds))
	for _, k := range r.Kinds {
		kinds = append(kinds, model.Kind(k))
	}
	return model.Search{
		Kinds:          kinds,
		Name:           r.Name,
		MinLevel:       r.MinLevel,
		MaxLevel:       r.MaxLevel,
		MinStars:       r.MinStars,
		MaxStars:       r.MaxStars,
		Class:          r.Class,
		MinPrice:       r.MinPrice,
		MaxPrice:       r.MaxPrice,
		Stat:           r.Stat,
		MinStat:        r.MinStat,
		MinEnhancement: r.MinEnhancement,
		Sort:           model.SortBy(r.Sort),
		Page:           r.Page,
	}
}

// Listing is an item offered on the marketplace.
type Listing struct {
	ID          uuid.UUID
	Seller      kernel.CharacterID
	Template    string
	Quantity    int
	Price       int64
	Stats       *progression.ItemStats // what it rolled; nil for anything but equipment
	Enhancement int                    // a weapon's level
	State       string                 // open or sold
	ListedAt    time.Time
	Expires     time.Time
	SoldAt      *time.Time
	Fee         int64 // what its sale destroyed
}

func listingsOf(found []model.Listing) []Listing {
	out := make([]Listing, 0, len(found))
	for _, l := range found {
		out = append(
			out,
			Listing{
				ID:          l.ID,
				Seller:      l.Seller,
				Template:    l.Template,
				Quantity:    l.Quantity,
				Price:       l.Price,
				Stats:       l.Stats,
				Enhancement: l.Enhancement,
				State:       string(l.State),
				ListedAt:    l.ListedAt,
				Expires:     l.Expires,
				SoldAt:      l.SoldAt,
				Fee:         l.Fee,
			},
		)
	}
	return out
}
