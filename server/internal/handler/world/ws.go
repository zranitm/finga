package world

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/handler/transport"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"
	"finga/internal/model/sim"
	"finga/internal/wire"
)

// World is the world module as the client's messages call it.
type World interface {
	Input(ctx context.Context, p world.Presence, seq uint32, in sim.Input, view uint32) error
	Attack(ctx context.Context, p world.Presence, aim float32, target world.EntityRef) error
	EnterPortal(ctx context.Context, p world.Presence) error
	Teleport(ctx context.Context, p world.Presence, waypoint string, seq uint32) error
	SwitchChannel(ctx context.Context, p world.Presence, n int, seq uint32) error
	Channels(ctx context.Context, p world.Presence) (world.Channels, error)
	Bosses(ctx context.Context, p world.Presence) ([]world.AreaBoss, error)
	Equip(ctx context.Context, p world.Presence, key string, item kernel.ItemID, equipSlot string) error
	Enhance(ctx context.Context, p world.Presence, npc, key string, item kernel.ItemID, at int) error
	Trade(ctx context.Context, p world.Presence, act world.TradeAct) error
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
	SetLook(ctx context.Context, p world.Presence, key string, look world.Look) error
	TakeLoot(ctx context.Context, p world.Presence, picks []world.Pick) ([]world.PickAnswer, error)
	UseItem(ctx context.Context, p world.Presence, key string, item kernel.ItemID, template string) error
	Unequip(ctx context.Context, p world.Presence, key, equipSlot string, toSlot *int) error
	SpendPoints(ctx context.Context, p world.Presence, expected int, points gamedata.Stats) error
	ResetPoints(ctx context.Context, p world.Presence, expected int) error
	SpendSkillPoints(ctx context.Context, p world.Presence, expected int, points map[string]int) error
	ChooseTrait(ctx context.Context, p world.Presence, skill, trait string) error
	UseSkill(ctx context.Context, p world.Presence, use world.SkillUse, seq uint32) error
	Promote(ctx context.Context, p world.Presence, npc string, class kernel.Class) error
	Talk(ctx context.Context, p world.Presence, npc string) error
	ShopOpen(ctx context.Context, p world.Presence, npc string) (world.ShopOpened, error)
	ShopBuy(ctx context.Context, p world.Presence, npc, key, template string, quantity int) error
	ShopSell(ctx context.Context, p world.Presence, npc, key string, items []kernel.ItemID) error
	ShopBuyBack(ctx context.Context, p world.Presence, npc, key string, sale uuid.UUID) error
	MarketSearch(ctx context.Context, p world.Presence, npc string, s world.MarketSearch) ([]world.Listing, error)
	MarketMine(ctx context.Context, p world.Presence, npc string) (world.MarketMine, error)
	MarketList(
		ctx context.Context,
		p world.Presence,
		npc, key string,
		item kernel.ItemID,
		quantity int,
		price int64,
	) error
	MarketUnlist(ctx context.Context, p world.Presence, npc, key string, listing uuid.UUID) error
	MarketBuy(ctx context.Context, p world.Presence, npc, key string, listing uuid.UUID) error
	MarketCollect(ctx context.Context, p world.Presence, npc, key string) error
	AcceptQuest(ctx context.Context, p world.Presence, npc, quest string) error
	AbandonQuest(ctx context.Context, p world.Presence, quest string) error
	HandInQuest(ctx context.Context, p world.Presence, npc, quest string) error
	Forfeit(ctx context.Context, p world.Presence) error
}

// ws is the module's client messages: client to server.
type ws struct {
	world World
	errs  *transport.ErrorTable
}

