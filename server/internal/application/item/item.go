// Package item is the item module's facade: inventories, and every change to them, each under an idempotency key; its types and kernel errors are the module's contract.
package item

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
)

// Module is the item module; every call to it goes through these methods.
type Module struct {
	svc    useCases
	pushes *hub.Hub[Told]
}

// moduleOver is the module over svc, with its stream of pushes.
func moduleOver(svc useCases) *Module {
	return &Module{svc: svc, pushes: hub.New[Told](pushQueue)}
}

// useCases is the module's use cases, as the facade calls them.
type useCases interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error)
	Add(ctx context.Context, actor model.Actor, in AddInput) (Changes, error)
	AddMany(ctx context.Context, actor model.Actor, drops []AddInput) (DropBatch, error)
	Move(ctx context.Context, actor model.Actor, in MoveRequest) (Changes, error)
	Discard(ctx context.Context, actor model.Actor, in DiscardRequest) (Changes, error)
	DiscardMany(ctx context.Context, actor model.Actor, in DiscardManyRequest) (Changes, error)
	Use(ctx context.Context, actor model.Actor, in UseRequest) (Changes, bool, error)
	GrantStarter(ctx context.Context, actor model.Actor) (Changes, error)
	Equip(ctx context.Context, actor model.Actor, in EquipRequest) (Changes, error)
	Unequip(ctx context.Context, actor model.Actor, in UnequipRequest) (Changes, error)
	HandIn(ctx context.Context, actor model.Actor, in HandInInput) (Changes, error)
	HandedIn(ctx context.Context, owner kernel.CharacterID, asked []QuestCompletion) ([]HandIn, error)
	AddToWardrobe(ctx context.Context, actor model.Actor, in WardrobeRequest) (Changes, error)
	SetLook(ctx context.Context, actor model.Actor, in LookInput) (Changes, error)
	GrantPieces(ctx context.Context, account kernel.AccountID, grants []model.PieceGrant) ([]model.PieceGrant, error)
	UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error)
	Pieces(ctx context.Context, account kernel.AccountID) ([]model.Piece, error)
	Look(ctx context.Context, character kernel.CharacterID) (model.Look, error)
	Debit(ctx context.Context, actor model.Actor, in GoldRequest) (Changes, error)
	ShopBuy(ctx context.Context, actor model.Actor, in ShopBuyRequest) (Changes, error)
	Enhance(ctx context.Context, actor model.Actor, in EnhanceRequest) (Changes, error)
	RaiseEnhancement(ctx context.Context, owner kernel.CharacterID, id kernel.ItemID, level int) (Changes, error)
	ShopSell(ctx context.Context, actor model.Actor, in ShopSellRequest) (Changes, error)
	Trade(ctx context.Context, in TradeRequest) (Changes, Changes, error)
	BuyBack(ctx context.Context, actor model.Actor, in BuyBackRequest) (Changes, error)
	OpenSales(ctx context.Context, owner kernel.CharacterID) ([]model.ShopSale, error)
	ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error
	Charged(
		ctx context.Context,
		character kernel.CharacterID,
		cause model.GoldCause,
		id uuid.UUID,
	) (model.Wallet, bool, error)
	List(ctx context.Context, actor model.Actor, in ListRequest) (Changes, error)
	Unlist(ctx context.Context, actor model.Actor, in UnlistRequest) (Changes, error)
	MarketBuy(ctx context.Context, actor model.Actor, in MarketBuyRequest) (Changes, error)
	CollectItems(ctx context.Context, actor model.Actor, in CollectRequest) (Changes, error)
	ExpireDue(ctx context.Context, now time.Time, limit int) (int, error)
	PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error)
	PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error)
	PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error)
	Unpublished(ctx context.Context) (int64, error)
	Listings(ctx context.Context, s model.Search) ([]model.Listing, error)
	MyListings(ctx context.Context, seller kernel.CharacterID) ([]model.Listing, error)
	Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
}

// Ports are what the module is given from outside.
type Ports struct {
	Dice Dice // the forge's random source, which the wiring chooses
}

// New builds the module.
func New(log *slog.Logger, data *gamedata.Data, store Store, ports Ports) (*Module, error) {
	if ports.Dice == nil {
		return nil, errors.New("item: the module needs a random source for the forge")
	}
	svc := newCases(casesDeps{Store: store, Content: data, Logger: log, Dice: ports.Dice})
	return moduleOver(svc), nil
}

