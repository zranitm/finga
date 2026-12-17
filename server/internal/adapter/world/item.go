package world

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"finga/internal/application/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	model "finga/internal/model/world"
	"finga/pkg/transient"
)

// ItemModule is the item module as the world calls it.
type ItemModule interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (item.Inventory, error)
	Add(ctx context.Context, actor item.Actor, r item.AddRequest) (item.Result, error)
	AddMany(ctx context.Context, actor item.Actor, drops []item.AddRequest) (item.Batch, error)
	Use(ctx context.Context, actor item.Actor, r item.UseRequest) (item.Result, bool, error)
	GrantStarter(ctx context.Context, actor item.Actor) (item.Result, error)
	Equip(ctx context.Context, actor item.Actor, r item.EquipRequest) (item.Result, error)
	Enhance(ctx context.Context, actor item.Actor, r item.EnhanceRequest) (item.Result, error)
	Unequip(ctx context.Context, actor item.Actor, r item.UnequipRequest) (item.Result, error)
	HandIn(ctx context.Context, actor item.Actor, r item.HandInRequest) (item.Result, error)
	HandedIn(ctx context.Context, owner kernel.CharacterID, asked []item.Completion) ([]item.HandedIn, error)
	SetLook(ctx context.Context, actor item.Actor, r item.LookRequest) (item.Result, error)
	Look(ctx context.Context, character kernel.CharacterID) (item.Look, error)
	GrantPieces(ctx context.Context, account kernel.AccountID, grants []item.PieceGrant) ([]item.PieceGrant, error)
	ShopBuy(ctx context.Context, actor item.Actor, r item.ShopBuyRequest) (item.Result, error)
	ShopSell(ctx context.Context, actor item.Actor, r item.ShopSellRequest) (item.Result, error)
	BuyBack(ctx context.Context, actor item.Actor, r item.BuyBackRequest) (item.Result, error)
	Sales(ctx context.Context, owner kernel.CharacterID) ([]item.Sale, error)
	MarketList(ctx context.Context, actor item.Actor, r item.ListRequest) (item.Result, error)
	MarketUnlist(ctx context.Context, actor item.Actor, r item.UnlistRequest) (item.Result, error)
	MarketBuy(ctx context.Context, actor item.Actor, r item.MarketBuyRequest) (item.Result, error)
	MarketCollect(ctx context.Context, actor item.Actor, r item.CollectRequest) (item.Result, error)
	Trade(ctx context.Context, r item.TradeRequest) (item.Traded, error)
	MarketSearch(ctx context.Context, s item.SearchRequest) ([]item.Listing, error)
	MarketMine(ctx context.Context, seller kernel.CharacterID) ([]item.Listing, error)
	MarketWaiting(ctx context.Context, owner kernel.CharacterID) ([]item.Item, error)
	Debit(ctx context.Context, actor item.Actor, r item.GoldRequest) (item.Result, error)
	Charged(
		ctx context.Context,
		character kernel.CharacterID,
		cause item.GoldCause,
		id uuid.UUID,
	) (item.Wallet, bool, error)
}

// Loot adapts the item module to loot.Items.
type Loot struct{ items ItemModule }

// NewLoot adapts the item module.
func NewLoot(items ItemModule) Loot { return Loot{items: items} }

// AddMany grants an owner's drops, each keyed by its drop's own key, so a retried or regrouped call grants each once.
func (l Loot) AddMany(ctx context.Context, in model.GrantCall) (model.Granted, error) {
	drops := make([]item.AddRequest, 0, len(in.Drops))
	for _, d := range in.Drops {
		drops = append(
			drops,
			item.AddRequest{
				Key:        d.Key.String(),
				TemplateID: d.Template,
				Quantity:   d.Quantity,
				Cause:      item.Cause{Type: item.CauseDrop, ID: d.Key},
				Stats:      cloned(d.Stats),
				Gold:       d.Gold,
				GoldCause:  item.GoldCause(d.GoldCause),
			},
		)
	}
	b, err := l.items.AddMany(ctx, item.Actor{Account: in.Account, Character: in.Character}, drops)
	if err != nil {
		return model.Granted{}, err
	}
	out := model.Granted{Added: model.Inventory{Revision: b.Revision, Slots: slotsOf(b.Changed)}}
	for _, o := range b.Outcomes {
		out.Outcomes = append(out.Outcomes, grantOutcome(o))
	}
	return out, nil
}