// WSRoutes adds the module's client messages to a Receiver.
func WSRoutes(w World, errs *transport.ErrorTable) transport.Routes {
	h := &ws{world: w, errs: errs}
	return func(r *transport.Receiver) {
		r.Handle(
			"Input",
			h.input,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitInput},
		)
		r.Handle(
			"Attack",
			h.attack,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitAttack},
		)
		r.Handle(
			"TakeLoot",
			h.takeLoot,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitLoot, Traces: true},
		)
		r.Handle(
			"EnterPortal",
			h.enterPortal,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitPortal},
		)
		r.Handle(
			"Teleport",
			h.teleport,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitTeleport, Traces: true},
		)
		r.Handle(
			"SwitchChannel",
			h.switchChannel,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitTeleport, Traces: true},
		)
		r.Handle(
			"Channels",
			h.channels,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitChannels, Traces: true},
		)
		r.Handle(
			"Bosses",
			h.bosses,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitBosses, Traces: true},
		)
		r.Handle(
			"Equip",
			h.equip,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"Enhance",
			h.enhance,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeInvite",
			h.tradeInvite,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeRespond",
			h.tradeRespond,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeOffer",
			h.tradeOffer,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeLock",
			h.tradeLock,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeConfirm",
			h.tradeConfirm,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"TradeCancel",
			h.tradeCancel,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"Unequip",
			h.unequip,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"UseItem",
			h.useItem,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPotion, Traces: true},
		)
		r.Handle(
			"SetLook",
			h.setLook,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"SpendPoints",
			h.spendPoints,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPoints, Traces: true},
		)
		r.Handle(
			"ResetPoints",
			h.resetPoints,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPoints, Traces: true},
		)
		r.Handle(
			"SpendSkillPoints",
			h.spendSkillPoints,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPoints, Traces: true},
		)
		r.Handle(
			"ChooseTrait",
			h.chooseTrait,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPoints, Traces: true},
		)
		r.Handle(
			"UseSkill",
			h.useSkill,
			transport.Route{Queue: transport.Actions, Limit: transport.LimitSkill, Traces: true},
		)
		r.Handle(
			"Talk",
			h.talk,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"ShopOpen",
			h.shopOpen,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"ShopBuy",
			h.shopBuy,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"ShopSell",
			h.shopSell,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"MarketSearch",
			h.marketSearch,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"MarketMine",
			h.marketMine,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"MarketList",
			h.marketList,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"MarketUnlist",
			h.marketUnlist,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"MarketBuy",
			h.marketBuy,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"MarketCollect",
			h.marketCollect,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"ShopBuyBack",
			h.shopBuyBack,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitInventory, Traces: true},
		)
		r.Handle(
			"Promote",
			h.promote,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"AcceptQuest",
			h.acceptQuest,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"AbandonQuest",
			h.abandonQuest,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"HandInQuest",
			h.handInQuest,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitDialog, Traces: true},
		)
		r.Handle(
			"PvpForfeit",
			h.pvpForfeit,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitPvp, Traces: true},
		)
	}
}

func (h *ws) input(c *transport.Context, in *clientv1.Input) (*clientv1.Response, error) {
	keys := sim.Input{
		Left:  in.GetLeft(),
		Right: in.GetRight(),
		Up:    in.GetUp(),
		Down:  in.GetDown(),
		Jump:  in.GetJump(),
		Walk:  in.GetWalk(),
	}
	return nil, worldErr(h.world.Input(c.Ctx, presence(c), c.Message.Seq, keys, in.GetView()))
}

func (h *ws) attack(c *transport.Context, in *clientv1.Attack) (*clientv1.Response, error) {
	aim, err := aimOf(in.GetAim())
	if err != nil {
		return nil, err
	}
	target, err := targetOf(in.GetTarget())
	if err != nil {
		return nil, err
	}
	return nil, worldErr(h.world.Attack(c.Ctx, presence(c), aim, target))
}

// takeLoot answers each pick once the item module did: taken with code 0, or refused with the code of why.
func (h *ws) takeLoot(c *transport.Context, in *clientv1.TakeLoot) (*clientv1.Response, error) {
	if len(in.GetPicks()) > failure.MaxPicks {
		return nil, kernel.ErrTooManyPicks
	}
	picks := make([]world.Pick, 0, len(in.GetPicks()))
	for _, p := range in.GetPicks() {
		picks = append(picks, world.Pick{Pouch: uint64(p.GetPouch()), Item: p.GetItem()})
	}
	answers, err := h.world.TakeLoot(c.Ctx, presence(c), picks)
	if err != nil {
		return nil, worldErr(err)
	}
	out := &clientv1.Response{Ok: true, Picks: make([]*clientv1.PickAnswer, 0, len(answers))}
	for _, a := range answers {
		answer := &clientv1.PickAnswer{
			Pick: &clientv1.LootPick{Pouch: uint32(a.Pouch), Item: a.Item},
		} //nolint:gosec // pouch IDs count up within one map instance
		if a.Err != nil {
			answer.Code = int32(h.errs.PublicOf(worldErr(a.Err)).Code) //nolint:gosec // six-digit codes
		}
		out.Picks = append(out.Picks, answer)
	}
	return out, nil
}

