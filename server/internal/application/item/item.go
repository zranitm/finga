// Package item is the item module's facade: inventories, and every change to them, each under an idempotency key; its types and kernel errors are the module's contract.
package item

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"finga/config"
	model "finga/internal/model/item"
	"finga/internal/shared/facade"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"finga/pkg/idempotency/idempotencypg"
	"finga/pkg/outbox/outboxpg"
	"finga/pkg/outbox/outboxprom"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
	"finga/pkg/runner"
)

// Module is the item module; every call to it goes through these methods.
type Module struct {
	calls *facade.Calls
	svc   useCases
}

// useCases is the module's use cases, as the facade calls them.
type useCases interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error)
	Add(ctx context.Context, actor model.Actor, in AddInput) (Changes, error)
	AddMany(ctx context.Context, actor model.Actor, drops []AddInput) (DropBatch, error)
	Move(ctx context.Context, actor model.Actor, in MoveInput) (Changes, error)
	Discard(ctx context.Context, actor model.Actor, in DiscardInput) (Changes, error)
	DiscardMany(ctx context.Context, actor model.Actor, in DiscardManyInput) (Changes, error)
	Use(ctx context.Context, actor model.Actor, in UseInput) (Changes, bool, error)
	GrantStarter(ctx context.Context, actor model.Actor) (Changes, error)
	Equip(ctx context.Context, actor model.Actor, in EquipInput) (Changes, error)
	Unequip(ctx context.Context, actor model.Actor, in UnequipInput) (Changes, error)
	HandIn(ctx context.Context, actor model.Actor, in HandInInput) (Changes, error)
	HandedIn(ctx context.Context, owner kernel.CharacterID, asked []QuestCompletion) ([]HandIn, error)
	AddToWardrobe(ctx context.Context, actor model.Actor, in WardrobeInput) (Changes, error)
	SetLook(ctx context.Context, actor model.Actor, in LookInput) (Changes, error)
	GrantPieces(ctx context.Context, account kernel.AccountID, grants []model.PieceGrant) ([]model.PieceGrant, error)
	UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error)
	Pieces(ctx context.Context, account kernel.AccountID) ([]model.Piece, error)
	Look(ctx context.Context, character kernel.CharacterID) (model.Look, error)
	Debit(ctx context.Context, actor model.Actor, in GoldInput) (Changes, error)
	ShopBuy(ctx context.Context, actor model.Actor, in ShopBuyInput) (Changes, error)
	Enhance(ctx context.Context, actor model.Actor, in EnhanceInput) (Changes, error)
	RaiseEnhancement(ctx context.Context, owner kernel.CharacterID, id kernel.ItemID, level int) (Changes, error)
	ShopSell(ctx context.Context, actor model.Actor, in ShopSellInput) (Changes, error)
	Trade(ctx context.Context, in TradeInput) (Changes, Changes, error)
	BuyBack(ctx context.Context, actor model.Actor, in BuyBackInput) (Changes, error)
	OpenSales(ctx context.Context, owner kernel.CharacterID) ([]model.ShopSale, error)
	ClearBuyBack(ctx context.Context, owner kernel.CharacterID) error
	Charged(
		ctx context.Context,
		character kernel.CharacterID,
		cause model.GoldCause,
		id uuid.UUID,
	) (model.Wallet, bool, error)
	List(ctx context.Context, actor model.Actor, in ListInput) (Changes, error)
	Unlist(ctx context.Context, actor model.Actor, in UnlistInput) (Changes, error)
	MarketBuy(ctx context.Context, actor model.Actor, in MarketBuyInput) (Changes, error)
	CollectItems(ctx context.Context, actor model.Actor, in CollectInput) (Changes, error)
	ExpireDue(ctx context.Context, now time.Time, limit int) (int, error)
	Listings(ctx context.Context, s model.Search) ([]model.Listing, error)
	MyListings(ctx context.Context, seller kernel.CharacterID) ([]model.Listing, error)
	Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
}

// expireBatch is the most listings one sweep expires; the next sweep takes the rest.
const expireBatch = 100

// sweepEvery is how often the sweeper ends the listings past their life.
const sweepEvery = time.Minute