// grantOutcome is one drop's answer; a key reused under another fingerprint means an earlier try granted the drop.
func grantOutcome(o item.Outcome) model.GrantOutcome {
	wallet := walletOf(o.Wallet)
	switch {
	case o.Err == nil && o.Replayed:
		return model.GrantOutcome{
			Kind:     model.GrantReplayed,
			Replayed: model.Inventory{Revision: o.Result.Revision, Slots: slotsOf(o.Result.Changed)},
			Wallet:   wallet,
		}
	case o.Err == nil:
		return model.GrantOutcome{Kind: model.GrantAdded, Wallet: wallet}
	case errors.Is(o.Err, kernel.ErrEquipTabFull),
		errors.Is(o.Err, kernel.ErrUseTabFull),
		errors.Is(o.Err, kernel.ErrEtcTabFull):
		return model.GrantOutcome{Kind: model.GrantNoRoom}
	case errors.Is(o.Err, kernel.ErrIdempotencyKeyReused):
		return model.GrantOutcome{Kind: model.GrantReplayed}
	default:
		out := model.GrantOutcome{Kind: model.GrantRefused}
		if rule, ok := errors.AsType[*kernel.Rule](o.Err); ok {
			out.Reason = rule.Error()
		}
		return out
	}
}

// Retryable is a failure that breaks no final rule, a module's own failure among them: a drop is granted under an idempotency key, so a try that may have landed is safe to repeat.
func (Loot) Retryable(err error) bool { return !kernel.IsRule(err) }

// Equipment adapts the item module to instance.Equipment, instance.HandIns, instance.Gifts, instance.Feats, instance.Potions, world.HandedIns and world.Wardrobe; a failure that breaks no final rule is transient.ErrUnavailable.
type Equipment struct{ items ItemModule }

// NewEquipment adapts the item module.
func NewEquipment(items ItemModule) Equipment { return Equipment{items: items} }

// Equip wears an item, checked against the level, class and own stats sent.
func (e Equipment) Equip(ctx context.Context, c model.EquipCall) (model.Equipped, error) {
	res, err := e.items.Equip(ctx, item.Actor{Account: c.Account, Character: c.Character}, item.EquipRequest{
		Key: c.Key, ItemID: c.Item, EquipSlot: c.EquipSlot, Level: c.Level, Class: c.Class, Stats: c.Stats,
	})
	if err != nil {
		return model.Equipped{}, ruleOr(err)
	}
	return equipped(res), nil
}

// Unequip puts a worn item back in the Equip tab.
func (e Equipment) Unequip(ctx context.Context, c model.UnequipCall) (model.Equipped, error) {
	res, err := e.items.Unequip(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.UnequipRequest{Key: c.Key, EquipSlot: c.EquipSlot, ToSlot: c.ToSlot},
	)
	if err != nil {
		return model.Equipped{}, ruleOr(err)
	}
	return equipped(res), nil
}

// Enhance tries once to raise a weapon, worn or in the bags.
func (e Equipment) Enhance(ctx context.Context, c model.EnhanceCall) (model.Enhancing, error) {
	res, err := e.items.Enhance(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.EnhanceRequest{Key: c.Key, ItemID: c.Item, At: c.At},
	)
	if err != nil {
		return model.Enhancing{}, ruleOr(err)
	}
	out := model.Enhancing{Equipped: equipped(res), Wallet: walletOf(res.Wallet)}
	if x := res.Enhanced; x != nil {
		out.Outcome = model.Enhanced{
			Item:        c.Item,
			Result:      string(x.Result),
			From:        x.From,
			To:          x.To,
			Chance:      x.Chance,
			Roll:        x.Roll,
			BreakChance: x.BreakChance,
			BreakRoll:   x.BreakRoll,
		}
	}
	return out, nil
}

