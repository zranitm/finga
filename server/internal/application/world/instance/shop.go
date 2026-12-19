package instance

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"finga/internal/model/kernel"
	model "finga/internal/model/world"
	"finga/pkg/transient"
)

// shopKind is what a shop message asks for.
type shopKind int

const (
	shopOpen shopKind = iota
	shopBuy
	shopSell
	shopBuyBack
	marketSearch
	marketMine
	marketList
	marketUnlist
	marketBuy
	marketCollect
)

// market reports whether the message is for a broker, not a shopkeeper.
func (k shopKind) market() bool { return k >= marketSearch }

// shopMsg asks a shopkeeper within reach to open, or for a buy, a sale or a buy-back; done hears it once it applies.
type shopMsg struct {
	id     kernel.CharacterID
	conn   string
	npc    string
	kind   shopKind
	call   model.ShopCall
	search model.MarketSearch
	done   chan shopAnswer
}

// shopAnswer is a shop message's outcome: a visit's opening, a browse's listings, or a seller's own.
type shopAnswer struct {
	opened   model.ShopOpened
	listings []model.Listing
	mine     model.MarketMine
	err      error
}

// shopDoneMsg is the item module's answer to a shop call, which the tick applies.
type shopDoneMsg struct {
	kind     shopKind
	id       kernel.CharacterID
	caller   *player
	opened   model.ShopOpened
	listings []model.Listing
	mine     model.MarketMine
	result   model.ShopResult
	err      error
	done     chan shopAnswer
}

func (m shopMsg) apply(i *Instance) {
	i.startShop(m)
}
func (m shopDoneMsg) apply(i *Instance) {
	i.settleShop(m)
}
func (m soldMsg) apply(i *Instance) {
	i.settleSold(m)
}

// ShopOpen is the shop of an NPC within reach and what the player may buy back.
func (i *Instance) ShopOpen(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.ShopOpened, error) {
	a, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: shopOpen})
	return a.opened, err
}

// ShopBuy buys a count of one of the NPC's items, and returns once the player has the inventory and the gold it changed.
func (i *Instance) ShopBuy(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key, template string,
	quantity int,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{
			id:   id,
			conn: conn,
			npc:  npc,
			kind: shopBuy,
			call: model.ShopCall{Key: key, Template: template, Quantity: quantity},
		},
	)
	return err
}

// ShopSell sells whole items to the NPC.
func (i *Instance) ShopSell(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	items []kernel.ItemID,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{id: id, conn: conn, npc: npc, kind: shopSell, call: model.ShopCall{Key: key, Items: items}},
	)
	return err
}

// ShopBuyBack takes back an item the player sold.
func (i *Instance) ShopBuyBack(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	sale uuid.UUID,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{id: id, conn: conn, npc: npc, kind: shopBuyBack, call: model.ShopCall{Key: key, Sale: sale}},
	)
	return err
}

// MarketSearch is a page of the marketplace's listings, asked of a broker within reach.
func (i *Instance) MarketSearch(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc string,
	s model.MarketSearch,
) ([]model.Listing, error) {
	a, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: marketSearch, search: s})
	return a.listings, err
}

// MarketMine is the player's own listings and what waits at their Collect, asked of a broker within reach.
func (i *Instance) MarketMine(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.MarketMine, error) {
	a, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: marketMine})
	return a.mine, err
}

// MarketList offers an inventory item for a price, at a broker within reach.
func (i *Instance) MarketList(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	item kernel.ItemID,
	quantity int,
	price int64,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{
			id:   id,
			conn: conn,
			npc:  npc,
			kind: marketList,
			call: model.ShopCall{Key: key, Item: item, Quantity: quantity, Price: price},
		},
	)
	return err
}

// MarketUnlist takes a listing back, at a broker within reach.
func (i *Instance) MarketUnlist(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	listing uuid.UUID,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{id: id, conn: conn, npc: npc, kind: marketUnlist, call: model.ShopCall{Key: key, Listing: listing}},
	)
	return err
}

// MarketBuy buys a whole listing, at a broker within reach.
func (i *Instance) MarketBuy(
	ctx context.Context,
	id kernel.CharacterID,
	conn, npc, key string,
	listing uuid.UUID,
) error {
	_, err := i.askShop(
		ctx,
		shopMsg{id: id, conn: conn, npc: npc, kind: marketBuy, call: model.ShopCall{Key: key, Listing: listing}},
	)
	return err
}

// MarketCollect moves what waits at Collect into the inventory, at a broker within reach.
func (i *Instance) MarketCollect(ctx context.Context, id kernel.CharacterID, conn, npc, key string) error {
	_, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: marketCollect, call: model.ShopCall{Key: key}})
	return err
}

func (i *Instance) askShop(ctx context.Context, m shopMsg) (shopAnswer, error) {
	m.done = make(chan shopAnswer, 1)
	ctx, cancel := answering(ctx, "a shop call")
	defer cancel()
	if err := i.post(m); err != nil {
		return shopAnswer{}, err
	}
	select {
	case a := <-m.done:
		return a, a.err
	case <-ctx.Done():
		return shopAnswer{}, context.Cause(ctx)
	case <-i.stopped:
		return shopAnswer{}, kernel.ErrWorldStopped
	}
}

// shopOf is what the NPC sells, at its prices, in its order.
func (i *Instance) shopOf(npc string) model.Shop {
	n, _ := i.data.NPC(npc)
	var shop model.Shop
	for _, id := range append(slices.Clone(n.Shop.Potions), n.Shop.Gear...) {
		it, _ := i.data.Item(id)
		shop.Items = append(shop.Items, model.ShopItem{Template: id, Price: it.Price})
	}
	return shop
}