func (h *ws) enterPortal(c *transport.Context, _ *clientv1.EnterPortal) (*clientv1.Response, error) {
	return nil, worldErr(h.world.EnterPortal(c.Ctx, presence(c)))
}

// teleport answers once the world started the channel; its MapChange or TeleportCancelled comes on the world's stream.
func (h *ws) teleport(c *transport.Context, in *clientv1.Teleport) (*clientv1.Response, error) {
	return nil, worldErr(h.world.Teleport(c.Ctx, presence(c), in.GetWaypoint(), c.Message.Seq))
}

// switchChannel answers once the world started the switch; its MapChange or TeleportCancelled comes on the world's stream.
func (h *ws) switchChannel(c *transport.Context, in *clientv1.SwitchChannel) (*clientv1.Response, error) {
	return nil, worldErr(h.world.SwitchChannel(c.Ctx, presence(c), int(in.GetChannel()), c.Message.Seq))
}

// channels answers with the region's open channels.
func (h *ws) channels(c *transport.Context, _ *clientv1.Channels) (*clientv1.Response, error) {
	list, err := h.world.Channels(c.Ctx, presence(c))
	if err != nil {
		return nil, worldErr(err)
	}
	return &clientv1.Response{Ok: true, Channels: ChannelList(list)}, nil
}

// bosses answers with how each of the region's area bosses stands.
func (h *ws) bosses(c *transport.Context, _ *clientv1.Bosses) (*clientv1.Response, error) {
	list, err := h.world.Bosses(c.Ctx, presence(c))
	if err != nil {
		return nil, worldErr(err)
	}
	return &clientv1.Response{Ok: true, Bosses: BossList(list)}, nil
}

// equip answers once the world applied it; the changed slots and stats come on the world's stream, before or after the answer.
func (h *ws) equip(c *transport.Context, in *clientv1.Equip) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, worldErr(h.world.Equip(c.Ctx, presence(c), in.GetIdempotencyKey(), id, in.GetEquipSlot()))
}

// enhance answers once the world applied the try; the slots, the stats, the gold and the outcome come on the world's stream, before or after the answer.
func (h *ws) enhance(c *transport.Context, in *clientv1.Enhance) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, worldErr(
		h.world.Enhance(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey(), id, int(in.GetAt())),
	)
}

func (h *ws) unequip(c *transport.Context, in *clientv1.Unequip) (*clientv1.Response, error) {
	var to *int
	if in.ToSlot != nil {
		slot := int(in.GetToSlot())
		to = &slot
	}
	return nil, worldErr(h.world.Unequip(c.Ctx, presence(c), in.GetIdempotencyKey(), in.GetEquipSlot(), to))
}

// useItem answers once the world applied the potion; the changed slot and stats come on the world's stream, before or after the answer.
func (h *ws) useItem(c *transport.Context, in *clientv1.UseItem) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, worldErr(h.world.UseItem(c.Ctx, presence(c), in.GetIdempotencyKey(), id, in.GetTemplate()))
}

// setLook answers once the world applied it; the look comes in the player's next view.
func (h *ws) setLook(c *transport.Context, in *clientv1.SetLook) (*clientv1.Response, error) {
	l := in.GetLook()
	look := world.Look{
		Outfit:       l.GetOutfit(),
		Headwear:     l.GetHeadwear(),
		Face:         l.GetFace(),
		Weapon:       l.GetWeapon(),
		Wings:        l.GetWings(),
		HideHeadwear: l.GetHideHeadwear(),
	}
	return nil, worldErr(h.world.SetLook(c.Ctx, presence(c), in.GetIdempotencyKey(), look))
}

// spendPoints answers once the world applied the points; StatsChanged comes on the world's stream, before or after the answer.
func (h *ws) spendPoints(c *transport.Context, in *clientv1.SpendPoints) (*clientv1.Response, error) {
	p := in.GetPoints()
	pts := gamedata.Stats{
		STR: int(p.GetStr()),
		DEX: int(p.GetDex()),
		INT: int(p.GetInt()),
		AGI: int(p.GetAgi()),
		VIT: int(p.GetVit()),
	}
	return nil, worldErr(h.world.SpendPoints(c.Ctx, presence(c), int(in.GetExpectedUnspent()), pts))
}

func (h *ws) resetPoints(c *transport.Context, in *clientv1.ResetPoints) (*clientv1.Response, error) {
	return nil, worldErr(h.world.ResetPoints(c.Ctx, presence(c), int(in.GetExpectedUnspent())))
}