// outboxCountEvery is how often the finga_outbox_unpublished gauge is counted again.
const outboxCountEvery = 15 * time.Second

// Deps are what the module is built from.
type Deps struct {
	Calls    *facade.Calls         // traces, counts and times its facade calls
	Logger   *slog.Logger          // its lines, tagged with the module
	Registry prometheus.Registerer // where it registers its own metrics
	Tasks    runner.Tasks          // where it adds its background jobs
	Config   config.Item
	Data     *gamedata.Data
	Pool     *pgxpool.Pool // the process's database, for its outbox and key retention
	Store    Store         // its persistence, which the wiring builds on Pool
	Dice     Dice          // the forge's random source, which the wiring chooses
}

// New builds the module and adds its outbox gauge and retention tasks.
func New(d Deps) (*Module, error) {
	cfg, log := d.Config, d.Logger
	outboxMetrics, err := outboxprom.New(d.Registry, "item")
	if err != nil {
		return nil, err
	}
	retentionMetrics, err := retentionprom.New(d.Registry, "item")
	if err != nil {
		return nil, err
	}
	pool := d.Pool
	d.Tasks.Task("outbox gauge", func(ctx context.Context) error {
		return outboxMetrics.Track(
			ctx,
			outboxCountEvery,
			func(ctx context.Context) (int64, error) { return outboxpg.Unpublished(ctx, pool) },
			log,
		)
	}, runner.Restartable)
	keys := retention.Policy{
		Keep:  cfg.IdempotencyKeys.Keep,
		Every: cfg.IdempotencyKeys.PruneEvery,
		Batch: cfg.IdempotencyKeys.PruneBatch,
		Gap:   cfg.IdempotencyKeys.PruneGap,
	}
	pruneKeys := func(ctx context.Context, before time.Time, limit int) (int64, error) {
		return idempotencypg.Prune(ctx, pool, before, limit)
	}
	d.Tasks.Task("idempotency key retention", func(ctx context.Context) error {
		return retention.Run(ctx, "idempotency_keys", keys, pruneKeys, retentionMetrics, log)
	}, runner.Restartable)
	outboxRows := func(keep time.Duration) retention.Policy {
		return retention.Policy{
			Keep:  keep,
			Every: cfg.Outbox.PruneEvery,
			Batch: cfg.Outbox.PruneBatch,
			Gap:   cfg.Outbox.PruneGap,
		}
	}
	d.Tasks.Task("outbox published retention", func(ctx context.Context) error {
		prune := func(ctx context.Context, before time.Time, limit int) (int64, error) {
			return outboxpg.PrunePublished(ctx, pool, before, limit)
		}
		return retention.Run(
			ctx,
			"outbox",
			outboxRows(cfg.Outbox.PublishedKeep),
			prune,
			retentionMetrics,
			log.With("rows", "published"),
		)
	}, runner.Restartable)
	if cfg.Outbox.UnpublishedKeep > 0 { // Stage 1 only: with Stage 2's relay it would delete events not yet sent
		d.Tasks.Task("outbox unpublished retention", func(ctx context.Context) error {
			prune := func(ctx context.Context, before time.Time, limit int) (int64, error) {
				return outboxpg.PruneUnpublished(ctx, pool, before, limit)
			}
			return retention.Run(
				ctx,
				"outbox",
				outboxRows(cfg.Outbox.UnpublishedKeep),
				prune,
				retentionMetrics,
				log.With("rows", "unpublished"),
			)
		}, runner.Restartable)
	}
	if d.Dice == nil {
		return nil, errors.New("item: the module needs a random source for the forge")
	}
	svc := newCases(casesDeps{Store: d.Store, Content: d.Data, Logger: log, Dice: d.Dice})
	d.Tasks.Task("market expiry", func(ctx context.Context) error {
		sweep := time.NewTicker(sweepEvery)
		defer sweep.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-sweep.C:
			}
			if n, err := svc.ExpireDue(ctx, time.Now(), expireBatch); err != nil {
				log.WarnContext(ctx, "the listing sweep failed; the next tries again", "err", err)
			} else if n > 0 {
				log.InfoContext(ctx, "listings expired", "count", n)
			}
		}
	}, runner.Restartable)
	return &Module{calls: d.Calls, svc: svc}, nil
}