// ExpireDue ends at most limit listings past their life as of now, returning the full escrow to their sellers, and reports how many.
func (m *Module) ExpireDue(ctx context.Context, now time.Time, limit int) (int, error) {
	return m.svc.ExpireDue(ctx, now, limit)
}

// PruneKeys deletes at most limit idempotency keys made before the time, and says how many.
func (m *Module) PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.svc.PruneKeys(ctx, before, limit)
}

// PrunePublished deletes at most limit outbox events published before the time, and says how many.
func (m *Module) PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.svc.PrunePublished(ctx, before, limit)
}

// PruneUnpublished deletes at most limit outbox events made before the time that no relay sent, and says how many.
func (m *Module) PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.svc.PruneUnpublished(ctx, before, limit)
}

// Unpublished is how many outbox events wait for a relay.
func (m *Module) Unpublished(ctx context.Context) (int64, error) { return m.svc.Unpublished(ctx) }

// Inventory lists a character's items, those in its tabs then those it wears.
func (m *Module) Inventory(ctx context.Context, owner kernel.CharacterID) (Inventory, error) {
	inv, err := m.svc.Inventory(ctx, owner)
	return Inventory{
		Items:        inv.Items,
		Revision:     inv.Revision,
		Gold:         inv.Gold,
		GoldRevision: inv.GoldRevision,
	}, err
}

// Add puts a quantity of a template in the inventory.
func (m *Module) Add(ctx context.Context, actor Actor, r AddRequest) (Result, error) {
	in, err := r.input(false) // cause, then key
	if err != nil {
		return Result{}, err
	}
	res, err := m.svc.Add(ctx, model.Actor(actor), in)
	return resultOf(res), err
}

// AddMany grants a batch of drops for one owner; a rule refuses a drop alone, and its outcome says which.
func (m *Module) AddMany(ctx context.Context, actor Actor, drops []AddRequest) (Batch, error) {
	if len(drops) == 0 || len(drops) > MaxBatch {
		return Batch{}, kernel.ErrBadBatchSize
	}
	out := Batch{Outcomes: make([]Outcome, len(drops))}
	var ins []AddInput
	var at []int // each input's drop
	for i, d := range drops {
		in, err := d.input(true) // key, then cause
		if err != nil {
			out.Outcomes[i].Err = err
			continue
		}
		ins, at = append(ins, in), append(at, i)
	}
	if len(ins) == 0 {
		return out, nil
	}
	b, err := m.svc.AddMany(ctx, model.Actor(actor), ins)
	if err != nil {
		return Batch{}, err
	}
	for k, o := range b.Outcomes {
		out.Outcomes[at[k]] = Outcome{Err: o.Err, Replayed: o.Replayed, Result: resultOf(o.Result)}
		if w := o.Wallet; w != nil {
			out.Outcomes[at[k]].Wallet = &Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}
		}
	}
	out.Changed, out.Revision = slotsOf(b.Changed), b.Revision
	return out, nil
}

// Move moves an item within its tab.
func (m *Module) Move(ctx context.Context, actor Actor, r MoveRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Move(ctx, model.Actor(actor), r)
	out := resultOf(res)
	if err == nil {
		m.changed(actor, out)
	}
	return out, err
}

// Discard destroys an item or part of a stack.
func (m *Module) Discard(ctx context.Context, actor Actor, r DiscardRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Discard(ctx, model.Actor(actor), r)
	out := resultOf(res)
	if err == nil {
		m.changed(actor, out)
	}
	return out, err
}

// DiscardMany destroys whole items or stacks, all of them or none.
func (m *Module) DiscardMany(ctx context.Context, actor Actor, r DiscardManyRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.DiscardMany(ctx, model.Actor(actor), r)
	out := resultOf(res)
	if err == nil {
		m.changed(actor, out)
	}
	return out, err
}

// Use takes one of a usable item from its stack; replayed says the key was used before, and the result is that use's.
func (m *Module) Use(ctx context.Context, actor Actor, r UseRequest) (_ Result, replayed bool, err error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, false, err
	}
	res, replayed, err := m.svc.Use(ctx, model.Actor(actor), r)
	return resultOf(res), replayed, err
}

// GrantStarter gives a new character its starter items, once.
func (m *Module) GrantStarter(ctx context.Context, actor Actor) (Result, error) {
	res, err := m.svc.GrantStarter(ctx, model.Actor(actor))
	return resultOf(res), err
}