// Use takes one of a usable item from its stack, refused when the item isn't the template named.
func (e Equipment) Use(ctx context.Context, c model.UseCall) (model.Inventory, bool, error) {
	res, replayed, err := e.items.Use(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.UseRequest{Key: c.Key, ItemID: c.Item, Template: c.Template},
	)
	if err != nil {
		return model.Inventory{}, false, ruleOr(err)
	}
	return inventoryOf(res), replayed, nil
}

// Buy buys a count of a template from a shop.
func (e Equipment) Buy(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.ShopBuy(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.ShopBuyRequest{Key: c.Key, TemplateID: c.Template, Quantity: c.Quantity},
	)
	return shopResultOf(res, err)
}

// Sell sells whole items to a shop.
func (e Equipment) Sell(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.ShopSell(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.ShopSellRequest{Key: c.Key, ItemIDs: c.Items},
	)
	return shopResultOf(res, err)
}

// BuyBack takes back an item sold.
func (e Equipment) BuyBack(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.BuyBack(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.BuyBackRequest{Key: c.Key, Sale: c.Sale},
	)
	return shopResultOf(res, err)
}

// Sales is what the character may buy back, newest first.
func (e Equipment) Sales(ctx context.Context, character kernel.CharacterID) ([]model.ShopSale, error) {
	found, err := e.items.Sales(ctx, character)
	if err != nil {
		return nil, ruleOr(err)
	}
	out := make([]model.ShopSale, 0, len(found))
	for _, s := range found {
		out = append(
			out,
			model.ShopSale{
				ID:       s.ID,
				Template: s.Template,
				Quantity: s.Quantity,
				Price:    s.Price,
				Stats:    cloned(s.Stats),
			},
		)
	}
	return out, nil
}

func shopResultOf(res item.Result, err error) (model.ShopResult, error) {
	if err != nil {
		return model.ShopResult{}, ruleOr(err)
	}
	out := model.ShopResult{Items: inventoryOf(res), Wallet: walletOf(res.Wallet)}
	if n := res.Sold; n != nil {
		out.Sold = &model.SoldNotice{
			Seller:   n.Seller,
			Template: n.Template,
			Quantity: n.Quantity,
			Price:    n.Price,
			Fee:      n.Fee,
			Balance:  n.Balance,
			Revision: n.Revision,
		}
	}
	return out, nil
}

// List offers an inventory item on the marketplace.
func (e Equipment) List(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.MarketList(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.ListRequest{Key: c.Key, ItemID: c.Item, Quantity: c.Quantity, Price: c.Price},
	)
	return shopResultOf(res, err)
}

// Unlist takes a listing back.
func (e Equipment) Unlist(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.MarketUnlist(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.UnlistRequest{Key: c.Key, Listing: c.Listing},
	)
	return shopResultOf(res, err)
}

// MarketBuy buys a whole listing.
func (e Equipment) MarketBuy(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.MarketBuy(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.MarketBuyRequest{Key: c.Key, Listing: c.Listing},
	)
	return shopResultOf(res, err)
}

// Collect moves what waits at Collect into the inventory.
func (e Equipment) Collect(ctx context.Context, c model.ShopCall) (model.ShopResult, error) {
	res, err := e.items.MarketCollect(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.CollectRequest{Key: c.Key},
	)
	return shopResultOf(res, err)
}

// Search is a page of the marketplace's listings.
func (e Equipment) Search(ctx context.Context, s model.MarketSearch) ([]model.Listing, error) {
	found, err := e.items.MarketSearch(
		ctx,
		item.SearchRequest{
			Kinds:          s.Kinds,
			Name:           s.Name,
			MinLevel:       s.MinLevel,
			MaxLevel:       s.MaxLevel,
			MinStars:       s.MinStars,
			MaxStars:       s.MaxStars,
			Class:          s.Class,
			MinPrice:       s.MinPrice,
			MaxPrice:       s.MaxPrice,
			Stat:           s.Stat,
			MinStat:        s.MinStat,
			MinEnhancement: s.MinEnhancement,
			Sort:           s.Sort,
			Page:           s.Page,
		},
	)
	if err != nil {
		return nil, ruleOr(err)
	}
	return listingsOf(found), nil
}