// spendSkillPoints answers once the world applied the skill points; StatsChanged comes on the world's stream, before or after the answer.
func (h *ws) spendSkillPoints(c *transport.Context, in *clientv1.SpendSkillPoints) (*clientv1.Response, error) {
	pts := make(map[string]int, len(in.GetPoints()))
	for skill, n := range in.GetPoints() {
		pts[skill] = int(n)
	}
	return nil, worldErr(h.world.SpendSkillPoints(c.Ctx, presence(c), int(in.GetExpectedUnspent()), pts))
}

// chooseTrait answers once the world set the trait; StatsChanged comes on the world's stream, before or after the answer.
func (h *ws) chooseTrait(c *transport.Context, in *clientv1.ChooseTrait) (*clientv1.Response, error) {
	return nil, worldErr(h.world.ChooseTrait(c.Ctx, presence(c), in.GetSkill(), in.GetTrait()))
}

// useSkill answers once the world's tick resolved the skill; what it did comes on the world's stream, before or after the answer.
func (h *ws) useSkill(c *transport.Context, in *clientv1.UseSkill) (*clientv1.Response, error) {
	aim, err := aimOf(in.GetAim())
	if err != nil {
		return nil, err
	}
	target, err := targetOf(in.GetTarget())
	if err != nil {
		return nil, err
	}
	w := in.GetWay()
	use := world.SkillUse{
		Skill:  in.GetSkill(),
		Root:   in.GetChainRoot(),
		Aim:    aim,
		Target: target,
		Way:    sim.Way{X: w.GetX(), Z: w.GetZ(), Length: w.GetLength()},
	}
	return nil, worldErr(h.world.UseSkill(c.Ctx, presence(c), use, c.Message.Seq))
}

func (h *ws) talk(c *transport.Context, in *clientv1.Talk) (*clientv1.Response, error) {
	return nil, worldErr(h.world.Talk(c.Ctx, presence(c), in.GetNpcId()))
}

// promote answers once the promotion applied; Promoted comes on the world's stream.
func (h *ws) promote(c *transport.Context, in *clientv1.Promote) (*clientv1.Response, error) {
	return nil, worldErr(h.world.Promote(c.Ctx, presence(c), in.GetNpcId(), kernel.Class(in.GetClass())))
}

func (h *ws) acceptQuest(c *transport.Context, in *clientv1.AcceptQuest) (*clientv1.Response, error) {
	return nil, worldErr(h.world.AcceptQuest(c.Ctx, presence(c), in.GetNpcId(), in.GetQuestId()))
}

func (h *ws) abandonQuest(c *transport.Context, in *clientv1.AbandonQuest) (*clientv1.Response, error) {
	return nil, worldErr(h.world.AbandonQuest(c.Ctx, presence(c), in.GetQuestId()))
}

func (h *ws) handInQuest(c *transport.Context, in *clientv1.HandInQuest) (*clientv1.Response, error) {
	return nil, worldErr(h.world.HandInQuest(c.Ctx, presence(c), in.GetNpcId(), in.GetQuestId()))
}

// pvpForfeit takes the player out of their match as a loss; during the outcome it only takes them back. The world holds the matches.
func (h *ws) pvpForfeit(c *transport.Context, _ *clientv1.PvpForfeit) (*clientv1.Response, error) {
	return nil, worldErr(h.world.Forfeit(c.Ctx, presence(c)))
}

// targetOf is a lock as the client names it: "m:<mob id>" or "p:<character id>", empty for none.
func targetOf(ref string) (world.EntityRef, error) {
	if ref == "" {
		return world.EntityRef{}, nil
	}
	if id, ok := strings.CutPrefix(ref, "m:"); ok {
		mob, err := strconv.ParseUint(id, 10, 64)
		if err != nil || mob == 0 {
			return world.EntityRef{}, kernel.ErrBadID
		}
		return world.EntityRef{Mob: mob}, nil
	}
	if id, ok := strings.CutPrefix(ref, "p:"); ok {
		character, err := kernel.ParseCharacterID(id)
		if err != nil {
			return world.EntityRef{}, err
		}
		return world.EntityRef{Player: character}, nil
	}
	return world.EntityRef{}, kernel.ErrBadID
}

// aimOf is a yaw an attack or a skill aims along, refused unless finite.
func aimOf(yaw float32) (float32, error) {
	if f := float64(yaw); math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, kernel.ErrBadAim
	}
	return yaw, nil
}

