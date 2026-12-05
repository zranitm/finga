package gamedata

import (
	"slices"
	"time"

	"finga/internal/shared/kernel"
)

// Tab is an inventory tab, which is also the item type.
type Tab string

// The three tabs.
const (
	Equip Tab = "equip"
	Use   Tab = "use"
	Etc   Tab = "etc"
)

// SlotKind is what an equipment item names as its slot; every equip slot of that kind takes it.
type SlotKind string

// Weapon is the slot kind of weapons, the only equipment that may keep a class.
const Weapon SlotKind = "weapon"

// EquipSlot is one of the slots a character wears equipment in.
type EquipSlot struct {
	ID   string
	Name string
	Kind SlotKind
}

// Range is what a stat rolls between, both ends included; the zero Range is a stat the item doesn't give.
type Range struct {
	Min, Max int
}

// Rolls are the range of each stat an equipment item gives.
type Rolls = StatSet[Range]

// Item is an item template.
type Item struct {
	ID          string
	Name        string
	Tab         Tab
	Stars       int // 1 to 7, the same for every copy
	Description string
	Slot        SlotKind     // equipment only
	Class       kernel.Class // weapons only; empty: any class
	MinLevel    int
	Requires    Stats // equipment only: the least of each primary stat a character's own stats must reach
	Rolls       Rolls // equipment only: each copy rolls its stats in these ranges when it drops
	HealHP      int   // consumables
	MaxStack    int   // 1 for equipment, 100 for the rest
	Price       int64 // what a shop asks, in gold; it buys at a share of it
}

// Usable reports whether the item is used from the Use tab: a potion, restoring HP.
func (it Item) Usable() bool { return it.Tab == Use && it.HealHP > 0 }

// Items lists every item template in file order.
func (d *Data) Items() []Item { return d.p.Items }

// Item finds an item template.
func (d *Data) Item(id string) (Item, bool) { return find(d.p.Items, d.itemIdx, id) }

// EquipSlots lists the slots a character wears equipment in, in file order.
func (d *Data) EquipSlots() []EquipSlot { return d.p.EquipSlots }

// EquipSlot finds an equip slot.
func (d *Data) EquipSlot(id string) (EquipSlot, bool) {
	k := slices.IndexFunc(d.p.EquipSlots, func(s EquipSlot) bool { return s.ID == id })
	if k < 0 {
		return EquipSlot{}, false
	}
	return d.p.EquipSlots[k], true
}

// Economy is gold's rules (economy.yaml).
type Economy struct {
	ShopBuyDivisor int64   // a shop buys at an item's price over this
	Buyback        int     // the sales a character may buy back
	StarPrices     []int64 // an outfit piece's price by its stars, 1 to 7
	Gold           Gold    // what kills, boss boxes, quests and resets pay or cost
	Market         Market  // the marketplace's fee, limit and life
	Trade          Trade   // a direct trade's size, reach and invite
}

// Trade is a direct trade's rules (economy.md section 4).
type Trade struct {
	Slots  int           // the items one side offers at most
	Reach  float64       // metres the two players may be apart
	Invite time.Duration // how long an invite waits for its answer
}

// Market is the marketplace's rules (economy.md section 5).
type Market struct {
	FeePercent  int64         // the share of a sale's price that leaves the game, rounded down
	MaxListings int           // a character's open listings at most
	Life        time.Duration // how long a listing lasts before its item waits at Collect
	Page        int           // the listings a search answers with
}

// Fee is the gold a sale of price destroys: its share, rounded down.
func (m Market) Fee(price int64) int64 { return price * m.FeePercent / 100 }

// Gold is what kills, boss boxes, quests and stat resets pay or cost, each as a multiple of a level.
type Gold struct {
	KillNormal float64 // a normal mob's kill, times its level
	KillElite  float64 // an elite's
	KillSpread float64 // a kill's gold is rolled this share either side of its middle
	Box        float64 // a field boss's box, for each eligible player, times the boss's level
	Quest      float64 // a quest's gold, times its least level
	Reset      float64 // a stat reset after the free one, times the character's level
}

// SellPrice is what a shop pays for one of an item: a share of its price, rounded down, at least 1 so a sale always pays.
func (e Economy) SellPrice(it Item) int64 { return max(it.Price/e.ShopBuyDivisor, 1) }