// Inventory lists a character's items, those in its tabs then those it wears.
func (m *Module) Inventory(ctx context.Context, owner kernel.CharacterID) (_ Inventory, err error) {
	ctx, call := m.calls.Start(ctx, "Inventory")
	defer call.End(&err)
	inv, err := m.svc.Inventory(ctx, owner)
	return Inventory{
		Items:        itemsOf(inv.Items),
		Revision:     inv.Revision,
		Gold:         inv.Gold,
		GoldRevision: inv.GoldRevision,
	}, err
}

// Add puts a quantity of a template in the inventory.
func (m *Module) Add(ctx context.Context, actor Actor, r AddRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Add")
	defer call.End(&err)
	in, err := r.input(false) // cause, then key
	if err != nil {
		return Result{}, err
	}
	res, err := m.svc.Add(ctx, model.Actor(actor), in)
	return resultOf(res), err
}

// AddMany grants a batch of drops for one owner; a rule refuses a drop alone, and its outcome says which.
func (m *Module) AddMany(ctx context.Context, actor Actor, drops []AddRequest) (_ Batch, err error) {
	ctx, call := m.calls.Start(ctx, "AddMany")
	defer call.End(&err)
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
func (m *Module) Move(ctx context.Context, actor Actor, r MoveRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Move")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Move(ctx, model.Actor(actor), MoveInput(r))
	return resultOf(res), err
}

// Discard destroys an item or part of a stack.
func (m *Module) Discard(ctx context.Context, actor Actor, r DiscardRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Discard")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Discard(ctx, model.Actor(actor), DiscardInput(r))
	return resultOf(res), err
}

// DiscardMany destroys whole items or stacks, all of them or none.
func (m *Module) DiscardMany(ctx context.Context, actor Actor, r DiscardManyRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "DiscardMany")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.DiscardMany(ctx, model.Actor(actor), DiscardManyInput(r))
	return resultOf(res), err
}

// Use takes one of a usable item from its stack; replayed says the key was used before, and the result is that use's.
func (m *Module) Use(ctx context.Context, actor Actor, r UseRequest) (_ Result, replayed bool, err error) {
	ctx, call := m.calls.Start(ctx, "Use")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, false, err
	}
	res, replayed, err := m.svc.Use(ctx, model.Actor(actor), UseInput(r))
	return resultOf(res), replayed, err
}

// GrantStarter gives a new character its starter items, once.
func (m *Module) GrantStarter(ctx context.Context, actor Actor) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "GrantStarter")
	defer call.End(&err)
	res, err := m.svc.GrantStarter(ctx, model.Actor(actor))
	return resultOf(res), err
}

// Equip wears an inventory item, checked against the level, class and own stats the caller sends.
func (m *Module) Equip(ctx context.Context, actor Actor, r EquipRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Equip")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Equip(ctx, model.Actor(actor), EquipInput(r))
	return resultOf(res), err
}

// Unequip puts a worn item back in the Equip tab.
func (m *Module) Unequip(ctx context.Context, actor Actor, r UnequipRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Unequip")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Unequip(ctx, model.Actor(actor), UnequipInput(r))
	return resultOf(res), err
}

// HandIn takes the items a quest asks for and gives its rewards, once per completion.
func (m *Module) HandIn(ctx context.Context, actor Actor, r HandInRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "HandIn")
	defer call.End(&err)
	res, err := m.svc.HandIn(ctx, model.Actor(actor), r.input())
	return resultOf(res), err
}

// HandedIn is which of the completions asked about the character handed in, each with the reply it got.
func (m *Module) HandedIn(ctx context.Context, owner kernel.CharacterID, asked []Completion) (_ []HandedIn, err error) {
	ctx, call := m.calls.Start(ctx, "HandedIn")
	defer call.End(&err)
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

// AddToWardrobe takes one of an item that holds a piece and puts the piece in the account's wardrobe, in one transaction.
func (m *Module) AddToWardrobe(ctx context.Context, actor Actor, r WardrobeRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "AddToWardrobe")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.AddToWardrobe(ctx, model.Actor(actor), WardrobeInput(r))
	return resultOf(res), err
}