// Mine is the character's own listings and what waits at their Collect.
func (e Equipment) Mine(ctx context.Context, character kernel.CharacterID) (model.MarketMine, error) {
	found, err := e.items.MarketMine(ctx, character)
	if err != nil {
		return model.MarketMine{}, ruleOr(err)
	}
	waiting, err := e.items.MarketWaiting(ctx, character)
	if err != nil {
		return model.MarketMine{}, ruleOr(err)
	}
	out := model.MarketMine{Listings: listingsOf(found)}
	for _, it := range waiting {
		out.Waiting = append(
			out.Waiting,
			model.WaitingItem{
				Item:        it.ID,
				Template:    it.TemplateID,
				Quantity:    it.Quantity,
				Stats:       cloned(it.Stats),
				Enhancement: it.Enhancement,
			},
		)
	}
	return out, nil
}

func listingsOf(found []item.Listing) []model.Listing {
	out := make([]model.Listing, 0, len(found))
	for _, l := range found {
		out = append(
			out,
			model.Listing{
				ID:          l.ID,
				Seller:      l.Seller,
				Template:    l.Template,
				Quantity:    l.Quantity,
				Price:       l.Price,
				Stats:       cloned(l.Stats),
				Enhancement: l.Enhancement,
				State:       l.State,
				ListedAt:    l.ListedAt,
				Expires:     l.Expires,
				SoldAt:      l.SoldAt,
				Fee:         l.Fee,
			},
		)
	}
	return out
}

// HandIn takes what a quest asks to collect and gives its item rewards and its pieces, once per completion.
func (e Equipment) HandIn(ctx context.Context, c model.HandInCall) (model.HandedIn, error) {
	r := item.HandInRequest{Quest: c.Quest, Completion: c.Completion, Take: c.Take, Pieces: c.Pieces, Gold: c.Gold}
	for _, g := range c.Give {
		r.Give = append(r.Give, item.Give{TemplateID: g.Template, Quantity: g.Quantity, Stats: cloned(g.Stats)})
	}
	res, err := e.items.HandIn(ctx, item.Actor{Account: c.Account, Character: c.Character}, r)
	if err != nil {
		return model.HandedIn{}, ruleOr(err)
	}
	return model.HandedIn{
		Quest:      c.Quest,
		Completion: c.Completion,
		Items:      inventoryOf(res),
		Pieces:     res.Pieces,
		Wallet:     walletOf(res.Wallet),
	}, nil
}

// handedInMax is the most completions one HandedIn may ask about: the item module's MaxHandedIn.
const handedInMax = 32

// Give adds one item under the call's key, as a trainer's gift: a retried call, or one after a crash, gives it once while the item module keeps the key. A weapon look the class promoted to can't hold is cleared with it.
func (e Equipment) Give(ctx context.Context, c model.GiftCall) (model.Gift, error) {
	res, err := e.items.Add(ctx, item.Actor{Account: c.Account, Character: c.Character}, item.AddRequest{
		Key:        c.Key.String(),
		TemplateID: c.Template,
		Quantity:   1,
		Cause:      item.Cause{Type: item.CausePromotion, ID: c.Key},
		Stats:      cloned(c.Stats),
		Promotes:   c.Promotes,
	})
	if err != nil {
		return model.Gift{}, ruleOr(err)
	}
	gift := model.Gift{Inventory: inventoryOf(res)}
	if res.Look != nil {
		gift.Look = model.Look(*res.Look)
	}
	return gift, nil
}

// Debit takes gold from the character's wallet under the call's key, so a retried charge takes it once; the wallet's refusal is kernel.ErrNotEnoughGold.
func (e Equipment) Debit(ctx context.Context, c model.DebitCall) (model.Wallet, error) {
	res, err := e.items.Debit(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.GoldRequest{Key: c.Key.String(), Amount: c.Amount, Cause: item.GoldCause(c.Cause), CauseID: c.CauseID},
	)
	if err != nil {
		return model.Wallet{}, ruleOr(err)
	}
	if w := walletOf(res.Wallet); w != nil {
		return *w, nil
	}
	return model.Wallet{}, nil
}

