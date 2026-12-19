package item

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/uuidv7"

	"github.com/google/uuid"
)

// fakeCases records what the facade passed in and answers with what each test sets.
type fakeCases struct {
	actor     model.Actor
	owner     kernel.CharacterID
	in        any
	drops     []AddInput
	asked     []QuestCompletion
	inventory model.Inventory
	result    Changes
	batch     DropBatch
	handedIn  []HandIn
	account   kernel.AccountID
	pieces    []model.Piece
	granted   []model.PieceGrant
	unlocked  []string
	look      model.Look
	sales     []model.ShopSale
	listings  []model.Listing
	expired   int
	wallet    model.Wallet
	found     bool
	err       error
	calls     int
}

func (f *fakeCases) Debit(_ context.Context, actor model.Actor, in GoldRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) Charged(
	_ context.Context,
	character kernel.CharacterID,
	cause model.GoldCause,
	id uuid.UUID,
) (model.Wallet, bool, error) {
	f.calls++
	f.owner, f.in = character, [2]any{cause, id}
	return f.wallet, f.found, f.err
}

func (f *fakeCases) RaiseEnhancement(
	_ context.Context,
	owner kernel.CharacterID,
	id kernel.ItemID,
	level int,
) (Changes, error) {
	f.calls++
	f.in = [3]any{owner, id, level}
	return f.result, f.err
}

func (f *fakeCases) Trade(_ context.Context, in TradeRequest) (Changes, Changes, error) {
	f.calls++
	f.in = in
	return f.result, f.result, f.err
}

func (f *fakeCases) Enhance(_ context.Context, actor model.Actor, in EnhanceRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) ShopBuy(_ context.Context, actor model.Actor, in ShopBuyRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) ShopSell(_ context.Context, actor model.Actor, in ShopSellRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) BuyBack(_ context.Context, actor model.Actor, in BuyBackRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) OpenSales(_ context.Context, owner kernel.CharacterID) ([]model.ShopSale, error) {
	f.calls++
	f.owner = owner
	return f.sales, f.err
}

func (f *fakeCases) ClearBuyBack(_ context.Context, owner kernel.CharacterID) error {
	f.calls++
	f.owner = owner
	return f.err
}

func (f *fakeCases) List(_ context.Context, actor model.Actor, in ListRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) Unlist(_ context.Context, actor model.Actor, in UnlistRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) MarketBuy(_ context.Context, actor model.Actor, in MarketBuyRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) CollectItems(_ context.Context, actor model.Actor, in CollectRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) ExpireDue(_ context.Context, now time.Time, limit int) (int, error) {
	f.calls++
	f.in = [2]any{now, limit}
	return f.expired, f.err
}

func (f *fakeCases) PruneKeys(context.Context, time.Time, int) (int64, error)        { return 0, f.err }
func (f *fakeCases) PrunePublished(context.Context, time.Time, int) (int64, error)   { return 0, f.err }
func (f *fakeCases) PruneUnpublished(context.Context, time.Time, int) (int64, error) { return 0, f.err }
func (f *fakeCases) Unpublished(context.Context) (int64, error)                      { return 0, f.err }

func (f *fakeCases) Listings(_ context.Context, s model.Search) ([]model.Listing, error) {
	f.calls++
	f.in = s
	return f.listings, f.err
}

func (f *fakeCases) MyListings(_ context.Context, seller kernel.CharacterID) ([]model.Listing, error) {
	f.calls++
	f.owner = seller
	return f.listings, f.err
}

func (f *fakeCases) Waiting(_ context.Context, owner kernel.CharacterID) ([]model.Item, error) {
	f.calls++
	f.owner = owner
	return f.inventory.Items, f.err
}

func (f *fakeCases) AddToWardrobe(_ context.Context, actor model.Actor, in WardrobeRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) SetLook(_ context.Context, actor model.Actor, in LookInput) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) GrantPieces(
	_ context.Context,
	account kernel.AccountID,
	grants []model.PieceGrant,
) ([]model.PieceGrant, error) {
	f.calls++
	f.account, f.in = account, grants
	return f.granted, f.err
}