// GrantPieces puts each grant's piece in the account's wardrobe, in one transaction, giving back those new to it; a second grant of a piece changes nothing.
func (m *Module) GrantPieces(
	ctx context.Context,
	account kernel.AccountID,
	grants []PieceGrant,
) (_ []PieceGrant, err error) {
	ctx, call := m.calls.Start(ctx, "GrantPieces")
	defer call.End(&err)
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
func (m *Module) UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) (_ []string, err error) {
	ctx, call := m.calls.Start(ctx, "UnlockPieces")
	defer call.End(&err)
	return m.svc.UnlockPieces(ctx, account, pieces)
}

// SetLook wears five picks, each checked against the catalogue, the account's wardrobe and the class's weapon kind.
func (m *Module) SetLook(ctx context.Context, actor Actor, r LookRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "SetLook")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.SetLook(ctx, model.Actor(actor), LookInput{Key: r.Key, Look: model.Look(r.Look), Class: r.Class})
	return resultOf(res), err
}

// Wardrobe lists the account's pieces, oldest first.
func (m *Module) Wardrobe(ctx context.Context, account kernel.AccountID) (_ []Piece, err error) {
	ctx, call := m.calls.Start(ctx, "Wardrobe")
	defer call.End(&err)
	found, err := m.svc.Pieces(ctx, account)
	out := make([]Piece, 0, len(found))
	for _, p := range found {
		out = append(out, Piece{ID: p.ID, Cause: string(p.Cause), Item: p.Item, AddedAt: p.AddedAt})
	}
	return out, err
}

// Look is the character's look, the zero Look when it never set one.
func (m *Module) Look(ctx context.Context, character kernel.CharacterID) (_ Look, err error) {
	ctx, call := m.calls.Start(ctx, "Look")
	defer call.End(&err)
	look, err := m.svc.Look(ctx, character)
	return Look(look), err
}

// Debit takes gold from the character's wallet, once per key; kernel.ErrNotEnoughGold when it holds less.
func (m *Module) Debit(ctx context.Context, actor Actor, r GoldRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Debit")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Debit(ctx, model.Actor(actor), GoldInput(r))
	return resultOf(res), err
}

// Charged is what a cause moved in the character's wallet, the gold and the balance it left; false when it moved none: a charge whose answer the caller missed is found by its cause ID.
func (m *Module) Charged(
	ctx context.Context,
	character kernel.CharacterID,
	cause GoldCause,
	id uuid.UUID,
) (_ Wallet, found bool, err error) {
	ctx, call := m.calls.Start(ctx, "Charged")
	defer call.End(&err)
	w, found, err := m.svc.Charged(ctx, character, cause, id)
	return Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}, found, err
}

// Enhance tries once to raise a weapon, worn or in the bags, a level: it takes the gold and the materials, rolls the result and a break from +11, and keeps the try with its chances and rolls, in one transaction. A retried key replays its answer with no second roll.
func (m *Module) Enhance(ctx context.Context, actor Actor, r EnhanceRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "Enhance")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Enhance(ctx, model.Actor(actor), EnhanceInput(r))
	return resultOf(res), err
}

// RaiseEnhancement raises a weapon of the character's to a level for the admin API: it only raises, and the rise is no try. The world must not hold the character.
func (m *Module) RaiseEnhancement(
	ctx context.Context,
	owner kernel.CharacterID,
	id kernel.ItemID,
	level int,
) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "RaiseEnhancement")
	defer call.End(&err)
	res, err := m.svc.RaiseEnhancement(ctx, owner, id, level)
	return resultOf(res), err
}

// Trade swaps what two players offered, each side's items and gold to the other, in one transaction under the trade's key: it all happens or nothing does, and a retry answers both sides again without moving anything. A side with no room for what comes in, an item that is worn or no longer there, or gold the wallet no longer holds refuses the whole trade.
func (m *Module) Trade(ctx context.Context, r TradeRequest) (_ Traded, err error) {
	ctx, call := m.calls.Start(ctx, "Trade")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Traded{}, err
	}
	a, b, err := m.svc.Trade(ctx, TradeInput(r))
	return Traded{A: resultOf(a), B: resultOf(b)}, err
}

