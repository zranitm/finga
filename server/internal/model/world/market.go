package world

import (
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// Listing is an item offered on the marketplace, as a browse or a seller's own list shows it.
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

// MarketSearch is a browse: every filter optional, the page counted from 0.
type MarketSearch struct {
	Kinds          []string
	Name           string
	MinLevel       int
	MaxLevel       int
	MinStars       int
	MaxStars       int
	Class          kernel.Class
	MinPrice       int64
	MaxPrice       int64
	Stat           string
	MinStat        int
	MinEnhancement int
	Sort           string
	Page           int
}

// WaitingItem is an item at Collect.
type WaitingItem struct {
	Item        kernel.ItemID
	Template    string
	Quantity    int
	Stats       *progression.ItemStats
	Enhancement int
}

// MarketMine is a seller's open and sold listings and what waits at their Collect.
type MarketMine struct {
	Listings []Listing
	Waiting  []WaitingItem
}

// SoldNotice is what a sale's seller is told, online or not: what sold, the price and the fee, and their gold after.
type SoldNotice struct {
	Seller   kernel.CharacterID
	Template string
	Quantity int
	Price    int64
	Fee      int64
	Balance  int64
	Revision int64
}

// MarketSold tells a player a listing of theirs sold: the price, the fee destroyed and their gold after, which the wallet takes.
type MarketSold struct {
	Tick     uint64
	Template string
	Quantity int
	Price    int64
	Fee      int64
	Balance  int64
}

func (MarketSold) event() {}
