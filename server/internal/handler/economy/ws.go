// Package economy is the economy module's handler: the inventory commands, and the shop and market ones, of the client's WebSocket.
package economy

import (
	"context"

	"github.com/google/uuid"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/economy"
	"finga/internal/handler/transport/ws"
	"finga/internal/infra/push/message"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// Economy is the economy module as the client's messages call it.
type Economy interface {
	Move(ctx context.Context, actor economy.Actor, r economy.MoveRequest) error
	Discard(ctx context.Context, actor economy.Actor, r economy.DiscardRequest) error
	DiscardMany(ctx context.Context, actor economy.Actor, r economy.DiscardManyRequest) error
	AddToWardrobe(ctx context.Context, actor economy.Actor, r economy.WardrobeRequest) error
	ShopOpen(ctx context.Context, actor economy.Actor, npc string) (economy.ShopOpened, error)
	ShopBuy(ctx context.Context, actor economy.Actor, npc string, r economy.ShopBuyRequest) error
	ShopSell(ctx context.Context, actor economy.Actor, npc string, r economy.ShopSellRequest) error
	ShopBuyBack(ctx context.Context, actor economy.Actor, npc string, r economy.BuyBackRequest) error
	MarketSearch(
		ctx context.Context,
		actor economy.Actor,
		npc string,
		s economy.MarketSearch,
	) ([]economy.Listing, error)
	MarketMine(ctx context.Context, actor economy.Actor, npc string) (economy.MarketMine, error)
	MarketList(ctx context.Context, actor economy.Actor, npc string, r economy.ListRequest) error
	MarketUnlist(ctx context.Context, actor economy.Actor, npc string, r economy.UnlistRequest) error
	MarketBuy(ctx context.Context, actor economy.Actor, npc string, r economy.MarketBuyRequest) error
	MarketCollect(ctx context.Context, actor economy.Actor, npc string, r economy.CollectRequest) error
}

// ws is the module's client messages: client to server.
type wsHandler struct {
	economy Economy
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(e Economy) ws.Routes {
	h := &wsHandler{economy: e}
	return func(r *ws.Server) {
		r.Handle(
			"InventoryMove",
			h.inventoryMove,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"InventoryDiscard",
			h.inventoryDiscard,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"InventoryDiscardMany",
			h.inventoryDiscardMany,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"AddToWardrobe",
			h.addToWardrobe,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"ShopOpen",
			h.shopOpen,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitDialog, Use: r.Default()},
		)
		r.Handle(
			"ShopBuy",
			h.shopBuy,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"ShopSell",
			h.shopSell,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"MarketSearch",
			h.marketSearch,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitDialog, Use: r.Default()},
		)
		r.Handle(
			"MarketMine",
			h.marketMine,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitDialog, Use: r.Default()},
		)
		r.Handle(
			"MarketList",
			h.marketList,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"MarketUnlist",
			h.marketUnlist,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"MarketBuy",
			h.marketBuy,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"MarketCollect",
			h.marketCollect,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
		r.Handle(
			"ShopBuyBack",
			h.shopBuyBack,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitInventory, Use: r.Default()},
		)
	}
}

func actorOf(c *ws.Context) economy.Actor {
	a := c.Session.Session().Actor()
	return economy.Actor{Account: a.Account, Character: a.Character, Conn: c.Session.Session().ConnID()}
}

func (h *wsHandler) inventoryMove(c *ws.Context, in *clientv1.InventoryMove) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.Move(
		c.Ctx,
		actorOf(c),
		economy.MoveRequest{
			Key:    in.GetIdempotencyKey(),
			ItemID: id,
			Tab:    gamedata.Tab(in.GetTab()),
			Slot:   int(in.GetSlot()),
		},
	)
}

func (h *wsHandler) inventoryDiscard(c *ws.Context, in *clientv1.InventoryDiscard) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.Discard(
		c.Ctx,
		actorOf(c),
		economy.DiscardRequest{Key: in.GetIdempotencyKey(), ItemID: id, Quantity: int(in.GetQuantity())},
	)
}