// ShopBuy buys quantity of a template from a shop at its price; the caller checked that the shop sells it.
func (m *Module) ShopBuy(ctx context.Context, actor Actor, r ShopBuyRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "ShopBuy")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.ShopBuy(ctx, model.Actor(actor), ShopBuyInput(r))
	return resultOf(res), err
}

// ShopSell sells whole items or stacks to a shop for a share of their price, all of them or none.
func (m *Module) ShopSell(ctx context.Context, actor Actor, r ShopSellRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "ShopSell")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.ShopSell(ctx, model.Actor(actor), ShopSellInput(r))
	return resultOf(res), err
}

// BuyBack takes back an item sold, for the price the shop paid.
func (m *Module) BuyBack(ctx context.Context, actor Actor, r BuyBackRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "BuyBack")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.BuyBack(ctx, model.Actor(actor), BuyBackInput(r))
	return resultOf(res), err
}

// Sales lists what the character may buy back, newest first.
func (m *Module) Sales(ctx context.Context, owner kernel.CharacterID) (_ []Sale, err error) {
	ctx, call := m.calls.Start(ctx, "Sales")
	defer call.End(&err)
	found, err := m.svc.OpenSales(ctx, owner)
	out := make([]Sale, 0, len(found))
	for _, s := range found {
		out = append(out, Sale{ID: s.ID, Template: s.Template, Quantity: s.Quantity, Price: s.Price, Stats: s.Stats})
	}
	return out, err
}

// ClearBuyBack empties the character's buy-back list, at log-out and login.
func (m *Module) ClearBuyBack(ctx context.Context, owner kernel.CharacterID) (err error) {
	ctx, call := m.calls.Start(ctx, "ClearBuyBack")
	defer call.End(&err)
	return m.svc.ClearBuyBack(ctx, owner)
}

// MarketList offers a quantity of an inventory item on the marketplace for a price, the whole listing's.
func (m *Module) MarketList(ctx context.Context, actor Actor, r ListRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "MarketList")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.List(ctx, model.Actor(actor), ListInput(r))
	return resultOf(res), err
}

// MarketUnlist takes a listing back, to the inventory or to Collect.
func (m *Module) MarketUnlist(ctx context.Context, actor Actor, r UnlistRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "MarketUnlist")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.Unlist(ctx, model.Actor(actor), UnlistInput(r))
	return resultOf(res), err
}

// MarketBuy buys a whole listing; one buyer to a listing, the other told it's gone.
func (m *Module) MarketBuy(ctx context.Context, actor Actor, r MarketBuyRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "MarketBuy")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.MarketBuy(ctx, model.Actor(actor), MarketBuyInput(r))
	return resultOf(res), err
}

// MarketCollect moves what waits at Collect into the inventory, what fits.
func (m *Module) MarketCollect(ctx context.Context, actor Actor, r CollectRequest) (_ Result, err error) {
	ctx, call := m.calls.Start(ctx, "MarketCollect")
	defer call.End(&err)
	if err := checkKey(r.Key); err != nil {
		return Result{}, err
	}
	res, err := m.svc.CollectItems(ctx, model.Actor(actor), CollectInput(r))
	return resultOf(res), err
}

// MarketSearch is a page of the open listings that pass the filters of s.
func (m *Module) MarketSearch(ctx context.Context, s SearchRequest) (_ []Listing, err error) {
	ctx, call := m.calls.Start(ctx, "MarketSearch")
	defer call.End(&err)
	found, err := m.svc.Listings(ctx, s.model())
	return listingsOf(found), err
}

// MarketMine is the seller's open and sold listings, newest first.
func (m *Module) MarketMine(ctx context.Context, seller kernel.CharacterID) (_ []Listing, err error) {
	ctx, call := m.calls.Start(ctx, "MarketMine")
	defer call.End(&err)
	found, err := m.svc.MyListings(ctx, seller)
	return listingsOf(found), err
}

// MarketWaiting is what waits at the character's Collect, oldest first.
func (m *Module) MarketWaiting(ctx context.Context, owner kernel.CharacterID) (_ []Item, err error) {
	ctx, call := m.calls.Start(ctx, "MarketWaiting")
	defer call.End(&err)
	found, err := m.svc.Waiting(ctx, owner)
	return itemsOf(found), err
}