func (f *fakeCases) UnlockPieces(_ context.Context, account kernel.AccountID, pieces []string) ([]string, error) {
	f.calls++
	f.account, f.in = account, pieces
	return f.unlocked, f.err
}

func (f *fakeCases) Pieces(_ context.Context, account kernel.AccountID) ([]model.Piece, error) {
	f.calls++
	f.account = account
	return f.pieces, f.err
}

func (f *fakeCases) Look(_ context.Context, character kernel.CharacterID) (model.Look, error) {
	f.calls++
	f.owner = character
	return f.look, f.err
}

func (f *fakeCases) Inventory(_ context.Context, owner kernel.CharacterID) (model.Inventory, error) {
	f.calls++
	f.owner = owner
	return f.inventory, f.err
}

func (f *fakeCases) Add(_ context.Context, actor model.Actor, in AddInput) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) AddMany(_ context.Context, actor model.Actor, drops []AddInput) (DropBatch, error) {
	f.calls++
	f.actor, f.drops = actor, drops
	return f.batch, f.err
}

func (f *fakeCases) Move(_ context.Context, actor model.Actor, in MoveRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) Discard(_ context.Context, actor model.Actor, in DiscardRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) DiscardMany(_ context.Context, actor model.Actor, in DiscardManyRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) Use(_ context.Context, actor model.Actor, in UseRequest) (Changes, bool, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, true, f.err
}

func (f *fakeCases) GrantStarter(_ context.Context, actor model.Actor) (Changes, error) {
	f.calls++
	f.actor = actor
	return f.result, f.err
}

func (f *fakeCases) Equip(_ context.Context, actor model.Actor, in EquipRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) Unequip(_ context.Context, actor model.Actor, in UnequipRequest) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) HandIn(_ context.Context, actor model.Actor, in HandInInput) (Changes, error) {
	f.calls++
	f.actor, f.in = actor, in
	return f.result, f.err
}

func (f *fakeCases) HandedIn(_ context.Context, owner kernel.CharacterID, asked []QuestCompletion) ([]HandIn, error) {
	f.calls++
	f.owner, f.asked = owner, asked
	return f.handedIn, f.err
}

func newModule(t *testing.T, svc useCases) *Module {
	t.Helper()
	return moduleOver(svc)
}

var (
	actor = Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
	key   = "k-" + uuidv7.NewString()
	sword = model.Item{
		ID:         kernel.NewItemID(),
		TemplateID: "iron_sword",
		Owner:      actor.Character,
		Tab:        gamedata.Equip,
		Slot:       2,
		Quantity:   1,
		Stats:      &progression.ItemStats{PhysicalAttack: 7},
	}
	worn = model.Item{
		ID:         kernel.NewItemID(),
		TemplateID: "leather_cap",
		Owner:      actor.Character,
		Quantity:   1,
		EquipSlot:  "hat",
	}
	changed = Changes{
		Changed:   []model.Slot{{Tab: gamedata.Equip, Slot: 1}, {Tab: gamedata.Equip, Slot: 2, Item: &sword}},
		Equipment: []model.WornSlot{{Slot: "hat", Item: &worn}, {Slot: "weapon"}},
		Worn:      []model.Item{worn},
		Revision:  12,
	}
)

// wantChanged checks res is changed, as callers see it: every slot and item as it was.
func wantChanged(t *testing.T, res Result) {
	t.Helper()
	swordAt, wornAt := sword, worn
	want := Result{
		Changed:   []Slot{{Tab: gamedata.Equip, Slot: 1}, {Tab: gamedata.Equip, Slot: 2, Item: &swordAt}},
		Equipment: []EquipSlot{{Slot: "hat", Item: &wornAt}, {Slot: "weapon"}},
		Worn:      []Item{wornAt},
		Revision:  12,
	}
	same := res.Revision == want.Revision && slices.Equal(res.Worn, want.Worn) &&
		slices.EqualFunc(
			res.Changed,
			want.Changed,
			func(a, b Slot) bool { return a.Tab == b.Tab && a.Slot == b.Slot && equalAt(a.Item, b.Item) },
		) &&
		slices.EqualFunc(
			res.Equipment,
			want.Equipment,
			func(a, b EquipSlot) bool { return a.Slot == b.Slot && equalAt(a.Item, b.Item) },
		)
	if !same {
		t.Fatalf("got %+v, want %+v", res, want)
	}
}