func (h *wsHandler) inventoryDiscardMany(c *ws.Context, in *clientv1.InventoryDiscardMany) (*clientv1.Response, error) {
	ids := make([]kernel.ItemID, 0, len(in.GetItemIds()))
	for _, raw := range in.GetItemIds() {
		id, err := kernel.ParseItemID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return nil, h.economy.DiscardMany(
		c.Ctx,
		actorOf(c),
		economy.DiscardManyRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids},
	)
}

// addToWardrobe answers ok; the slot it took from and the piece reach the player through the item module's push, as a grant's would.
func (h *wsHandler) addToWardrobe(c *ws.Context, in *clientv1.AddToWardrobe) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.AddToWardrobe(
		c.Ctx,
		actorOf(c),
		economy.WardrobeRequest{Key: in.GetIdempotencyKey(), ItemID: id},
	)
}

// shopOpen answers with what the shopkeeper within reach sells, at its prices, and what the character may buy back.
func (h *wsHandler) shopOpen(c *ws.Context, in *clientv1.ShopOpen) (*clientv1.Response, error) {
	opened, err := h.economy.ShopOpen(c.Ctx, actorOf(c), in.GetNpcId())
	if err != nil {
		return nil, err
	}
	return &clientv1.Response{Ok: true, Shop: shopStock(opened)}, nil
}

// shopBuy, shopSell and shopBuyBack answer once the item module did, and the player has the slots and the gold it changed, which come as InventoryChanged and WalletChanged.
func (h *wsHandler) shopBuy(c *ws.Context, in *clientv1.ShopBuy) (*clientv1.Response, error) {
	return nil, h.economy.ShopBuy(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.ShopBuyRequest{
			Key:      in.GetIdempotencyKey(),
			Template: in.GetTemplate(),
			Quantity: int(in.GetQuantity()),
		},
	)
}

func (h *wsHandler) shopSell(c *ws.Context, in *clientv1.ShopSell) (*clientv1.Response, error) {
	ids := make([]kernel.ItemID, 0, len(in.GetItemIds()))
	for _, raw := range in.GetItemIds() {
		id, err := kernel.ParseItemID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return nil, h.economy.ShopSell(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.ShopSellRequest{Key: in.GetIdempotencyKey(), ItemIDs: ids},
	)
}

func (h *wsHandler) shopBuyBack(c *ws.Context, in *clientv1.ShopBuyBack) (*clientv1.Response, error) {
	sale, err := uuid.Parse(in.GetSaleId())
	if err != nil {
		return nil, kernel.ErrItemNotFound
	}
	return nil, h.economy.ShopBuyBack(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.BuyBackRequest{Key: in.GetIdempotencyKey(), Sale: sale},
	)
}

// shopStock is a shop's stock and the character's buy-back list as the client reads them.
func shopStock(o economy.ShopOpened) *clientv1.ShopStock {
	out := &clientv1.ShopStock{
		Items:   make([]*clientv1.ShopItem, 0, len(o.Shop.Items)),
		BuyBack: make([]*clientv1.ShopSale, 0, len(o.Sales)),
	}
	for _, it := range o.Shop.Items {
		out.Items = append(out.Items, &clientv1.ShopItem{Template: it.Template, Price: it.Price})
	}
	for _, s := range o.Sales {
		out.BuyBack = append(
			out.BuyBack,
			&clientv1.ShopSale{
				SaleId:   s.ID.String(),
				Template: s.Template,
				Quantity: uint32(s.Quantity),
				Price:    s.Price,
				Stats:    message.ItemStats(s.Stats),
			},
		) //nolint:gosec // a stack is small
	}
	return out
}

// marketSearch answers with a page of the marketplace's listings, asked of a broker within reach.
func (h *wsHandler) marketSearch(c *ws.Context, in *clientv1.MarketSearch) (*clientv1.Response, error) {
	found, err := h.economy.MarketSearch(c.Ctx, actorOf(c), in.GetNpcId(), economy.MarketSearch{
		Kinds:          in.GetKinds(),
		Name:           in.GetName(),
		MinLevel:       int(in.GetMinLevel()),
		MaxLevel:       int(in.GetMaxLevel()),
		MinStars:       int(in.GetMinStars()),
		MaxStars:       int(in.GetMaxStars()),
		Class:          kernel.Class(in.GetClass()),
		MinPrice:       in.GetMinPrice(),
		MaxPrice:       in.GetMaxPrice(),
		Stat:           in.GetStat(),
		MinStat:        int(in.GetMinStat()),
		MinEnhancement: int(in.GetMinEnhancement()),
		Sort:           in.GetSort(),
		Page:           int(in.GetPage()),
	})
	if err != nil {
		return nil, err
	}
	return &clientv1.Response{Ok: true, Market: &clientv1.MarketPage{Listings: marketListings(found)}}, nil
}

// marketMine answers with the player's own listings and what waits at their Collect.
func (h *wsHandler) marketMine(c *ws.Context, in *clientv1.MarketMine) (*clientv1.Response, error) {
	mine, err := h.economy.MarketMine(c.Ctx, actorOf(c), in.GetNpcId())
	if err != nil {
		return nil, err
	}
	out := &clientv1.MarketMineAnswer{
		Listings: marketListings(mine.Listings),
		Waiting:  make([]*clientv1.CollectItem, 0, len(mine.Waiting)),
	}
	for _, w := range mine.Waiting {
		out.Waiting = append(
			out.Waiting,
			&clientv1.CollectItem{
				ItemId:      w.Item.String(),
				Template:    w.Template,
				Quantity:    uint32(w.Quantity),
				Stats:       message.ItemStats(w.Stats),
				Enhancement: int32(w.Enhancement),
			},
		) //nolint:gosec // a stack and a level are small
	}
	return &clientv1.Response{Ok: true, Mine: out}, nil
}

// marketList, marketUnlist, marketBuy and marketCollect answer once the item module did, and the player has the slots and the gold it changed, which come as InventoryChanged and WalletChanged.
func (h *wsHandler) marketList(c *ws.Context, in *clientv1.MarketList) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, h.economy.MarketList(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.ListRequest{
			Key:      in.GetIdempotencyKey(),
			ItemID:   id,
			Quantity: int(in.GetQuantity()),
			Price:    in.GetPrice(),
		},
	)
}