// presence is the character a message is for and the connection it came on.
func presence(c *transport.Context) world.Presence {
	s := c.Session.Session()
	return world.Presence{Character: s.Character(), Conn: s.ConnID(), Seq: c.Message.Seq}
}

// worldErr is a world failure as the client sees it: a class the game data lacks is the world's own fault, so internal.
func worldErr(err error) error {
	if errors.Is(err, kernel.ErrClassUnavailable) {
		return fmt.Errorf("%w: %w", kernel.ErrInternal, err)
	}
	return err
}

// shopOpen answers with what the shopkeeper within reach sells, at its prices, and what the character may buy back.
func (h *ws) shopOpen(c *transport.Context, in *clientv1.ShopOpen) (*clientv1.Response, error) {
	opened, err := h.world.ShopOpen(c.Ctx, presence(c), in.GetNpcId())
	if err != nil {
		return nil, worldErr(err)
	}
	return &clientv1.Response{Ok: true, Shop: shopStock(opened)}, nil
}

// shopBuy, shopSell and shopBuyBack answer once the item module did and the player has the slots and the gold it changed, which come as InventoryChanged and WalletChanged.
func (h *ws) shopBuy(c *transport.Context, in *clientv1.ShopBuy) (*clientv1.Response, error) {
	return nil, worldErr(
		h.world.ShopBuy(
			c.Ctx,
			presence(c),
			in.GetNpcId(),
			in.GetIdempotencyKey(),
			in.GetTemplate(),
			int(in.GetQuantity()),
		),
	)
}

func (h *ws) shopSell(c *transport.Context, in *clientv1.ShopSell) (*clientv1.Response, error) {
	ids := make([]kernel.ItemID, 0, len(in.GetItemIds()))
	for _, raw := range in.GetItemIds() {
		id, err := kernel.ParseItemID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return nil, worldErr(h.world.ShopSell(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey(), ids))
}

func (h *ws) shopBuyBack(c *transport.Context, in *clientv1.ShopBuyBack) (*clientv1.Response, error) {
	sale, err := uuid.Parse(in.GetSaleId())
	if err != nil {
		return nil, kernel.ErrItemNotFound
	}
	return nil, worldErr(h.world.ShopBuyBack(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey(), sale))
}

// shopStock is a shop's stock and the character's buy-back list as the client reads them.
func shopStock(o world.ShopOpened) *clientv1.ShopStock {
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
				Stats:    wire.ItemStats(s.Stats),
			},
		) //nolint:gosec // a stack is small
	}
	return out
}

// marketSearch answers with a page of the marketplace's listings, asked of a broker within reach.
func (h *ws) marketSearch(c *transport.Context, in *clientv1.MarketSearch) (*clientv1.Response, error) {
	found, err := h.world.MarketSearch(c.Ctx, presence(c), in.GetNpcId(), world.MarketSearch{
		Kinds:    in.GetKinds(),
		Name:     in.GetName(),
		MinLevel: int(in.GetMinLevel()),
		MaxLevel: int(in.GetMaxLevel()),
		MinStars: int(in.GetMinStars()),
		MaxStars: int(in.GetMaxStars()),
		Class: kernel.Class(
			in.GetClass(),
		),
		MinPrice:       in.GetMinPrice(),
		MaxPrice:       in.GetMaxPrice(),
		Stat:           in.GetStat(),
		MinStat:        int(in.GetMinStat()),
		MinEnhancement: int(in.GetMinEnhancement()),
		Sort:           in.GetSort(),
		Page:           int(in.GetPage()),
	})
	if err != nil {
		return nil, worldErr(err)
	}
	return &clientv1.Response{Ok: true, Market: &clientv1.MarketPage{Listings: marketListings(found)}}, nil
}

// marketMine answers with the player's own listings and what waits at their Collect.
func (h *ws) marketMine(c *transport.Context, in *clientv1.MarketMine) (*clientv1.Response, error) {
	mine, err := h.world.MarketMine(c.Ctx, presence(c), in.GetNpcId())
	if err != nil {
		return nil, worldErr(err)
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
				Stats:       wire.ItemStats(w.Stats),
				Enhancement: int32(w.Enhancement),
			},
		) //nolint:gosec // a stack and a level are small
	}
	return &clientv1.Response{Ok: true, Mine: out}, nil
}

