package item

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// The marketplace's rules (economy.md section 5).
var (
	ErrListingGone     = errors.New("item: the listing is gone: sold, cancelled, expired or never there")
	ErrOwnListing      = errors.New("item: a seller can't buy their own listing")
	ErrTooManyListings = errors.New("item: the character has the most open listings already")
)

// ListingState is where a listing stands.
type ListingState string

// The listing states: open until it sells, is cancelled by its seller or expires.
const (
	ListingOpen      ListingState = "open"
	ListingSold      ListingState = "sold"
	ListingCancelled ListingState = "cancelled"
	ListingExpired   ListingState = "expired"
)

// Listing is an item offered on the marketplace, whole, for a price.
type Listing struct {
	ID          uuid.UUID
	Seller      kernel.CharacterID
	Item        kernel.ItemID // the item listed: its row stays, in the listed location, and moves to the buyer when it sells
	Template    string
	Quantity    int
	Price       int64
	Stats       *progression.ItemStats // what the item rolled; nil for anything but equipment
	Enhancement int                    // a weapon's level
	Kind        Kind
	Level       int
	Stars       int
	Class       kernel.Class // a weapon's; empty for any
	Name        string       // lower-cased, for the search by name
	State       ListingState
	ListedAt    time.Time
	Expires     time.Time
	Buyer       *kernel.CharacterID // set once it sold
	SoldAt      *time.Time
	Fee         int64 // what the sale destroyed; 0 until it sold
}

// MaxListingPrice is the most a listing asks: a quadrillion, which keeps the fee (a share of at most 50%) and every sum of prices far inside an int64. The economy has no maximum of its own.
const MaxListingPrice int64 = 1_000_000_000_000_000

// Kind is what a browse filters on: equipment by its slot kind, potions, materials and outfit pieces.
type Kind string

// The kinds besides an equipment slot's kind.
const (
	KindPotion   Kind = "potion"
	KindMaterial Kind = "material"
	KindPiece    Kind = "piece"
)

// KindOf is the kind a template is listed under.
func KindOf(t gamedata.Item, isPiece bool) Kind {
	switch {
	case isPiece:
		return KindPiece
	case t.Tab == gamedata.Equip:
		return Kind(t.Slot)
	case t.Usable():
		return KindPotion
	}
	return KindMaterial
}

// SortBy orders a search.
type SortBy string

// The sorts of a search.
const (
	SortPrice     SortBy = "price"
	SortUnitPrice SortBy = "unit_price"
	SortNewest    SortBy = "newest"
)

// Search is a browse: every filter optional, the page counted from 0.
type Search struct {
	Kinds          []Kind
	Name           string // a part of the name, any case
	MinLevel       int    // the least level an item needs, at or above
	MaxLevel       int    // at or below; 0 for no limit
	MinStars       int
	MaxStars       int // 0 for no limit
	Class          kernel.Class
	MinPrice       int64
	MaxPrice       int64  // 0 for no limit
	Stat           string // a rolled stat's name, with MinStat its least value
	MinStat        int
	MinEnhancement int // a weapon enhanced to at least this level
	Sort           SortBy
	Page           int
	PageSize       int
}

// SoldNotice is what the seller hears of a sale, online or not: what sold and for how much, the fee included.
type SoldNotice struct {
	Seller   kernel.CharacterID
	Listing  uuid.UUID
	Template string
	Quantity int
	Price    int64
	Fee      int64
	Balance  int64 // the seller's gold after the sale
	Revision int64 // the revision of that balance
}