func (h *wsHandler) marketUnlist(c *ws.Context, in *clientv1.MarketUnlist) (*clientv1.Response, error) {
	listing, err := uuid.Parse(in.GetListingId())
	if err != nil {
		return nil, kernel.ErrListingGone
	}
	return nil, h.economy.MarketUnlist(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.UnlistRequest{Key: in.GetIdempotencyKey(), Listing: listing},
	)
}

func (h *wsHandler) marketBuy(c *ws.Context, in *clientv1.MarketBuy) (*clientv1.Response, error) {
	listing, err := uuid.Parse(in.GetListingId())
	if err != nil {
		return nil, kernel.ErrListingGone
	}
	return nil, h.economy.MarketBuy(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.MarketBuyRequest{Key: in.GetIdempotencyKey(), Listing: listing},
	)
}

func (h *wsHandler) marketCollect(c *ws.Context, in *clientv1.MarketCollect) (*clientv1.Response, error) {
	return nil, h.economy.MarketCollect(
		c.Ctx,
		actorOf(c),
		in.GetNpcId(),
		economy.CollectRequest{Key: in.GetIdempotencyKey()},
	)
}

// marketListings are listings as the client reads them.
func marketListings(found []economy.Listing) []*clientv1.MarketListing {
	out := make([]*clientv1.MarketListing, 0, len(found))
	for _, l := range found {
		m := &clientv1.MarketListing{
			ListingId:   l.ID.String(),
			SellerId:    l.Seller.String(),
			Template:    l.Template,
			Quantity:    uint32(l.Quantity),
			Price:       l.Price, //nolint:gosec // a stack is small
			Stats:       message.ItemStats(l.Stats),
			Enhancement: int32(l.Enhancement),
			State:       l.State,
			ListedAtMs:  l.ListedAt.UnixMilli(),
			ExpiresAtMs: l.Expires.UnixMilli(),
			Fee:         l.Fee,
		}
		if l.SoldAt != nil {
			m.SoldAtMs = l.SoldAt.UnixMilli()
		}
		out = append(out, m)
	}
	return out
}