func equalAt(a, b *Item) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func TestEachCallConvertsToAndFromTheModel(t *testing.T) {
	ctx := t.Context()
	f := &fakeCases{result: changed}
	m := newModule(t, f)
	gift := uuidv7.New()
	t.Run("Inventory", func(t *testing.T) {
		f.inventory = model.Inventory{Revision: 7, Items: []model.Item{sword, worn}}
		inv, err := m.Inventory(ctx, actor.Character)
		if err != nil || f.owner != actor.Character || inv.Revision != 7 ||
			!slices.Equal(inv.Items, []Item{sword, worn}) {
			t.Fatalf("got %+v for %v, err %v", inv, f.owner, err)
		}
		if got := inv.Items[0]; got.ID != sword.ID || got.Stats != sword.Stats || got.Tab != gamedata.Equip ||
			got.Slot != 2 {
			t.Fatalf("the sword reads %+v", got)
		}
	})
	t.Run("Add", func(t *testing.T) {
		res, err := m.Add(
			ctx,
			actor,
			AddRequest{
				Key:        key,
				TemplateID: "wooden_sword",
				Quantity:   1,
				Cause:      Cause{Type: CausePromotion, ID: gift},
				Stats:      sword.Stats,
			},
		)
		want := AddInput{
			Key:        key,
			TemplateID: "wooden_sword",
			Quantity:   1,
			Cause:      model.Cause{Type: model.CausePromotion, ID: gift},
			Stats:      sword.Stats,
		}
		if err != nil || f.in != want || f.actor != model.Actor(actor) {
			t.Fatalf("sent %+v for %+v, err %v", f.in, f.actor, err)
		}
		wantChanged(t, res)
	})
	t.Run("ShopBuy, ShopSell and BuyBack pass their requests as they are", func(t *testing.T) {
		sale := uuidv7.New()
		for _, tt := range []struct {
			call func() (Result, error)
			want any
		}{
			{func() (Result, error) {
				return m.ShopBuy(ctx, actor, ShopBuyRequest{Key: key, TemplateID: "red_potion", Quantity: 3})
			}, ShopBuyRequest{Key: key, TemplateID: "red_potion", Quantity: 3}},
			{func() (Result, error) {
				return m.BuyBack(ctx, actor, BuyBackRequest{Key: key, Sale: sale})
			}, BuyBackRequest{Key: key, Sale: sale}},
		} {
			res, err := tt.call()
			if err != nil || f.in != tt.want {
				t.Fatalf("sent %+v, want %+v, err %v", f.in, tt.want, err)
			}
			wantChanged(t, res)
		}
		ids := []kernel.ItemID{sword.ID, worn.ID}
		res, err := m.ShopSell(ctx, actor, ShopSellRequest{Key: key, ItemIDs: ids})
		if in, ok := f.in.(ShopSellRequest); err != nil || !ok || in.Key != key || !slices.Equal(in.ItemIDs, ids) {
			t.Fatalf("sent %+v, err %v", f.in, err)
		}
		wantChanged(t, res)
		f.sales = []model.ShopSale{{ID: sale, Template: "wooden_sword", Quantity: 1, Price: 56, Stats: sword.Stats}}
		got, err := m.Sales(ctx, actor.Character)
		if err != nil || f.owner != actor.Character ||
			!slices.Equal(
				got,
				[]Sale{{ID: sale, Template: "wooden_sword", Quantity: 1, Price: 56, Stats: sword.Stats}},
			) {
			t.Fatalf("sales %+v for %v, err %v", got, f.owner, err)
		}
		if err := m.ClearBuyBack(ctx, actor.Character); err != nil || f.owner != actor.Character {
			t.Fatalf("clear for %v, err %v", f.owner, err)
		}
	})
	t.Run("Move, Discard, DiscardMany and Use pass their requests as they are", func(t *testing.T) {
		for _, tt := range []struct {
			call func() (Result, error)
			want any
		}{
			{func() (Result, error) {
				return m.Move(ctx, actor, MoveRequest{Key: key, ItemID: sword.ID, Tab: gamedata.Equip, Slot: 4})
			}, MoveRequest{Key: key, ItemID: sword.ID, Tab: gamedata.Equip, Slot: 4}},
			{func() (Result, error) {
				return m.Discard(ctx, actor, DiscardRequest{Key: key, ItemID: sword.ID, Quantity: 1})
			}, DiscardRequest{Key: key, ItemID: sword.ID, Quantity: 1}},
			{func() (Result, error) {
				res, replayed, err := m.Use(ctx, actor, UseRequest{Key: key, ItemID: sword.ID, Template: "red_potion"})
				if !replayed {
					t.Error("Use lost replayed")
				}
				return res, err
			}, UseRequest{Key: key, ItemID: sword.ID, Template: "red_potion"}},
		} {
			res, err := tt.call()
			if err != nil || f.in != tt.want {
				t.Fatalf("sent %+v, want %+v, err %v", f.in, tt.want, err)
			}
			wantChanged(t, res)
		}
		ids := []kernel.ItemID{sword.ID, worn.ID}
		res, err := m.DiscardMany(ctx, actor, DiscardManyRequest{Key: key, ItemIDs: ids})
		if in, ok := f.in.(DiscardManyRequest); err != nil || !ok || in.Key != key || !slices.Equal(in.ItemIDs, ids) {
			t.Fatalf("sent %+v, err %v", f.in, err)
		}
		wantChanged(t, res)
	})
	t.Run("Equip and Unequip", func(t *testing.T) {
		r := EquipRequest{
			Key:       key,
			ItemID:    sword.ID,
			EquipSlot: "weapon",
			Level:     9,
			Class:     "warrior",
			Stats:     gamedata.Stats{STR: 4},
		}
		res, err := m.Equip(ctx, actor, r)
		if err != nil || f.in != r {
			t.Fatalf("sent %+v, err %v", f.in, err)
		}
		wantChanged(t, res)
		to := 6
		res, err = m.Unequip(ctx, actor, UnequipRequest{Key: key, EquipSlot: "hat", ToSlot: &to})
		if in, ok := f.in.(UnequipRequest); err != nil || !ok || in.EquipSlot != "hat" || in.ToSlot != &to {
			t.Fatalf("sent %+v, err %v", f.in, err)
		}
		wantChanged(t, res)
	})
	t.Run("GrantStarter", func(t *testing.T) {
		res, err := m.GrantStarter(ctx, actor)
		if err != nil || f.actor != model.Actor(actor) {
			t.Fatalf("for %+v, err %v", f.actor, err)
		}
		wantChanged(t, res)
	})
	t.Run("HandIn and HandedIn", func(t *testing.T) {
		r := HandInRequest{
			Quest:      "sticky_samples",
			Completion: 2,
			Take:       []gamedata.Grant{{Item: "slime_gel", Quantity: 5}},
			Give:       []Give{{TemplateID: "leather_cap", Quantity: 1, Stats: sword.Stats}},
		}
		res, err := m.HandIn(ctx, actor, r)
		in, ok := f.in.(HandInInput)
		if err != nil || !ok || in.Quest != "sticky_samples" || in.Completion != 2 || !slices.Equal(in.Take, r.Take) ||
			!slices.Equal(in.Give, []RewardLine{{TemplateID: "leather_cap", Quantity: 1, Stats: sword.Stats}}) {
			t.Fatalf("sent %+v, err %v", f.in, err)
		}
		wantChanged(t, res)
		f.handedIn = []HandIn{{Quest: "sticky_samples", Completion: 2, ID: gift, Result: changed}}
		found, err := m.HandedIn(
			ctx,
			actor.Character,
			[]Completion{{Quest: "sticky_samples", Completion: 2}, {Quest: "slime_cleanup", Completion: 1}},
		)
		if err != nil || len(found) != 1 || found[0].Quest != "sticky_samples" || found[0].Completion != 2 ||
			!slices.Equal(
				f.asked,
				[]QuestCompletion{{Quest: "sticky_samples", Completion: 2}, {Quest: "slime_cleanup", Completion: 1}},
			) {
			t.Fatalf("found %+v asking %+v, err %v", found, f.asked, err)
		}
		wantChanged(t, found[0].Result)
	})
	t.Run("UnlockPieces", func(t *testing.T) {
		f.unlocked = []string{"mage_robe"}
		added, err := m.UnlockPieces(ctx, actor.Account, []string{"knight_plate", "mage_robe"})
		in, ok := f.in.([]string)
		if err != nil || !ok || f.account != actor.Account ||
			!slices.Equal(in, []string{"knight_plate", "mage_robe"}) ||
			!slices.Equal(added, []string{"mage_robe"}) {
			t.Fatalf("sent %+v for %v, added %v, err %v", f.in, f.account, added, err)
		}
	})
	t.Run("GrantPieces", func(t *testing.T) {
		f.granted = []model.PieceGrant{{Piece: "helm_gold", Cause: model.PieceFromRank, Ref: "gold"}}
		added, err := m.GrantPieces(
			ctx,
			actor.Account,
			[]PieceGrant{
				{Piece: "helm_silver", Cause: PieceFromRank, Ref: "silver"},
				{Piece: "helm_gold", Cause: PieceFromRank, Ref: "gold"},
			},
		)
		in, ok := f.in.([]model.PieceGrant)
		if err != nil || !ok || f.account != actor.Account ||
			!slices.Equal(
				in,
				[]model.PieceGrant{
					{Piece: "helm_silver", Cause: model.PieceFromRank, Ref: "silver"},
					{Piece: "helm_gold", Cause: model.PieceFromRank, Ref: "gold"},
				},
			) {
			t.Fatalf("sent %+v for %v, err %v", f.in, f.account, err)
		}
		if !slices.Equal(added, []PieceGrant{{Piece: "helm_gold", Cause: "rank", Ref: "gold"}}) {
			t.Fatalf("added %+v", added)
		}
	})
}