// marketList, marketUnlist, marketBuy and marketCollect answer once the item module did and the player has the slots and the gold it changed, which come as InventoryChanged and WalletChanged.
func (h *ws) marketList(c *transport.Context, in *clientv1.MarketList) (*clientv1.Response, error) {
	id, err := kernel.ParseItemID(in.GetItemId())
	if err != nil {
		return nil, err
	}
	return nil, worldErr(
		h.world.MarketList(
			c.Ctx,
			presence(c),
			in.GetNpcId(),
			in.GetIdempotencyKey(),
			id,
			int(in.GetQuantity()),
			in.GetPrice(),
		),
	)
}

func (h *ws) marketUnlist(c *transport.Context, in *clientv1.MarketUnlist) (*clientv1.Response, error) {
	listing, err := uuid.Parse(in.GetListingId())
	if err != nil {
		return nil, kernel.ErrListingGone
	}
	return nil, worldErr(h.world.MarketUnlist(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey(), listing))
}

func (h *ws) marketBuy(c *transport.Context, in *clientv1.MarketBuy) (*clientv1.Response, error) {
	listing, err := uuid.Parse(in.GetListingId())
	if err != nil {
		return nil, kernel.ErrListingGone
	}
	return nil, worldErr(h.world.MarketBuy(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey(), listing))
}

func (h *ws) marketCollect(c *transport.Context, in *clientv1.MarketCollect) (*clientv1.Response, error) {
	return nil, worldErr(h.world.MarketCollect(c.Ctx, presence(c), in.GetNpcId(), in.GetIdempotencyKey()))
}

// marketListings are listings as the client reads them.
func marketListings(found []world.Listing) []*clientv1.MarketListing {
	out := make([]*clientv1.MarketListing, 0, len(found))
	for _, l := range found {
		m := &clientv1.MarketListing{
			ListingId: l.ID.String(),
			SellerId:  l.Seller.String(),
			Template:  l.Template,
			Quantity:  uint32(l.Quantity),
			Price:     l.Price, //nolint:gosec // a stack is small
			Stats: wire.ItemStats(
				l.Stats,
			),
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

func (h *ws) trade(c *transport.Context, act world.TradeAct, tradeID string) (*clientv1.Response, error) {
	if tradeID != "" {
		id, err := uuid.Parse(tradeID)
		if err != nil {
			return nil, kernel.ErrBadID
		}
		act.Trade = id
	}
	return nil, worldErr(h.world.Trade(c.Ctx, presence(c), act))
}

func (h *ws) tradeInvite(c *transport.Context, in *clientv1.TradeInvite) (*clientv1.Response, error) {
	target, err := kernel.ParseCharacterID(in.GetTargetId())
	if err != nil {
		return nil, err
	}
	return h.trade(c, world.TradeAct{Kind: world.TradeInvite, Target: target}, "")
}

func (h *ws) tradeRespond(c *transport.Context, in *clientv1.TradeRespond) (*clientv1.Response, error) {
	return h.trade(c, world.TradeAct{Kind: world.TradeRespond, Accept: in.GetAccept()}, in.GetTradeId())
}

func (h *ws) tradeOffer(c *transport.Context, in *clientv1.TradeOffer) (*clientv1.Response, error) {
	items := make([]world.TradeAsk, 0, len(in.GetItems()))
	for _, it := range in.GetItems() {
		id, err := kernel.ParseItemID(it.GetItemId())
		if err != nil {
			return nil, err
		}
		items = append(items, world.TradeAsk{Item: id, Quantity: int(it.GetQuantity())})
	}
	return h.trade(c, world.TradeAct{Kind: world.TradeSet, Items: items, Gold: in.GetGold()}, in.GetTradeId())
}

func (h *ws) tradeLock(c *transport.Context, in *clientv1.TradeLock) (*clientv1.Response, error) {
	return h.trade(c, world.TradeAct{Kind: world.TradeLock}, in.GetTradeId())
}

func (h *ws) tradeConfirm(c *transport.Context, in *clientv1.TradeConfirm) (*clientv1.Response, error) {
	return h.trade(c, world.TradeAct{Kind: world.TradeConfirm}, in.GetTradeId())
}

func (h *ws) tradeCancel(c *transport.Context, in *clientv1.TradeCancel) (*clientv1.Response, error) {
	return h.trade(c, world.TradeAct{Kind: world.TradeCancel}, in.GetTradeId())
}
