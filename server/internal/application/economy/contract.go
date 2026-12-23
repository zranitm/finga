package economy

import (
	"time"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
)

// Actor is the character a command is for, their account, and the connection it came on, by which a command at an NPC is judged.
type Actor struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
	Conn      string
}

// MoveRequest puts an item in a slot of a tab, or swaps it with what is there.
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

// WardrobeRequest turns an item that holds a wardrobe piece into the piece.
type WardrobeRequest struct {
	Key    string
	ItemID kernel.ItemID
}

// Role is what a command asks an NPC to be.
type Role int

// The roles: a shopkeeper keeps a shop, a broker the marketplace.
const (
	Shopkeeper Role = iota + 1
	Broker
)

// Shop is what a shopkeeper sells, in the order the shop lists it: potions, then gear.
type Shop struct {
	Items []ShopItem
}

// ShopItem is one thing a shop sells, at the price the item module charges.
type ShopItem struct {
	Template string
	Price    int64
}

// Sells reports whether the shop sells template.
func (s Shop) Sells(template string) bool {
	for _, it := range s.Items {
		if it.Template == template {
			return true
		}
	}
	return false
}

// ShopSale is an item the character sold, which they may buy back for Price.
type ShopSale struct {
	ID       uuid.UUID
	Template string
	Quantity int
	Price    int64
	Stats    *progression.ItemStats // what it rolled; nil for anything but equipment
}

// ShopOpened is a shop's answer to a visit: its stock and what the character may buy back.
type ShopOpened struct {
	Shop  Shop
	Sales []ShopSale
}

// ShopBuyRequest buys a count of a template from a shop.
type ShopBuyRequest struct {
	Key      string
	Template string
	Quantity int
}

// ShopSellRequest sells whole items to a shop.
type ShopSellRequest struct {
	Key     string
	ItemIDs []kernel.ItemID
}

// BuyBackRequest takes back an item sold.
type BuyBackRequest struct {
	Key  string
	Sale uuid.UUID
}

// ListRequest offers an inventory item on the marketplace for a price, the whole listing's.
type ListRequest struct {
	Key      string
	ItemID   kernel.ItemID
	Quantity int
	Price    int64
}

// UnlistRequest takes a listing back.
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
type CollectRequest struct {
	Key string
}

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