// Charged is what the cause with that key moved in the character's wallet, false when it moved none.
func (e Equipment) Charged(
	ctx context.Context,
	id kernel.CharacterID,
	cause string,
	key uuid.UUID,
) (model.Wallet, bool, error) {
	w, found, err := e.items.Charged(ctx, id, item.GoldCause(cause), key)
	if err != nil {
		return model.Wallet{}, false, ruleOr(err)
	}
	return model.Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}, found, nil
}

// GrantFeatPieces grants the account each feat's piece, returning those new to it.
func (e Equipment) GrantFeatPieces(
	ctx context.Context,
	account kernel.AccountID,
	pieces []model.FeatPiece,
) ([]model.FeatPiece, error) {
	grants := make([]item.PieceGrant, 0, len(pieces))
	for _, p := range pieces {
		grants = append(grants, item.PieceGrant{Piece: p.Piece, Cause: item.PieceFromFeat, Ref: p.Feat})
	}
	added, err := e.items.GrantPieces(ctx, account, grants)
	if err != nil {
		return nil, ruleOr(err)
	}
	out := make([]model.FeatPiece, 0, len(added))
	for _, a := range added {
		out = append(out, model.FeatPiece{Piece: a.Piece, Feat: a.Ref})
	}
	return out, nil
}

// SetLook wears a look, checked against the account's wardrobe and the live class.
func (e Equipment) SetLook(ctx context.Context, c model.LookCall) (model.Look, error) {
	res, err := e.items.SetLook(
		ctx,
		item.Actor{Account: c.Account, Character: c.Character},
		item.LookRequest{Key: c.Key, Look: item.Look(c.Look), Class: c.Class},
	)
	if err != nil {
		return model.Look{}, ruleOr(err)
	}
	if res.Look == nil {
		return model.Look{}, nil
	}
	return model.Look(*res.Look), nil
}

// Look is the look the character shows.
func (e Equipment) Look(ctx context.Context, id kernel.CharacterID) (model.Look, error) {
	look, err := e.items.Look(ctx, id)
	if err != nil {
		return model.Look{}, ruleOr(err)
	}
	return model.Look(look), nil
}

// HandedIn is which of the completions asked the item module handed in, each with the slots it changed, asked in batches of its limit.
func (e Equipment) HandedIn(
	ctx context.Context,
	id kernel.CharacterID,
	asked []model.Completion,
) ([]model.HandedIn, error) {
	var out []model.HandedIn
	for part := range slices.Chunk(asked, handedInMax) {
		in := make([]item.Completion, 0, len(part))
		for _, c := range part {
			in = append(in, item.Completion{Quest: c.Quest, Completion: c.Completion})
		}
		got, err := e.items.HandedIn(ctx, id, in)
		if err != nil {
			return nil, ruleOr(err)
		}
		for _, h := range got {
			out = append(
				out,
				model.HandedIn{
					Quest:      h.Quest,
					Completion: h.Completion,
					Items:      inventoryOf(h.Result),
					Pieces:     h.Result.Pieces,
					Wallet:     walletOf(h.Result.Wallet),
				},
			)
		}
	}
	return out, nil
}

// Worn is what the character wears, at the inventory's revision.
func (e Equipment) Worn(ctx context.Context, id kernel.CharacterID) (model.Worn, error) {
	inv, err := e.items.Inventory(ctx, id)
	if err != nil {
		return model.Worn{}, ruleOr(err)
	}
	return wornOf(inv.Items, inv.Revision), nil
}

func equipped(res item.Result) model.Equipped {
	out := model.Equipped{Slots: slotsOf(res.Changed), Worn: wornOf(res.Worn, res.Revision)}
	for _, s := range res.Equipment {
		out.Equipment = append(out.Equipment, model.EquipSlot{Slot: s.Slot, Item: slotItem(s.Item)})
	}
	return out
}

// wornOf is the worn items among items, each with its template and roll.
func wornOf(items []item.Item, revision uint64) model.Worn {
	out := model.Worn{Revision: revision}
	for _, it := range items {
		if it.Stats != nil && it.EquipSlot != "" {
			out.Items = append(
				out.Items,
				model.WornItem{Template: it.TemplateID, Stats: *it.Stats, Enhancement: it.Enhancement},
			)
		}
	}
	return out
}

