package item

import (
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// ShopSale is one item a character sold to a shop, which it may buy back, at what the shop paid, until it logs out.
type ShopSale struct {
	ID       uuid.UUID
	Key      uuid.UUID // the sell call's key, the cause of its one gold credit
	Owner    kernel.CharacterID
	Item     kernel.ItemID // the item sold, destroyed with the sale
	Template string
	Quantity int
	Price    int64
	Stats    *progression.ItemStats // what the item rolled; nil for anything but equipment
	SoldAt   time.Time
}

// SaleState is where a sale stands.
type SaleState string

// The sale states: open until the item is bought back or the character logs out, or newer sales push it off the list.
const (
	SaleOpen       SaleState = "open"
	SaleBoughtBack SaleState = "bought_back"
	SaleCleared    SaleState = "cleared"
)