// Each upkeep call reaches the use cases and answers what they answered.
func TestUpkeepCallsReachTheUseCases(t *testing.T) {
	ctx := t.Context()
	f := &fakeCases{err: errors.New("the store failed")}
	m := newModule(t, f)
	now := time.Now()
	for name, call := range map[string]func() error{
		"PruneKeys":        func() error { _, err := m.PruneKeys(ctx, now, 1); return err },
		"PrunePublished":   func() error { _, err := m.PrunePublished(ctx, now, 1); return err },
		"PruneUnpublished": func() error { _, err := m.PruneUnpublished(ctx, now, 1); return err },
		"Unpublished":      func() error { _, err := m.Unpublished(ctx); return err },
	} {
		if err := call(); !errors.Is(err, f.err) {
			t.Errorf("%s answered %v, want the use cases' error", name, err)
		}
	}
}

// A key, as every call that takes one checks it: a UUID, optionally k- prefixed.
func TestCheckKey(t *testing.T) {
	for _, tt := range []struct {
		key string
		ok  bool
	}{
		{uuidv7.NewString(), true},
		{"k-" + uuidv7.NewString(), true},
		{"", false},
		{"discard-1", false},
		{"k-" + strings.Repeat("x", 36), false},
		{key + strings.Repeat("x", 4096), false},
	} {
		if err := checkKey(
			tt.key,
		); (err == nil) != tt.ok ||
			err != nil && !errors.Is(err, kernel.ErrBadIdempotencyKey) {
			t.Errorf("key %.40q: got %v", tt.key, err)
		}
	}
}

