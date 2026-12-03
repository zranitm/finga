package instance

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// shopKind is what a shop message asks for.
type shopKind int

const (
	shopOpen shopKind = iota
	shopBuy
	shopSell
	shopBuyBack
)

// shopMsg asks a shopkeeper within reach to open, or for a buy, a sale or a buy-back; done hears it once it applies.
type shopMsg struct {
	id   kernel.CharacterID
	conn string
	npc  string
	kind shopKind
	call model.ShopCall
	done chan shopAnswer
}

// shopAnswer is a shop message's outcome; opened is a visit's.
type shopAnswer struct {
	opened model.ShopOpened
	err    error
}

// shopDoneMsg is the item module's answer to a shop call, which the tick applies.
type shopDoneMsg struct {
	id     kernel.CharacterID
	caller *player
	opened model.ShopOpened
	result model.ShopResult
	err    error
	done   chan shopAnswer
}

func (shopMsg) message()     {}
func (shopDoneMsg) message() {}

// ShopOpen is the shop of an NPC within reach and what the player may buy back.
func (i *Instance) ShopOpen(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.ShopOpened, error) {
	a, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: shopOpen})
	return a.opened, err
}

// ShopBuy buys a count of one of the NPC's items, and returns once the player has the inventory and the gold it changed.
func (i *Instance) ShopBuy(ctx context.Context, id kernel.CharacterID, conn, npc, key, template string, quantity int) error {
	_, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: shopBuy, call: model.ShopCall{Key: key, Template: template, Quantity: quantity}})
	return err
}

// ShopSell sells whole items to the NPC.
func (i *Instance) ShopSell(ctx context.Context, id kernel.CharacterID, conn, npc, key string, items []kernel.ItemID) error {
	_, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: shopSell, call: model.ShopCall{Key: key, Items: items}})
	return err
}

// ShopBuyBack takes back an item the player sold.
func (i *Instance) ShopBuyBack(ctx context.Context, id kernel.CharacterID, conn, npc, key string, sale uuid.UUID) error {
	_, err := i.askShop(ctx, shopMsg{id: id, conn: conn, npc: npc, kind: shopBuyBack, call: model.ShopCall{Key: key, Sale: sale}})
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
		return shopAnswer{}, model.ErrStopped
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
	if !ok || npc.Shop == nil { // an NPC that keeps no shop is no shopkeeper within reach
		m.done <- shopAnswer{err: model.ErrNpcOutOfReach}
		return
	}
	shop := i.shopOf(npc.ID)
	if m.kind == shopBuy && !shop.Sells(m.call.Template) {
		m.done <- shopAnswer{err: model.ErrNotInStock}
		return
	}
	c := m.call
	c.Account, c.Character = p.Account, p.ID
	submitted := i.deps.ItemCalls.Submit(func(ctx context.Context) {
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
			}
			return out, err
		})
		a.id, a.caller, a.err, a.done = m.id, p, err, m.done
		select {
		case i.inbox <- a:
		case <-ctx.Done(): // the map stopped first; its inbox may never drain
		}
	})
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
			p.private = append(p.private, model.InventoryChanged{Tick: i.tick, Revision: m.result.Items.Revision, Slots: m.result.Items.Slots})
		}
		if w := m.result.Wallet; w != nil {
			p.private = append(p.private, model.WalletChanged{Tick: i.tick, Balance: w.Balance, Delta: w.Delta, Cause: "shop"})
		}
		m.done <- shopAnswer{opened: m.opened}
	}
}
