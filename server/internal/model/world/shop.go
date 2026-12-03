package world

import (
	"github.com/google/uuid"

	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// Shop is what a shopkeeper within reach sells, in the order the shop lists it: potions, then gear.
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

// ShopCall is a buy, a sale or a buy-back at a shop, under one key; the world fills what it knows of the character.
type ShopCall struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
	Key       string
	Template  string          // a buy
	Quantity  int             // a buy
	Items     []kernel.ItemID // a sale
	Sale      uuid.UUID       // a buy-back
	Item      kernel.ItemID   // an item to list
	Price     int64           // a listing's price
	Listing   uuid.UUID       // a listing to unlist or buy
}

// ShopResult is what a shop call changed: the inventory's slots, and the gold the call moved.
type ShopResult struct {
	Items  Inventory
	Wallet *Wallet
	Sold   *SoldNotice // a market buy: what its seller is to hear
}