// walletOf is the gold a result moved, nil when it moved none.
func walletOf(w *item.Wallet) *model.Wallet {
	if w == nil {
		return nil
	}
	return &model.Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}
}

func inventoryOf(res item.Result) model.Inventory {
	return model.Inventory{Revision: res.Revision, Slots: slotsOf(res.Changed)}
}

// slotsOf are slots as the item module answers them; an emptied one has no item.
func slotsOf(in []item.Slot) []model.Slot {
	var out []model.Slot
	for _, s := range in {
		out = append(out, model.Slot{Tab: s.Tab, Slot: s.Slot, Item: slotItem(s.Item)})
	}
	return out
}

func slotItem(it *item.Item) *model.SlotItem {
	if it == nil {
		return nil
	}
	return &model.SlotItem{
		ID:          it.ID,
		Template:    it.TemplateID,
		Quantity:    it.Quantity,
		Stats:       cloned(it.Stats),
		Enhancement: it.Enhancement,
	}
}

// cloned is a copy of a roll, so neither module sees the other change it.
func cloned(s *progression.ItemStats) *progression.ItemStats {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

// ruleOr keeps a refusal by a rule; anything else may pass on a retry.
func ruleOr(err error) error {
	if kernel.IsRule(err) {
		return err
	}
	return fmt.Errorf("%w: %w", transient.ErrUnavailable, err)
}

// Starter adapts the item module to world.Starter.
type Starter struct{ items ItemModule }

// NewStarter adapts the item module.
func NewStarter(items ItemModule) Starter { return Starter{items: items} }

// GrantStarter asks for the starter items, keyed by the character.
func (s Starter) GrantStarter(ctx context.Context, account kernel.AccountID, id kernel.CharacterID) error {
	_, err := s.items.GrantStarter(ctx, item.Actor{Account: account, Character: id})
	return err
}

// Offered reads what the character holds of the items asked, as the other side of a trade will see them: an item that isn't theirs is not found, one worn is refused, and a count over the stack's or gold over the wallet's is refused too.
func (e Equipment) Offered(
	ctx context.Context,
	who kernel.CharacterID,
	asked []model.TradeAsk,
	gold int64,
) ([]model.TradeItem, error) {
	inv, err := e.items.Inventory(ctx, who)
	if err != nil {
		return nil, ruleOr(err)
	}
	if gold > inv.Gold {
		return nil, kernel.ErrNotEnoughGold
	}
	out := make([]model.TradeItem, 0, len(asked))
	for _, a := range asked {
		k := slices.IndexFunc(inv.Items, func(it item.Item) bool { return it.ID == a.Item })
		switch {
		case k < 0:
			return nil, kernel.ErrItemNotFound
		case inv.Items[k].EquipSlot != "":
			return nil, kernel.ErrItemWorn
		case a.Quantity > inv.Items[k].Quantity:
			return nil, kernel.ErrBadQuantity
		}
		it := inv.Items[k]
		out = append(
			out,
			model.TradeItem{
				ID:          it.ID,
				Template:    it.TemplateID,
				Quantity:    a.Quantity,
				Stats:       cloned(it.Stats),
				Enhancement: it.Enhancement,
			},
		)
	}
	return out, nil
}

// Swap gives each side what the other offered, all or nothing, once under the call's key.
func (e Equipment) Swap(ctx context.Context, c model.TradeCall) (model.Traded, error) {
	req := item.TradeRequest{Key: c.Key}
	for k, g := range c.Gave {
		side := item.TradeSide{Actor: item.Actor{Account: g.Account, Character: g.Character}, Gold: g.Gold}
		for _, a := range g.Items {
			side.Items = append(side.Items, item.TradeItem{ItemID: a.Item, Quantity: a.Quantity})
		}
		if k == 0 {
			req.A = side
		} else {
			req.B = side
		}
	}
	res, err := e.items.Trade(ctx, req)
	if err != nil {
		return model.Traded{}, ruleOr(err)
	}
	return model.Traded{Sides: [2]model.ShopResult{shopSideOf(res.A), shopSideOf(res.B)}}, nil
}

func shopSideOf(res item.Result) model.ShopResult {
	return model.ShopResult{Items: inventoryOf(res), Wallet: walletOf(res.Wallet)}
}