// A bad key or cause is refused at the facade, before the module runs.
func TestAMalformedRequestNeverReachesTheModule(t *testing.T) {
	f := &fakeCases{}
	m := newModule(t, f)
	ctx := t.Context()
	for _, tt := range []struct {
		name string
		call func() error
		want error
	}{
		{"an Add without a key", func() error { _, err := m.Add(ctx, actor, AddRequest{Cause: Cause{Type: CauseDrop}}); return err }, kernel.ErrBadIdempotencyKey},
		{"an Add without a cause", func() error { _, err := m.Add(ctx, actor, AddRequest{Key: key}); return err }, kernel.ErrBadCause},
		{"an Add without a key or a cause, which names its cause as the handler does", func() error { _, err := m.Add(ctx, actor, AddRequest{}); return err }, kernel.ErrBadCause},
		{"a quest's cause, which only a hand-in names", func() error {
			_, err := m.Add(ctx, actor, AddRequest{Key: key, Cause: Cause{Type: CauseType(model.CauseQuest)}})
			return err
		}, kernel.ErrBadCause},
		{"a Move", func() error { _, err := m.Move(ctx, actor, MoveRequest{Key: "nope"}); return err }, kernel.ErrBadIdempotencyKey},
		{"a Discard", func() error { _, err := m.Discard(ctx, actor, DiscardRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a DiscardMany", func() error { _, err := m.DiscardMany(ctx, actor, DiscardManyRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a MarketList", func() error { _, err := m.MarketList(ctx, actor, ListRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a MarketUnlist", func() error { _, err := m.MarketUnlist(ctx, actor, UnlistRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a MarketBuy", func() error { _, err := m.MarketBuy(ctx, actor, MarketBuyRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a MarketCollect", func() error { _, err := m.MarketCollect(ctx, actor, CollectRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a ShopBuy", func() error { _, err := m.ShopBuy(ctx, actor, ShopBuyRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a ShopSell", func() error { _, err := m.ShopSell(ctx, actor, ShopSellRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a BuyBack", func() error { _, err := m.BuyBack(ctx, actor, BuyBackRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"a Use", func() error { _, _, err := m.Use(ctx, actor, UseRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"an Equip", func() error { _, err := m.Equip(ctx, actor, EquipRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"an Unequip", func() error { _, err := m.Unequip(ctx, actor, UnequipRequest{}); return err }, kernel.ErrBadIdempotencyKey},
		{"an AddMany of nothing", func() error { _, err := m.AddMany(ctx, actor, nil); return err }, kernel.ErrBadBatchSize},
		{"an AddMany of too many", func() error { _, err := m.AddMany(ctx, actor, make([]AddRequest, MaxBatch+1)); return err }, kernel.ErrBadBatchSize},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
	if f.calls != 0 {
		t.Fatalf("the module was called %d times", f.calls)
	}
}

// Each drop gets its outcome in order: a malformed one is refused alone before the module runs the rest, and the module's refusals reach callers as kernel errors.
func TestAddManyAnswersEachDrop(t *testing.T) {
	ok := func(key string) AddRequest {
		return AddRequest{Key: key, TemplateID: "slime_gel", Quantity: 1, Cause: Cause{Type: CauseDrop}}
	}
	key2, key3 := "k-"+uuidv7.NewString(), "k-"+uuidv7.NewString()
	f := &fakeCases{batch: DropBatch{
		Outcomes: []DropOutcome{
			{},
			{Replayed: true, Result: changed},
			{Err: fmt.Errorf("add: %w", kernel.ErrEtcTabFull)},
		},
		Changed:  changed.Changed,
		Revision: 12,
	}}
	m := newModule(t, f)
	b, err := m.AddMany(
		t.Context(),
		actor,
		[]AddRequest{ok(key), ok("not-a-uuid"), ok(key2), {Key: key3, TemplateID: "slime_gel", Quantity: 1}, ok(key3)},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.drops) != 3 || f.drops[0].Key != key || f.drops[1].Key != key2 || f.drops[2].Key != key3 ||
		f.drops[0].Cause.Type != model.CauseDrop {
		t.Fatalf("the module got %+v", f.drops)
	}
	refusals := []error{nil, kernel.ErrBadIdempotencyKey, nil, kernel.ErrBadCause, kernel.ErrEtcTabFull}
	for i, want := range refusals {
		if got := b.Outcomes[i].Err; want == nil && got != nil || want != nil && !errors.Is(got, want) {
			t.Fatalf("drop %d refused by %v, want %v", i, got, want)
		}
	}
	if !errors.Is(b.Outcomes[4].Err, kernel.ErrEtcTabFull) || !b.Outcomes[2].Replayed || b.Revision != 12 ||
		len(b.Changed) != 2 {
		t.Fatalf("batch %+v", b)
	}
	wantChanged(t, b.Outcomes[2].Result)

	f.calls = 0
	if b, err := m.AddMany(
		t.Context(),
		actor,
		[]AddRequest{ok("bad"), {}},
	); err != nil || f.calls != 0 || !errors.Is(b.Outcomes[0].Err, kernel.ErrBadIdempotencyKey) ||
		!errors.Is(b.Outcomes[1].Err, kernel.ErrBadIdempotencyKey) {
		t.Fatalf(
			"a batch with no drop left, the second without a key or a cause, as the handler names: %+v after %d calls, err %v",
			b,
			f.calls,
			err,
		)
	}
}

// What a command changed is told to its character, by the module's stream: the slots, then for an add to the wardrobe the piece; a command that failed or changed nothing tells no one.
func TestACommandsChangesAreToldToItsCharacter(t *testing.T) {
	f := &fakeCases{result: Changes{Piece: "knight_plate", Revision: 7, Changed: []model.Slot{{Tab: "gear", Slot: 2}}}}
	m := newModule(t, f)
	sub := m.Subscribe("node")
	defer sub.Close()
	if _, err := m.AddToWardrobe(t.Context(), actor, WardrobeRequest{Key: key}); err != nil {
		t.Fatal(err)
	}
	want := []Told{
		{To: actor.Character, Delivery: InventoryChanged{Changed: []Slot{{Tab: "gear", Slot: 2}}, Revision: 7}},
		{To: actor.Character, Delivery: PiecesAdded{Piece: "knight_plate"}},
	}
	for _, w := range want {
		select {
		case got := <-sub.C():
			if !reflect.DeepEqual(got, w) {
				t.Fatalf("told %+v, want %+v", got, w)
			}
		default:
			t.Fatalf("nothing told, want %+v", w)
		}
	}
	f.err = kernel.ErrItemHeld
	if _, err := m.AddToWardrobe(t.Context(), actor, WardrobeRequest{Key: key}); err == nil {
		t.Fatal("a failed add succeeded")
	}
	f.err, f.result = nil, Changes{Revision: 8, Changed: []model.Slot{{Tab: "gear", Slot: 3}}}
	for name, call := range map[string]func() error{
		"a move": func() error { _, err := m.Move(t.Context(), actor, MoveRequest{Key: key}); return err },
		"a discard": func() error {
			_, err := m.Discard(t.Context(), actor, DiscardRequest{Key: key})
			return err
		},
		"a discard of many": func() error {
			_, err := m.DiscardMany(t.Context(), actor, DiscardManyRequest{Key: key})
			return err
		},
	} {
		if err := call(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		select {
		case got := <-sub.C():
			if want := (Told{To: actor.Character, Delivery: InventoryChanged{Changed: []Slot{{Tab: "gear", Slot: 3}}, Revision: 8}}); !reflect.DeepEqual(
				got,
				want,
			) {
				t.Fatalf("%s told %+v, want %+v", name, got, want)
			}
		default:
			t.Fatalf("%s told nothing", name)
		}
	}
	f.result = Changes{}
	if _, err := m.Move(t.Context(), actor, MoveRequest{Key: key}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sub.C():
		t.Fatalf("a failed add, or a move that changed nothing, told %+v", got)
	default:
	}
}
