package item

import (
	"context"

	"github.com/google/uuid"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/handler/transport"
	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
)

// Shops is the world's answer for a shop call: the shop of an NPC within reach of the character, which it checks each time.
type Shops interface {
	Shop(ctx context.Context, p world.Presence, npc string) (model.Shop, error)
}

// ShopItems is the item module as a shop calls it.
type ShopItems interface {
	ShopBuy(ctx context.Context, actor item.Actor, r item.ShopBuyRequest) (item.Result, error)
	ShopSell(ctx context.Context, actor item.Actor, r item.ShopSellRequest) (item.Result, error)
	BuyBack(ctx context.Context, actor item.Actor, r item.BuyBackRequest) (item.Result, error)
	Sales(ctx context.Context, owner kernel.CharacterID) ([]item.Sale, error)
}

// shopWS is the shop's client messages: the world says whether the character is within reach of a shopkeeper and what it sells, and the item module moves the gold and the items.
type shopWS struct {
	shops Shops
	items ShopItems
}

// ShopRoutes adds the shop's client messages to a Receiver.
func ShopRoutes(shops Shops, items ShopItems) transport.Routes {
	h := &shopWS{shops: shops, items: items}
	return func(r *transport.Receiver) {
		transport.Handle(r, "ShopOpen", h.open, r.Command(transport.LimitDialog, r.Respond)...)
		transport.Handle(r, "ShopBuy", h.buy, r.Command(transport.LimitInventory, r.Respond)...)
		transport.Handle(r, "ShopSell", h.sell, r.Command(transport.LimitInventory, r.Respond)...)
		transport.Handle(r, "ShopBuyBack", h.buyBack, r.Command(transport.LimitInventory, r.Respond)...)
	}
}

func presenceOf(c *transport.Context) world.Presence {
	s := c.Session.Session()
	return world.Presence{Character: s.Character(), Conn: s.ConnID(), Seq: c.Message.Seq}
}

// open answers with what the shopkeeper sells, at its prices, and what the character sold and may buy back.
func (h *shopWS) open(c *transport.Context, in *clientv1.ShopOpen) (any, error) {
	shop, err := h.shops.Shop(c.Ctx, presenceOf(c), in.GetNpcId())
	if err != nil {
		return nil, err
	}
	sales, err := h.items.Sales(c.Ctx, c.Session.Session().Character())
	if err != nil {
		return nil, err
	}
	return &clientv1.Response{Ok: true, Shop: shopStock(shop, sales)}, nil
}

// buy buys what the shopkeeper within reach sells; an item it doesn't sell is refused before the item module hears of it.
func (h *shopWS) buy(c *transport.Context, in *clientv1.ShopBuy) (any, error) {
	shop, err := h.shops.Shop(c.Ctx, presenceOf(c), in.GetNpcId())
	if err != nil {
		return nil, err
	}
	if !shop.Sells(in.GetTemplate()) {
		return nil, kernel.ErrUnknownItem
	}
	res, err := within(c.Ctx, "a shop buy", func(ctx context.Context) (item.Result, error) {
		return h.items.ShopBuy(ctx, actorOf(c), item.ShopBuyRequest{Key: in.GetIdempotencyKey(), TemplateID: in.GetTemplate(), Quantity: int(in.GetQuantity())})
	})
	return changed(res, err)
}

// sell sells to the shopkeeper within reach.
func (h *shopWS) sell(c *transport.Context, in *clientv1.ShopSell) (any, error) {
	if _, err := h.shops.Shop(c.Ctx, presenceOf(c), in.GetNpcId()); err != nil {
		return nil, err
	}
	ids := make([]kernel.ItemID, 0, len(in.GetItemIds()))
	for _, raw := range in.GetItemIds() {
		id, err := kernel.ParseItemID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	res, err := within(c.Ctx, "a shop sale", func(ctx context.Context) (item.Result, error) {
		return h.items.ShopSell(ctx, actorOf(c), item.ShopSellRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids})
	})
	return changed(res, err)
}

// buyBack takes back an item the character sold, at the shopkeeper within reach.
func (h *shopWS) buyBack(c *transport.Context, in *clientv1.ShopBuyBack) (any, error) {
	if _, err := h.shops.Shop(c.Ctx, presenceOf(c), in.GetNpcId()); err != nil {
		return nil, err
	}
	sale, err := uuid.Parse(in.GetSaleId())
	if err != nil {
		return nil, kernel.ErrItemNotFound
	}
	res, err := within(c.Ctx, "a buy-back", func(ctx context.Context) (item.Result, error) {
		return h.items.BuyBack(ctx, actorOf(c), item.BuyBackRequest{Key: in.GetIdempotencyKey(), Sale: sale})
	})
	return changed(res, err)
}

// shopStock is what a shop sells and what the character may buy back, as the client reads it.
func shopStock(shop model.Shop, sales []item.Sale) *clientv1.ShopStock {
	out := &clientv1.ShopStock{Items: make([]*clientv1.ShopItem, 0, len(shop.Items)), BuyBack: make([]*clientv1.ShopSale, 0, len(sales))}
	for _, it := range shop.Items {
		out.Items = append(out.Items, &clientv1.ShopItem{Template: it.Template, Price: it.Price})
	}
	for _, s := range sales {
		out.BuyBack = append(out.BuyBack, &clientv1.ShopSale{SaleId: s.ID.String(), Template: s.Template, Quantity: uint32(s.Quantity), Price: s.Price, Stats: transport.ItemStats(s.Stats)}) //nolint:gosec // a stack is small
	}
	return out
}
