package economy

import (
	"context"
	"slices"

	"finga/internal/model/kernel"
)

// shopOf is what the NPC sells, at its prices, in its order.
func (m *Module) shopOf(npc string) Shop {
	n, _ := m.content.NPC(npc)
	var shop Shop
	if n.Shop == nil {
		return shop
	}
	for _, id := range slices.Concat(n.Shop.Potions, n.Shop.Gear) {
		it, _ := m.content.Item(id)
		shop.Items = append(shop.Items, ShopItem{Template: id, Price: it.Price})
	}
	return shop
}

// ShopOpen is the stock of a shopkeeper within reach, at its prices, and what the character may buy back.
func (m *Module) ShopOpen(ctx context.Context, who Actor, npc string) (ShopOpened, error) {
	if err := m.world.Near(ctx, who, npc, Shopkeeper); err != nil {
		return ShopOpened{}, err
	}
	sales, err := within(ctx, "the buy-back list", func(ctx context.Context) ([]ShopSale, error) {
		return m.items.Sales(ctx, who)
	})
	if err != nil {
		return ShopOpened{}, err
	}
	return ShopOpened{Shop: m.shopOf(npc), Sales: sales}, nil
}

// ShopBuy buys a count of one of the shopkeeper's items; ErrUnknownItem for one it doesn't sell.
func (m *Module) ShopBuy(ctx context.Context, who Actor, npc string, r ShopBuyRequest) error {
	if err := m.world.Near(ctx, who, npc, Shopkeeper); err != nil {
		return err
	}
	if !m.shopOf(npc).Sells(r.Template) {
		return kernel.ErrUnknownItem
	}
	return withinDone(ctx, "a shop buy", func(ctx context.Context) error { return m.items.Buy(ctx, who, r) })
}

// ShopSell sells whole items to the shopkeeper; ErrItemHeld when a trade holds one.
func (m *Module) ShopSell(ctx context.Context, who Actor, npc string, r ShopSellRequest) error {
	if err := m.world.Near(ctx, who, npc, Shopkeeper); err != nil {
		return err
	}
	if m.world.Held(who.Character, r.ItemIDs...) {
		return kernel.ErrItemHeld
	}
	return withinDone(ctx, "a shop sale", func(ctx context.Context) error { return m.items.Sell(ctx, who, r) })
}

// ShopBuyBack takes back an item the character sold.
func (m *Module) ShopBuyBack(ctx context.Context, who Actor, npc string, r BuyBackRequest) error {
	if err := m.world.Near(ctx, who, npc, Shopkeeper); err != nil {
		return err
	}
	return withinDone(ctx, "a buy-back", func(ctx context.Context) error { return m.items.BuyBack(ctx, who, r) })
}

// MarketSearch is a page of the marketplace's listings, asked of a broker within reach.
func (m *Module) MarketSearch(ctx context.Context, who Actor, npc string, s MarketSearch) ([]Listing, error) {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return nil, err
	}
	return within(
		ctx,
		"a market browse",
		func(ctx context.Context) ([]Listing, error) { return m.items.Search(ctx, s) },
	)
}

// MarketMine is the character's own listings and what waits at their Collect, asked of a broker within reach.
func (m *Module) MarketMine(ctx context.Context, who Actor, npc string) (MarketMine, error) {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return MarketMine{}, err
	}
	return within(ctx, "a seller's list", func(ctx context.Context) (MarketMine, error) {
		return m.items.Mine(ctx, who.Character)
	})
}

// MarketList offers an inventory item for a price, at a broker within reach; ErrItemHeld when a trade holds it.
func (m *Module) MarketList(ctx context.Context, who Actor, npc string, r ListRequest) error {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return err
	}
	if m.world.Held(who.Character, r.ItemID) {
		return kernel.ErrItemHeld
	}
	return withinDone(ctx, "a listing", func(ctx context.Context) error { return m.items.List(ctx, who, r) })
}

// MarketUnlist takes a listing back, at a broker within reach.
func (m *Module) MarketUnlist(ctx context.Context, who Actor, npc string, r UnlistRequest) error {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return err
	}
	return withinDone(ctx, "an unlisting", func(ctx context.Context) error { return m.items.Unlist(ctx, who, r) })
}

// MarketBuy buys a whole listing, at a broker within reach; the item module tells the seller.
func (m *Module) MarketBuy(ctx context.Context, who Actor, npc string, r MarketBuyRequest) error {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return err
	}
	return withinDone(ctx, "a market buy", func(ctx context.Context) error { return m.items.MarketBuy(ctx, who, r) })
}

// MarketCollect moves what waits at Collect into the inventory, at a broker within reach.
func (m *Module) MarketCollect(ctx context.Context, who Actor, npc string, r CollectRequest) error {
	if err := m.world.Near(ctx, who, npc, Broker); err != nil {
		return err
	}
	return withinDone(ctx, "a collect", func(ctx context.Context) error { return m.items.Collect(ctx, who, r) })
}