// startShop checks the player is alive and within reach of a shopkeeper that sells what is asked, each time, then has a worker make the call; the player stays on the map until its answer settles.
func (i *Instance) startShop(m shopMsg) {
	p, err := i.alive(m.id, m.conn)
	if err != nil {
		m.done <- shopAnswer{err: err}
		return
	}
	npc, ok := i.reachable(p, m.npc)
	if !ok || (!m.kind.market() && npc.Shop == nil) ||
		(m.kind.market() && !npc.Broker) { // an NPC of the wrong sort is no shopkeeper, or no broker, within reach
		m.done <- shopAnswer{err: kernel.ErrNpcOutOfReach}
		return
	}
	var shop model.Shop
	if !m.kind.market() {
		shop = i.shopOf(npc.ID)
	}
	if m.kind == shopBuy && !shop.Sells(m.call.Template) {
		m.done <- shopAnswer{err: kernel.ErrUnknownItem}
		return
	}
	if (m.kind == shopSell && i.held(p, m.call.Items...)) || (m.kind == marketList && i.held(p, m.call.Item)) {
		m.done <- shopAnswer{err: kernel.ErrItemHeld}
		return
	}
	c := m.call
	c.Account, c.Character = p.Account, p.ID
	settle := func(ctx context.Context, a shopDoneMsg, err error) {
		a.kind, a.id, a.caller, a.err, a.done = m.kind, m.id, p, err, m.done
		i.answerTo(ctx, a)
	}
	submitted := i.deps.ItemCalls.Submit("shop", func(ctx context.Context) {
		a, err := itemCall(ctx, "the shop", func(ctx context.Context) (shopDoneMsg, error) {
			var out shopDoneMsg
			var err error
			switch m.kind {
			case shopOpen:
				out.opened.Shop = shop
				out.opened.Sales, err = i.deps.Shopping.Sales(ctx, c.Character)
			case shopBuy:
				out.result, err = i.deps.Shopping.Buy(ctx, c)
			case shopSell:
				out.result, err = i.deps.Shopping.Sell(ctx, c)
			case shopBuyBack:
				out.result, err = i.deps.Shopping.BuyBack(ctx, c)
			case marketSearch:
				out.listings, err = i.deps.Shopping.Search(ctx, m.search)
			case marketMine:
				out.mine, err = i.deps.Shopping.Mine(ctx, c.Character)
			case marketList:
				out.result, err = i.deps.Shopping.List(ctx, c)
			case marketUnlist:
				out.result, err = i.deps.Shopping.Unlist(ctx, c)
			case marketBuy:
				out.result, err = i.deps.Shopping.MarketBuy(ctx, c)
			case marketCollect:
				out.result, err = i.deps.Shopping.Collect(ctx, c)
			}
			return out, err
		})
		settle(ctx, a, err)
	}, func(ctx context.Context, err error) { settle(ctx, shopDoneMsg{}, err) })
	if !submitted {
		m.done <- shopAnswer{err: fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)}
		return
	}
	p.itemCalls++
}

// settleShop tells the player what the call changed, the slots and the gold; a call that failed changed nothing the player hears of.
func (i *Instance) settleShop(m shopDoneMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller { // a join again, even through the same connection, starts its own count
		p.itemCalls--
	}
	switch {
	case m.err != nil:
		m.done <- shopAnswer{err: m.err}
	case !ok:
		// The item module took what it took: the next join's Welcome holds it.
		m.done <- shopAnswer{err: fmt.Errorf("%w: the character left the map before the shop call applied", transient.ErrUnavailable)}
	default:
		if len(m.result.Items.Slots) > 0 {
			i.only(
				p,
				i.deps.Push.InventoryChanged(
					model.InventoryChanged{Revision: m.result.Items.Revision, Slots: m.result.Items.Slots},
				),
			)
		}
		if w := m.result.Wallet; w != nil {
			cause := "shop"
			if m.kind.market() {
				cause = "market"
			}
			i.only(
				p,
				i.deps.Push.WalletChanged(
					model.WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: cause, Revision: w.Revision},
				),
			)
		}
		if n := m.result.Sold; n != nil && i.deps.Notify != nil {
			i.deps.Notify.Sold(*n) // the seller hears, wherever they are
		}
		m.done <- shopAnswer{opened: m.opened, listings: m.listings, mine: m.mine}
	}
}

// soldMsg tells a player a listing of theirs sold, from the map of the buyer or any other.
type soldMsg struct{ notice model.SoldNotice }

// TellSold tells the player of a sale of their listing, as the world finds their map; it never waits, and a map too busy to take it leaves the player to the Sold list.
func (i *Instance) TellSold(n model.SoldNotice) error {
	return i.post(soldMsg{notice: n})
}

// settleSold gives the seller what the sale made: the notice and the gold, as their wallet says it stands.
func (i *Instance) settleSold(m soldMsg) {
	p, ok := i.players[m.notice.Seller]
	if !ok {
		return
	}
	n := m.notice
	i.only(
		p,
		i.deps.Push.WalletChanged(
			model.WalletChanged{Balance: n.Balance, Delta: n.Price - n.Fee, Cause: "market", Revision: n.Revision},
		),
	)
	i.only(
		p,
		i.deps.Push.MarketSold(
			model.MarketSold{
				Template: n.Template,
				Quantity: n.Quantity,
				Price:    n.Price,
				Fee:      n.Fee,
				Balance:  n.Balance,
			},
		),
	)
}