// Equip wears an inventory item, checked against the level, class and own stats the caller sends.
func (m *Module) Equip(ctx context.Context, actor Actor, r EquipRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Equip(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// Unequip puts a worn item back in the Equip tab.
func (m *Module) Unequip(ctx context.Context, actor Actor, r UnequipRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Unequip(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// HandIn takes the items a quest asks for and gives its rewards, once per completion.
func (m *Module) HandIn(ctx context.Context, actor Actor, r HandInRequest) (Result, error) {
	res, err := m.svc.HandIn(ctx, model.Actor(actor), r.input())
	return resultOf(res), err
}

// HandedIn is which of the completions asked about the character handed in, each with the reply it got.
func (m *Module) HandedIn(ctx context.Context, owner kernel.CharacterID, asked []Completion) ([]HandedIn, error) {
	in := make([]QuestCompletion, 0, len(asked))
	for _, c := range asked {
		in = append(in, QuestCompletion(c))
	}
	found, err := m.svc.HandedIn(ctx, owner, in)
	out := make([]HandedIn, 0, len(found))
	for _, h := range found {
		out = append(out, HandedIn{Quest: h.Quest, Completion: h.Completion, Result: resultOf(h.Result)})
	}
	return out, err
}

// AddToWardrobe takes one of an item that holds a piece and puts the piece in the account's wardrobe, in one transaction; a successful add tells the character of the slot it took from and of the piece.
func (m *Module) AddToWardrobe(ctx context.Context, actor Actor, r WardrobeRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.AddToWardrobe(ctx, model.Actor(actor), r)
	out := resultOf(res)
	if err == nil {
		m.changed(actor, out)
		m.pushes.Broadcast(Told{To: actor.Character, Delivery: PiecesAdded{Piece: out.Piece}})
	}
	return out, err
}

// GrantPieces puts each grant's piece in the account's wardrobe, in one transaction, giving back those new to it; a second grant of a piece changes nothing.
func (m *Module) GrantPieces(
	ctx context.Context,
	account kernel.AccountID,
	grants []PieceGrant,
) ([]PieceGrant, error) {
	in := make([]model.PieceGrant, 0, len(grants))
	for _, g := range grants {
		in = append(in, model.PieceGrant{Piece: g.Piece, Cause: model.PieceCause(g.Cause), Ref: g.Ref})
	}
	added, err := m.svc.GrantPieces(ctx, account, in)
	out := make([]PieceGrant, 0, len(added))
	for _, g := range added {
		out = append(out, PieceGrant{Piece: g.Piece, Cause: string(g.Cause), Ref: g.Ref})
	}
	return out, err
}

// UnlockPieces puts each of the pieces in the account's wardrobe for the admin's unlock, whatever its source, in one transaction, giving back those new to it; a piece the wardrobe has stays as it was, and a piece not in the catalogue refuses the whole call. The testers' seed calls it; no player path does.
func (m *Module) UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error) {
	return m.svc.UnlockPieces(ctx, account, pieces)
}

// SetLook wears five picks, each checked against the catalogue, the account's wardrobe and the class's weapon kind.
func (m *Module) SetLook(ctx context.Context, actor Actor, r LookRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.SetLook(ctx, model.Actor(actor), LookInput{Key: r.Key, Look: model.Look(r.Look), Class: r.Class})
	return resultOf(res), err
}

// Wardrobe lists the account's pieces, oldest first.
func (m *Module) Wardrobe(ctx context.Context, account kernel.AccountID) ([]Piece, error) {
	found, err := m.svc.Pieces(ctx, account)
	out := make([]Piece, 0, len(found))
	for _, p := range found {
		out = append(out, Piece{ID: p.ID, Cause: string(p.Cause), Item: p.Item, AddedAt: p.AddedAt})
	}
	return out, err
}

// Look is the character's look, the zero Look when it never set one.
func (m *Module) Look(ctx context.Context, character kernel.CharacterID) (Look, error) {
	look, err := m.svc.Look(ctx, character)
	return Look(look), err
}

// Debit takes gold from the character's wallet, once per key; kernel.ErrNotEnoughGold when it holds less.
func (m *Module) Debit(ctx context.Context, actor Actor, r GoldRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Debit(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// Charged is what a cause moved in the character's wallet, the gold and the balance it left; false when it moved none: a charge whose answer the caller missed is found by its cause ID.
func (m *Module) Charged(
	ctx context.Context,
	character kernel.CharacterID,
	cause GoldCause,
	id uuid.UUID,
) (_ Wallet, found bool, err error) {
	w, found, err := m.svc.Charged(ctx, character, cause, id)
	return Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}, found, err
}

// Enhance tries once to raise a weapon, worn or in the bags, a level: it takes the gold and the materials, rolls the result and a break from +11, and keeps the try with its chances and rolls, in one transaction. A retried key replays its answer with no second roll.
func (m *Module) Enhance(ctx context.Context, actor Actor, r EnhanceRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Enhance(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// RaiseEnhancement raises a weapon of the character's to a level for the admin API: it only raises, and the rise is no try. The world must not hold the character.
func (m *Module) RaiseEnhancement(
	ctx context.Context,
	owner kernel.CharacterID,
	id kernel.ItemID,
	level int,
) (Result, error) {
	res, err := m.svc.RaiseEnhancement(ctx, owner, id, level)
	return resultOf(res), err
}

// Trade swaps what two players offered, each side's items and gold to the other, in one transaction under the trade's key: it all happens or nothing does, and a retry answers both sides again without moving anything. A side with no room for what comes in, an item that is worn or no longer there, or gold the wallet no longer holds refuses the whole trade.
func (m *Module) Trade(ctx context.Context, r TradeRequest) (Traded, error) {
	if err := checkKey(r.Key); err != nil {
		return Traded{}, err
	}
	a, b, err := m.svc.Trade(ctx, r)
	return Traded{A: resultOf(a), B: resultOf(b)}, err
}

// ShopBuy buys quantity of a template from a shop at its price; the caller checked that the shop sells it.
func (m *Module) ShopBuy(ctx context.Context, actor Actor, r ShopBuyRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.ShopBuy(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// ShopSell sells whole items or stacks to a shop for a share of their price, all of them or none.
func (m *Module) ShopSell(ctx context.Context, actor Actor, r ShopSellRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.ShopSell(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// BuyBack takes back an item sold, for the price the shop paid.
func (m *Module) BuyBack(ctx context.Context, actor Actor, r BuyBackRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.BuyBack(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// Sales lists what the character may buy back, newest first.
func (m *Module) Sales(ctx context.Context, owner kernel.CharacterID) ([]Sale, error) {
	found, err := m.svc.OpenSales(ctx, owner)
	out := make([]Sale, 0, len(found))
	for _, s := range found {
		out = append(out, Sale{ID: s.ID, Template: s.Template, Quantity: s.Quantity, Price: s.Price, Stats: s.Stats})
	}
	return out, err
}

// ClearBuyBack empties the character's buy-back list, at log-out and login.
func (m *Module) ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error {
	return m.svc.ClearBuyBack(ctx, owner)
}

// MarketList offers a quantity of an inventory item on the marketplace for a price, the whole listing's.
func (m *Module) MarketList(ctx context.Context, actor Actor, r ListRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.List(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// MarketUnlist takes a listing back, to the inventory or to Collect.
func (m *Module) MarketUnlist(ctx context.Context, actor Actor, r UnlistRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Unlist(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// MarketBuy buys a whole listing; one buyer to a listing, the other told it's gone.
func (m *Module) MarketBuy(ctx context.Context, actor Actor, r MarketBuyRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.MarketBuy(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// MarketCollect moves what waits at Collect into the inventory, what fits.
func (m *Module) MarketCollect(ctx context.Context, actor Actor, r CollectRequest) (Result, error) {
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.CollectItems(ctx, model.Actor(actor), r)
	return resultOf(res), err
}

// MarketSearch is a page of the open listings that pass the filters of s.
func (m *Module) MarketSearch(ctx context.Context, s SearchRequest) ([]Listing, error) {
	found, err := m.svc.Listings(ctx, s.model())
	return listingsOf(found), err
}

// MarketMine is the seller's open and sold listings, newest first.
func (m *Module) MarketMine(ctx context.Context, seller kernel.CharacterID) ([]Listing, error) {
	found, err := m.svc.MyListings(ctx, seller)
	return listingsOf(found), err
}

// MarketWaiting is what waits at the character's Collect, oldest first.
func (m *Module) MarketWaiting(ctx context.Context, owner kernel.CharacterID) ([]Item, error) {
	found, err := m.svc.Waiting(ctx, owner)
	return found, err
}
