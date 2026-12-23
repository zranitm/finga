package item

import "finga/internal/model/kernel"

// Delivery is what the module tells a character on its own, beside the answer to their command.
//
//sumtype:decl
type Delivery interface{ delivery() }

// InventoryChanged says which slots a command changed and the inventory's revision after it.
type InventoryChanged struct {
	Changed  []Slot
	Revision uint64
}

// WalletChanged says a character's gold changed: the balance after, the change and what it was for, a shop or the market.
type WalletChanged struct {
	Balance  int64
	Delta    int64
	Cause    string
	Revision int64
}

// MarketSold tells a seller a listing of theirs sold: what, for how much, the fee destroyed and their gold after.
type MarketSold struct {
	Template string
	Quantity int
	Price    int64
	Fee      int64
	Balance  int64
}

func (InventoryChanged) delivery() {}
func (PiecesAdded) delivery()      {}
func (WalletChanged) delivery()    {}
func (MarketSold) delivery()       {}

// changed tells the character which slots a command changed, if it changed any; a replayed command tells them again.
func (m *Module) changed(actor Actor, res Result) {
	if len(res.Changed) > 0 {
		m.push.Push(kernel.ToCharacter(actor.Character), InventoryChanged{Changed: res.Changed, Revision: res.Revision})
	}
}

// The causes a gold change from a shop or the market gives the player.
const (
	causeShop   = "shop"
	causeMarket = "market"
)

// settled tells the character what a shop or market command changed, the slots and then the gold, under the cause, and returns the command's outcome as it is; a command that failed told no one. A replayed command tells them again.
func (m *Module) settled(actor Actor, res Result, err error, cause string) (Result, error) {
	if err != nil {
		return res, err
	}
	m.changed(actor, res)
	if w := res.Wallet; w != nil {
		m.push.Push(
			kernel.ToCharacter(actor.Character),
			WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: cause, Revision: w.Revision},
		)
	}
	return res, nil
}

// sold tells a seller their listing sold, the gold and then the notice, as their wallet stands; res.Sold is set only by the run that sold it, so a replayed buy tells the seller nothing.
func (m *Module) sold(res Result) {
	n := res.Sold
	if n == nil {
		return
	}
	to := kernel.ToCharacter(n.Seller)
	m.push.Push(to, WalletChanged{Balance: n.Balance, Delta: n.Price - n.Fee, Cause: causeMarket, Revision: n.Revision})
	m.push.Push(
		to,
		MarketSold{Template: n.Template, Quantity: n.Quantity, Price: n.Price, Fee: n.Fee, Balance: n.Balance},
	)
}
