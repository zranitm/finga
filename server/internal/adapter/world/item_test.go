package world_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	adapter "finga/internal/adapter/world"
	"finga/internal/application/item"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/copytest"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// itemFake records what it is asked and answers canned values, or err.
type itemFake struct {
	actors []item.Actor

	adds     []item.AddRequest
	batches  [][]item.AddRequest
	uses     []item.UseRequest
	equips   []item.EquipRequest
	unequips []item.UnequipRequest
	enhances []item.EnhanceRequest
	handIns  []item.HandInRequest
	lookups  [][]item.Completion
	looks    []item.LookRequest
	owners   []kernel.CharacterID
	accounts []kernel.AccountID
	grants   [][]item.PieceGrant
	debits   []item.GoldRequest
	charges  [][2]any

	shopBuys   []item.ShopBuyRequest
	shopSells  []item.ShopSellRequest
	buyBacks   []item.BuyBackRequest
	lists      []item.ListRequest
	unlists    []item.UnlistRequest
	marketBuys []item.MarketBuyRequest
	collects   []item.CollectRequest
	trades     []item.TradeRequest
	traded     item.Traded
	searches   []item.SearchRequest
	sales      []item.Sale
	listings   []item.Listing
	waiting    []item.Item

	batch     item.Batch
	result    item.Result
	replayed  bool
	inventory item.Inventory
	look      item.Look
	handedIn  func(asked []item.Completion) []item.HandedIn
	granted   []item.PieceGrant
	err       error
}

func (f *itemFake) Charged(
	_ context.Context,
	owner kernel.CharacterID,
	cause item.GoldCause,
	id uuid.UUID,
) (item.Wallet, bool, error) {
	f.owners = append(f.owners, owner)
	f.charges = append(f.charges, [2]any{cause, id})
	if f.result.Wallet == nil {
		return item.Wallet{}, false, f.err
	}
	return *f.result.Wallet, true, f.err
}

func (f *itemFake) Debit(_ context.Context, a item.Actor, r item.GoldRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.debits = append(f.debits, r)
	return f.result, f.err
}

func (f *itemFake) GrantPieces(
	_ context.Context,
	account kernel.AccountID,
	grants []item.PieceGrant,
) ([]item.PieceGrant, error) {
	f.accounts = append(f.accounts, account)
	f.grants = append(f.grants, grants)
	return f.granted, f.err
}

func (f *itemFake) Inventory(_ context.Context, owner kernel.CharacterID) (item.Inventory, error) {
	f.owners = append(f.owners, owner)
	return f.inventory, f.err
}

func (f *itemFake) Add(_ context.Context, a item.Actor, r item.AddRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.adds = append(f.adds, r)
	return f.result, f.err
}

func (f *itemFake) AddMany(_ context.Context, a item.Actor, drops []item.AddRequest) (item.Batch, error) {
	f.actors = append(f.actors, a)
	f.batches = append(f.batches, drops)
	return f.batch, f.err
}

func (f *itemFake) ShopBuy(_ context.Context, a item.Actor, r item.ShopBuyRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.shopBuys = append(f.shopBuys, r)
	return f.result, f.err
}

func (f *itemFake) ShopSell(_ context.Context, a item.Actor, r item.ShopSellRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.shopSells = append(f.shopSells, r)
	return f.result, f.err
}

func (f *itemFake) BuyBack(_ context.Context, a item.Actor, r item.BuyBackRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.buyBacks = append(f.buyBacks, r)
	return f.result, f.err
}

func (f *itemFake) Sales(_ context.Context, owner kernel.CharacterID) ([]item.Sale, error) {
	f.owners = append(f.owners, owner)
	return f.sales, f.err
}

func (f *itemFake) MarketList(_ context.Context, a item.Actor, r item.ListRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.lists = append(f.lists, r)
	return f.result, f.err
}

func (f *itemFake) MarketUnlist(_ context.Context, a item.Actor, r item.UnlistRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.unlists = append(f.unlists, r)
	return f.result, f.err
}

func (f *itemFake) MarketBuy(_ context.Context, a item.Actor, r item.MarketBuyRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.marketBuys = append(f.marketBuys, r)
	return f.result, f.err
}

func (f *itemFake) Trade(_ context.Context, r item.TradeRequest) (item.Traded, error) {
	f.trades = append(f.trades, r)
	return f.traded, f.err
}

func (f *itemFake) MarketCollect(_ context.Context, a item.Actor, r item.CollectRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.collects = append(f.collects, r)
	return f.result, f.err
}

func (f *itemFake) MarketSearch(_ context.Context, s item.SearchRequest) ([]item.Listing, error) {
	f.searches = append(f.searches, s)
	return f.listings, f.err
}

func (f *itemFake) MarketMine(_ context.Context, seller kernel.CharacterID) ([]item.Listing, error) {
	f.owners = append(f.owners, seller)
	return f.listings, f.err
}

func (f *itemFake) MarketWaiting(_ context.Context, owner kernel.CharacterID) ([]item.Item, error) {
	f.owners = append(f.owners, owner)
	return f.waiting, f.err
}

func (f *itemFake) Use(_ context.Context, a item.Actor, r item.UseRequest) (item.Result, bool, error) {
	f.actors = append(f.actors, a)
	f.uses = append(f.uses, r)
	return f.result, f.replayed, f.err
}

func (f *itemFake) GrantStarter(_ context.Context, a item.Actor) (item.Result, error) {
	f.actors = append(f.actors, a)
	return item.Result{}, f.err
}

func (f *itemFake) Equip(_ context.Context, a item.Actor, r item.EquipRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.equips = append(f.equips, r)
	return f.result, f.err
}

func (f *itemFake) Unequip(_ context.Context, a item.Actor, r item.UnequipRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.unequips = append(f.unequips, r)
	return f.result, f.err
}

func (f *itemFake) Enhance(_ context.Context, a item.Actor, r item.EnhanceRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.enhances = append(f.enhances, r)
	return f.result, f.err
}

func (f *itemFake) HandIn(_ context.Context, a item.Actor, r item.HandInRequest) (item.Result, error) {
	f.actors = append(f.actors, a)
	f.handIns = append(f.handIns, r)
	return f.result, f.err
}

func (f *itemFake) SetLook(_ context.Context, actor item.Actor, r item.LookRequest) (item.Result, error) {
	f.actors = append(f.actors, actor)
	f.looks = append(f.looks, r)
	return f.result, f.err
}

func (f *itemFake) Look(_ context.Context, owner kernel.CharacterID) (item.Look, error) {
	f.owners = append(f.owners, owner)
	return f.look, f.err
}

func (f *itemFake) HandedIn(
	_ context.Context,
	owner kernel.CharacterID,
	asked []item.Completion,
) ([]item.HandedIn, error) {
	f.owners = append(f.owners, owner)
	f.lookups = append(f.lookups, asked)
	if f.handedIn == nil {
		return nil, f.err
	}
	return f.handedIn(asked), f.err
}

// A feat's pieces go to the account as grants of cause feat, each naming its feat, and those new come back.
func TestGrantFeatPiecesGrantsEachUnderItsFeat(t *testing.T) {
	f := &itemFake{granted: []item.PieceGrant{{Piece: "crimson_helm", Cause: item.PieceFromFeat, Ref: "first_boss"}}}
	account := kernel.NewAccountID()
	got, err := adapter.NewEquipment(f).
		GrantFeatPieces(t.Context(), account, []model.FeatPiece{{Piece: "crimson_helm", Feat: "first_boss"}, {Piece: "wanderer_hat", Feat: "level_10"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []item.PieceGrant{
		{Piece: "crimson_helm", Cause: item.PieceFromFeat, Ref: "first_boss"},
		{Piece: "wanderer_hat", Cause: item.PieceFromFeat, Ref: "level_10"},
	}
	if !reflect.DeepEqual(f.grants, [][]item.PieceGrant{want}) || f.accounts[0] != account {
		t.Fatalf("sent %+v for %v", f.grants, f.accounts)
	}
	if !reflect.DeepEqual(got, []model.FeatPiece{{Piece: "crimson_helm", Feat: "first_boss"}}) {
		t.Fatalf("added %+v", got)
	}
}

func TestLootAsksForAnOwnersDropsEachUnderItsOwnKey(t *testing.T) {
	f := &itemFake{}
	roll := &progression.ItemStats{PhysicalAttack: 6, MaxHP: 10}
	in := model.GrantCall{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID(), Drops: []model.Grant{
		{Key: uuidv7.New(), Template: "iron_sword", Quantity: 1, Stats: roll},
		{Key: uuidv7.New(), Template: "slime_gel", Quantity: 2},
	}}
	if _, err := adapter.NewLoot(f).AddMany(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if f.actors[0] != (item.Actor{Account: in.Account, Character: in.Character}) || len(f.batches) != 1 ||
		len(f.batches[0]) != 2 {
		t.Fatalf("actors %+v, batches %+v", f.actors, f.batches)
	}
	for k, d := range f.batches[0] {
		g := in.Drops[k]
		want := item.AddRequest{
			Key:        g.Key.String(),
			TemplateID: g.Template,
			Quantity:   g.Quantity,
			Cause:      item.Cause{Type: item.CauseDrop, ID: g.Key},
			Stats:      g.Stats,
		}
		if !reflect.DeepEqual(d, want) {
			t.Fatalf("drop %d: %+v, want %+v", k, d, want)
		}
	}
}

// A roll crosses to the item module and back as a copy, as it did through the wire, so neither module sees the other change it.
func TestARollCrossesAsACopy(t *testing.T) {
	roll := &progression.ItemStats{PhysicalAttack: 6}
	f := &itemFake{
		result: item.Result{
			Changed: []item.Slot{{Item: &item.Item{Stats: &progression.ItemStats{PhysicalDefense: 3}}}},
		},
	}
	if _, err := adapter.NewLoot(f).
		AddMany(t.Context(), model.GrantCall{Drops: []model.Grant{{Key: uuidv7.New(), Stats: roll}}}); err != nil {
		t.Fatal(err)
	}
	got, err := adapter.NewEquipment(f).Give(t.Context(), model.GiftCall{Key: uuidv7.New(), Stats: roll})
	if err != nil {
		t.Fatal(err)
	}
	roll.PhysicalAttack, f.result.Changed[0].Item.Stats.PhysicalDefense = 99, 99
	if f.batches[0][0].Stats.PhysicalAttack != 6 || f.adds[0].Stats.PhysicalAttack != 6 ||
		got.Slots[0].Item.Stats.PhysicalDefense != 3 {
		t.Fatalf(
			"a roll is shared: sent %+v and %+v, got back %+v",
			f.batches[0][0].Stats,
			f.adds[0].Stats,
			got.Slots[0].Item.Stats,
		)
	}
}

func TestLootReadsEachDropsAnswer(t *testing.T) {
	gel, potion := kernel.NewItemID(), kernel.NewItemID()
	rule := errors.New("the model's cause")
	f := &itemFake{batch: item.Batch{
		Outcomes: []item.Outcome{
			{},
			{
				Replayed: true,
				Result: item.Result{
					Revision: 8,
					Changed: []item.Slot{
						{
							Tab:  gamedata.Use,
							Slot: 1,
							Item: &item.Item{ID: potion, TemplateID: "red_potion", Quantity: 1},
						},
					},
				},
			},
			{Err: fmt.Errorf("%w: %w", kernel.ErrEtcTabFull, rule)},
			{Err: kernel.ErrIdempotencyKeyReused},
			{Err: kernel.ErrUseTabFull},
			{Err: kernel.ErrEquipTabFull},
			{Err: kernel.ErrBadRoll},
			{Err: errors.New("not a rule")},
		},
		Changed: []item.Slot{
			{Tab: gamedata.Etc, Slot: 2, Item: &item.Item{ID: gel, TemplateID: "slime_gel", Quantity: 7}},
			{Tab: gamedata.Etc, Slot: 4},
		},
		Revision: 31,
	}}
	got, err := adapter.NewLoot(f).AddMany(t.Context(), model.GrantCall{Drops: make([]model.Grant, 8)})
	if err != nil {
		t.Fatal(err)
	}
	badRoll, _ := kernel.ReasonOf(kernel.ErrBadRoll)
	want := model.Granted{
		Outcomes: []model.GrantOutcome{
			{Kind: model.GrantAdded},
			{
				Kind: model.GrantReplayed,
				Replayed: model.Inventory{
					Revision: 8,
					Slots: []model.Slot{
						{
							Tab:  gamedata.Use,
							Slot: 1,
							Item: &model.SlotItem{ID: potion, Template: "red_potion", Quantity: 1},
						},
					},
				},
			},
			{Kind: model.GrantNoRoom},
			{Kind: model.GrantReplayed},
			{Kind: model.GrantNoRoom},
			{Kind: model.GrantNoRoom},
			{Kind: model.GrantRefused, Reason: badRoll},
			{Kind: model.GrantRefused},
		},
		Added: model.Inventory{
			Revision: 31,
			Slots: []model.Slot{
				{Tab: gamedata.Etc, Slot: 2, Item: &model.SlotItem{ID: gel, Template: "slime_gel", Quantity: 7}},
				{Tab: gamedata.Etc, Slot: 4},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// A gold line goes to the item module as a drop with no template, its cause named or a drop's, and comes back with the gold it moved and the balance it left, new or replayed.
func TestLootCreditsAGoldLine(t *testing.T) {
	key := uuidv7.New()
	f := &itemFake{batch: item.Batch{Outcomes: []item.Outcome{
		{Wallet: &item.Wallet{Balance: 40, Delta: 12}},
		{Replayed: true, Wallet: &item.Wallet{Balance: 28, Delta: 28}},
	}}}
	got, err := adapter.NewLoot(f).
		AddMany(t.Context(), model.GrantCall{Drops: []model.Grant{{Key: key, Gold: 12}, {Key: uuidv7.New(), Gold: 28, GoldCause: "boss"}}})
	if err != nil {
		t.Fatal(err)
	}
	sent := last(f.batches)
	if sent[0].Gold != 12 || sent[0].TemplateID != "" || sent[0].GoldCause != "" || sent[1].Gold != 28 ||
		sent[1].GoldCause != item.GoldBoss {
		t.Fatalf("the module was asked for %+v", sent)
	}
	if o := got.Outcomes; o[0].Kind != model.GrantAdded || *o[0].Wallet != (model.Wallet{Balance: 40, Delta: 12}) ||
		o[1].Kind != model.GrantReplayed ||
		*o[1].Wallet != (model.Wallet{Balance: 28, Delta: 28}) {
		t.Fatalf("outcomes %+v", o)
	}
}

func TestLootReturnsAFailedCallsError(t *testing.T) {
	cause := errors.New("down")
	if _, err := adapter.NewLoot(&itemFake{err: cause}).
		AddMany(t.Context(), model.GrantCall{}); !errors.Is(
		err,
		cause,
	) {
		t.Fatalf("got %v", err)
	}
}

func TestEquipmentWearsWithTheLiveLevelAndClass(t *testing.T) {
	sword, hat := kernel.NewItemID(), kernel.NewItemID()
	swordRoll, hatRoll := progression.ItemStats{
		PhysicalAttack: 17,
		MaxHP:          5,
	}, progression.ItemStats{
		PhysicalDefense: 3,
		MaxHP:           10,
	}
	wornSword := item.Item{ID: sword, TemplateID: "iron_sword", Quantity: 1, EquipSlot: "weapon", Stats: &swordRoll}
	wornHat := item.Item{ID: hat, TemplateID: "leather_cap", Quantity: 1, EquipSlot: "hat", Stats: &hatRoll}
	f := &itemFake{result: item.Result{
		Changed:   []item.Slot{{Tab: gamedata.Equip, Slot: 4}},
		Equipment: []item.EquipSlot{{Slot: "weapon", Item: &wornSword}, {Slot: "hat"}},
		Worn: []item.Item{
			wornSword,
			wornHat,
			{ID: kernel.NewItemID(), TemplateID: "slime_gel"},
			{TemplateID: "plain", EquipSlot: "ring"},
		},
		Revision: 21,
	}}
	e := adapter.NewEquipment(f)
	call := model.EquipCall{
		Account:   kernel.NewAccountID(),
		Character: kernel.NewCharacterID(),
		Key:       "k-1",
		Item:      sword,
		EquipSlot: "ring1",
		Level:     9,
		Class:     kernel.Class("warrior"),
		Stats:     gamedata.Stats{STR: 1, DEX: 2},
	}
	got, err := e.Equip(t.Context(), call)
	if err != nil {
		t.Fatal(err)
	}
	wantReq := item.EquipRequest{
		Key:       "k-1",
		ItemID:    sword,
		EquipSlot: "ring1",
		Level:     9,
		Class:     kernel.Class("warrior"),
		Stats:     call.Stats,
	}
	if f.actors[0] != (item.Actor{Account: call.Account, Character: call.Character}) ||
		!reflect.DeepEqual(f.equips[0], wantReq) {
		t.Fatalf("sent %+v for %+v", f.equips[0], f.actors[0])
	}
	want := model.Equipped{
		Slots: []model.Slot{{Tab: gamedata.Equip, Slot: 4}},
		Equipment: []model.EquipSlot{
			{Slot: "weapon", Item: &model.SlotItem{ID: sword, Template: "iron_sword", Quantity: 1, Stats: &swordRoll}},
			{Slot: "hat"},
		},
		Worn: model.Worn{
			Revision: 21,
			Items: []model.WornItem{
				{Template: "iron_sword", Stats: swordRoll},
				{Template: "leather_cap", Stats: hatRoll},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// A forge try goes to the item module as the character's, and comes back as what it changed, what is worn after it, its gold and its outcome, with the weapon's level on the slot it names.
func TestEquipmentEnhancesAndReadsTheTryBack(t *testing.T) {
	sword := kernel.NewItemID()
	roll := progression.ItemStats{PhysicalAttack: 10}
	breakRoll := 3
	f := &itemFake{result: item.Result{
		Revision: 8,
		Changed:  []item.Slot{{Tab: gamedata.Etc, Slot: 2}},
		Equipment: []item.EquipSlot{
			{
				Slot: "weapon",
				Item: &item.Item{
					ID:          sword,
					TemplateID:  "iron_sword",
					Quantity:    1,
					Stats:       &roll,
					EquipSlot:   "weapon",
					Enhancement: 12,
				},
			},
		},
		Worn: []item.Item{
			{ID: sword, TemplateID: "iron_sword", Stats: &roll, EquipSlot: "weapon", Enhancement: 12},
		},
		Wallet: &item.Wallet{Balance: 500, Delta: -400, Revision: 9},
		Enhanced: &item.Enhanced{
			Result:      "succeeded",
			From:        11,
			To:          12,
			Chance:      25,
			Roll:        3,
			BreakChance: 10,
			BreakRoll:   &breakRoll,
		},
	}}
	account, id := kernel.NewAccountID(), kernel.NewCharacterID()
	got, err := adapter.NewEquipment(f).
		Enhance(t.Context(), model.EnhanceCall{Account: account, Character: id, Key: "k-4", Item: sword, At: 11})
	if err != nil {
		t.Fatal(err)
	}
	if want := []item.EnhanceRequest{
		{Key: "k-4", ItemID: sword, At: 11},
	}; !reflect.DeepEqual(f.enhances, want) ||
		f.actors[0] != (item.Actor{Account: account, Character: id}) {
		t.Fatalf("sent %+v for %+v", f.enhances, f.actors)
	}
	want := model.Enhancing{
		Slots: []model.Slot{{Tab: gamedata.Etc, Slot: 2}},
		Equipment: []model.EquipSlot{
			{
				Slot: "weapon",
				Item: &model.SlotItem{ID: sword, Template: "iron_sword", Quantity: 1, Stats: &roll, Enhancement: 12},
			},
		},
		Worn: model.Worn{
			Revision: 8,
			Items:    []model.WornItem{{Template: "iron_sword", Stats: roll, Enhancement: 12}},
		},
		Wallet: &model.Wallet{Balance: 500, Delta: -400, Revision: 9},
		Outcome: model.Enhanced{
			Item:        sword,
			Result:      "succeeded",
			From:        11,
			To:          12,
			Chance:      25,
			Roll:        3,
			BreakChance: 10,
			BreakRoll:   &breakRoll,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestEquipmentUnequipsToASlotOrTheFirstFree(t *testing.T) {
	f := &itemFake{result: item.Result{Revision: 3}}
	e := adapter.NewEquipment(f)
	to := 6
	account, id := kernel.NewAccountID(), kernel.NewCharacterID()
	for _, c := range []model.UnequipCall{
		{Account: account, Character: id, Key: "k-2", EquipSlot: "hat", ToSlot: &to},
		{Account: account, Character: id, Key: "k-3", EquipSlot: "hat"},
	} {
		got, err := e.Unequip(t.Context(), c)
		if err != nil || got.Worn.Revision != 3 {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	want := []item.UnequipRequest{{Key: "k-2", EquipSlot: "hat", ToSlot: &to}, {Key: "k-3", EquipSlot: "hat"}}
	if !reflect.DeepEqual(f.unequips, want) || f.actors[1] != (item.Actor{Account: account, Character: id}) {
		t.Fatalf("sent %+v", f.unequips)
	}
}

func TestEquipmentUsesAnItemAndSaysWhetherItReplayed(t *testing.T) {
	potion := kernel.NewItemID()
	f := &itemFake{
		replayed: true,
		result: item.Result{
			Revision: 5,
			Changed: []item.Slot{
				{Tab: gamedata.Use, Slot: 1, Item: &item.Item{ID: potion, TemplateID: "red_potion", Quantity: 2}},
			},
		},
	}
	c := model.UseCall{
		Account:   kernel.NewAccountID(),
		Character: kernel.NewCharacterID(),
		Key:       "k-4",
		Item:      potion,
		Template:  "red_potion",
	}
	got, replayed, err := adapter.NewEquipment(f).Use(t.Context(), c)
	if err != nil || !replayed {
		t.Fatalf("replayed %v, %v", replayed, err)
	}
	want := model.Inventory{
		Revision: 5,
		Slots: []model.Slot{
			{Tab: gamedata.Use, Slot: 1, Item: &model.SlotItem{ID: potion, Template: "red_potion", Quantity: 2}},
		},
	}
	if !reflect.DeepEqual(got, want) ||
		!reflect.DeepEqual(f.uses, []item.UseRequest{{Key: "k-4", ItemID: potion, Template: "red_potion"}}) ||
		f.actors[0] != (item.Actor{Account: c.Account, Character: c.Character}) {
		t.Fatalf("got %+v, sent %+v", got, f.uses)
	}
}

func TestHandInSendsTheQuestsLinesAndReadsWhatChanged(t *testing.T) {
	gel := kernel.NewItemID()
	f := &itemFake{
		result: item.Result{
			Revision: 9,
			Changed: []item.Slot{
				{Tab: gamedata.Etc, Slot: 0},
				{Tab: gamedata.Etc, Slot: 1, Item: &item.Item{ID: gel, TemplateID: "slime_gel", Quantity: 3}},
			},
			Pieces: []string{"bronze_sword"},
		},
	}
	roll := &progression.ItemStats{PhysicalDefense: 3}
	call := model.HandInCall{
		Account:    kernel.NewAccountID(),
		Character:  kernel.NewCharacterID(),
		Quest:      "bounty",
		Completion: 2,
		Take:       []gamedata.Grant{{Item: "slime_gel", Quantity: 2}},
		Give: []model.Reward{
			{Template: "leather_cap", Quantity: 1, Stats: roll},
			{Template: "red_potion", Quantity: 3},
		},
		Pieces: []string{"bronze_sword", "bronze_knife"},
	}
	got, err := adapter.NewEquipment(f).HandIn(t.Context(), call)
	if err != nil {
		t.Fatal(err)
	}
	want := item.HandInRequest{
		Quest:      "bounty",
		Completion: 2,
		Take:       call.Take,
		Give: []item.Give{
			{TemplateID: "leather_cap", Quantity: 1, Stats: roll},
			{TemplateID: "red_potion", Quantity: 3},
		},
		Pieces: call.Pieces,
	}
	if len(f.handIns) != 1 || !reflect.DeepEqual(f.handIns[0], want) ||
		f.actors[0] != (item.Actor{Account: call.Account, Character: call.Character}) {
		t.Fatalf("sent %+v", f.handIns)
	}
	if inv := got.Items; got.Quest != "bounty" || got.Completion != 2 || inv.Revision != 9 || len(inv.Slots) != 2 ||
		inv.Slots[0].Item != nil ||
		inv.Slots[1].Item.ID != gel ||
		inv.Slots[1].Item.Quantity != 3 {
		t.Fatalf("got %+v", got)
	}
	if !slices.Equal(got.Pieces, []string{"bronze_sword"}) {
		t.Fatalf("the pieces new to the account: %v", got.Pieces)
	}
}

func TestGiveAddsOneItemUnderTheGiftsKey(t *testing.T) {
	f := &itemFake{result: item.Result{Revision: 4}}
	roll := &progression.ItemStats{PhysicalAttack: 2}
	c := model.GiftCall{
		Account:   kernel.NewAccountID(),
		Character: kernel.NewCharacterID(),
		Key:       uuidv7.New(),
		Template:  "wooden_sword",
		Stats:     roll,
	}
	got, err := adapter.NewEquipment(f).Give(t.Context(), c)
	if err != nil || got.Revision != 4 {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := item.AddRequest{
		Key:        c.Key.String(),
		TemplateID: "wooden_sword",
		Quantity:   1,
		Cause:      item.Cause{Type: item.CausePromotion, ID: c.Key},
		Stats:      roll,
	}
	if !reflect.DeepEqual(f.adds, []item.AddRequest{want}) ||
		f.actors[0] != (item.Actor{Account: c.Account, Character: c.Character}) {
		t.Fatalf("sent %+v", f.adds)
	}
}

// A charge goes to the item module under the call's key, for its cause and amount, and comes back as the gold taken and the balance left; the wallet's refusal arrives as itself, and a failure that is no rule as unavailable.
func TestDebitChargesUnderTheCallsKey(t *testing.T) {
	f := &itemFake{result: item.Result{Wallet: &item.Wallet{Balance: 700, Delta: -300}}}
	c := model.DebitCall{
		Account:   kernel.NewAccountID(),
		Character: kernel.NewCharacterID(),
		Key:       uuidv7.New(),
		Amount:    300,
		Cause:     "reset",
		CauseID:   uuidv7.New(),
	}
	got, err := adapter.NewEquipment(f).Debit(t.Context(), c)
	if err != nil || got != (model.Wallet{Balance: 700, Delta: -300}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := item.GoldRequest{Key: c.Key.String(), Amount: 300, Cause: item.GoldReset, CauseID: c.CauseID}
	if !reflect.DeepEqual(f.debits, []item.GoldRequest{want}) ||
		f.actors[0] != (item.Actor{Account: c.Account, Character: c.Character}) {
		t.Fatalf("sent %+v", f.debits)
	}
	if _, err := adapter.NewEquipment(&itemFake{err: kernel.ErrNotEnoughGold}).
		Debit(t.Context(), c); !errors.Is(err, kernel.ErrNotEnoughGold) ||
		errors.Is(err, transient.ErrUnavailable) {
		t.Fatalf("a short wallet arrived as %v", err)
	}
	if _, err := adapter.NewEquipment(&itemFake{err: errors.New("database restarting")}).
		Debit(t.Context(), c); !errors.Is(
		err,
		transient.ErrUnavailable,
	) {
		t.Fatalf("a failure arrived as %v; want it transient", err)
	}
}

// A join's question about a charge goes to the item module with the cause and key, and the answer comes back as the gold it moved; a charge not held is false, and a failure that is no rule is unavailable.
func TestChargedFindsACauseByItsKey(t *testing.T) {
	key, id := uuidv7.New(), kernel.NewCharacterID()
	f := &itemFake{result: item.Result{Wallet: &item.Wallet{Balance: 700, Delta: -300}}}
	got, found, err := adapter.NewEquipment(f).Charged(t.Context(), id, "reset", key)
	if err != nil || !found || got != (model.Wallet{Balance: 700, Delta: -300}) ||
		!reflect.DeepEqual(f.charges, [][2]any{{item.GoldReset, key}}) ||
		f.owners[0] != id {
		t.Fatalf("got %+v, %v, %v; asked %+v", got, found, err, f.charges)
	}
	if _, found, err := adapter.NewEquipment(&itemFake{}).Charged(t.Context(), id, "reset", key); err != nil || found {
		t.Fatalf("a charge not held: %v, %v", found, err)
	}
	if _, _, err := adapter.NewEquipment(&itemFake{err: errors.New("database restarting")}).
		Charged(t.Context(), id, "reset", key); !errors.Is(
		err,
		transient.ErrUnavailable,
	) {
		t.Fatalf("a failure arrived as %v; want it transient", err)
	}
}

func TestHandedInAsksEachCompletionAndReadsWhatChanged(t *testing.T) {
	gel := kernel.NewItemID()
	f := &itemFake{handedIn: func(asked []item.Completion) []item.HandedIn {
		return []item.HandedIn{
			{
				Quest:      asked[0].Quest,
				Completion: asked[0].Completion,
				Result: item.Result{
					Revision: 9,
					Changed: []item.Slot{
						{Tab: gamedata.Etc, Slot: 1, Item: &item.Item{ID: gel, TemplateID: "slime_gel", Quantity: 3}},
					},
					Pieces: []string{"bronze_sword"},
				},
			},
		}
	}}
	id := kernel.NewCharacterID()
	got, err := adapter.NewEquipment(f).
		HandedIn(t.Context(), id, []model.Completion{{Quest: "bounty", Completion: 2}, {Quest: "errand", Completion: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(
		f.lookups,
		[][]item.Completion{{{Quest: "bounty", Completion: 2}, {Quest: "errand", Completion: 1}}},
	) ||
		f.owners[0] != id {
		t.Fatalf("asked %+v of %v", f.lookups, f.owners)
	}
	want := []model.HandedIn{
		{
			Quest:      "bounty",
			Completion: 2,
			Items: model.Inventory{
				Revision: 9,
				Slots: []model.Slot{
					{Tab: gamedata.Etc, Slot: 1, Item: &model.SlotItem{ID: gel, Template: "slime_gel", Quantity: 3}},
				},
			},
			Pieces: []string{"bronze_sword"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestHandedInAsksInBatchesOfTheItemModulesLimit(t *testing.T) {
	f := &itemFake{handedIn: func(asked []item.Completion) []item.HandedIn {
		return []item.HandedIn{{Quest: asked[0].Quest, Completion: asked[0].Completion}}
	}}
	asked := make([]model.Completion, 33)
	for k := range asked {
		asked[k] = model.Completion{Quest: fmt.Sprintf("q%02d", k), Completion: 1}
	}
	got, err := adapter.NewEquipment(f).HandedIn(t.Context(), kernel.NewCharacterID(), asked)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.lookups) != 2 || len(f.lookups[0]) != 32 || len(f.lookups[1]) != 1 {
		t.Fatalf("asked %d times; want 32 completions, then 1", len(f.lookups))
	}
	if len(got) != 2 || got[0].Quest != "q00" || got[1].Quest != "q32" {
		t.Fatalf("got %+v; want each batch's answer, in order", got)
	}
}

func TestHandedInAsksNothingOfNoCompletions(t *testing.T) {
	f := &itemFake{}
	got, err := adapter.NewEquipment(f).HandedIn(t.Context(), kernel.NewCharacterID(), nil)
	if err != nil || len(got) != 0 || len(f.lookups) != 0 {
		t.Fatalf("got %+v, %v after %d calls", got, err, len(f.lookups))
	}
}

func TestWornReadsOnlyWhatIsWornWithARoll(t *testing.T) {
	roll := progression.ItemStats{PhysicalAttack: 17}
	f := &itemFake{inventory: item.Inventory{Revision: 12, Items: []item.Item{
		{TemplateID: "iron_sword", EquipSlot: "weapon", Stats: &roll},
		{TemplateID: "spare_sword", Stats: &roll},
		{TemplateID: "slime_gel", EquipSlot: "weapon"},
	}}}
	id := kernel.NewCharacterID()
	got, err := adapter.NewEquipment(f).Worn(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := (model.Worn{Revision: 12, Items: []model.WornItem{{Template: "iron_sword", Stats: roll}}}); !reflect.DeepEqual(
		got,
		want,
	) ||
		f.owners[0] != id {
		t.Fatalf("got %+v", got)
	}
}

func TestEquipmentFailuresKeepARuleAndOtherwiseAreTransient(t *testing.T) {
	rule := fmt.Errorf("%w: level 9", kernel.ErrLevelTooLow)
	ctx := t.Context()
	id := kernel.NewCharacterID()
	calls := map[string]func(e adapter.Equipment) error{
		"Equip":   func(e adapter.Equipment) error { _, err := e.Equip(ctx, model.EquipCall{}); return err },
		"Unequip": func(e adapter.Equipment) error { _, err := e.Unequip(ctx, model.UnequipCall{}); return err },
		"Enhance": func(e adapter.Equipment) error { _, err := e.Enhance(ctx, model.EnhanceCall{}); return err },
		"Use":     func(e adapter.Equipment) error { _, _, err := e.Use(ctx, model.UseCall{}); return err },
		"HandIn":  func(e adapter.Equipment) error { _, err := e.HandIn(ctx, model.HandInCall{}); return err },
		"Give":    func(e adapter.Equipment) error { _, err := e.Give(ctx, model.GiftCall{}); return err },
		"GrantFeatPieces": func(e adapter.Equipment) error {
			_, err := e.GrantFeatPieces(ctx, kernel.NewAccountID(), []model.FeatPiece{{Piece: "p", Feat: "f"}})
			return err
		},
		"HandedIn": func(e adapter.Equipment) error {
			_, err := e.HandedIn(ctx, id, []model.Completion{{Quest: "q"}})
			return err
		},
		"Worn": func(e adapter.Equipment) error { _, err := e.Worn(ctx, id); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(
				adapter.NewEquipment(&itemFake{err: rule}),
			); !errors.Is(err, rule) ||
				errors.Is(err, transient.ErrUnavailable) {
				t.Fatalf("a rule arrived as %v", err)
			}
			cause := errors.New("database restarting")
			err := call(adapter.NewEquipment(&itemFake{err: cause}))
			if !errors.Is(err, transient.ErrUnavailable) || !errors.Is(err, cause) || kernel.IsRule(err) {
				t.Fatalf("a failure arrived as %v; want it transient, with its cause", err)
			}
		})
	}
}

func TestLootRetriesAnythingButARule(t *testing.T) {
	l := adapter.NewLoot(nil)
	if l.Retryable(kernel.ErrEquipTabFull) || !l.Retryable(kernel.ErrInternal) || !l.Retryable(errors.New("down")) {
		t.Fatal("only a failure that is no rule is retried")
	}
}

func TestStarterAsksForTheCharacterOnJoin(t *testing.T) {
	f := &itemFake{}
	account, id := kernel.NewAccountID(), kernel.NewCharacterID()
	if err := adapter.NewStarter(f).GrantStarter(t.Context(), account, id); err != nil {
		t.Fatal(err)
	}
	if len(f.actors) != 1 || f.actors[0] != (item.Actor{Account: account, Character: id}) {
		t.Fatalf("actors %+v", f.actors)
	}
	cause := errors.New("down")
	if err := adapter.NewStarter(&itemFake{err: cause}).GrantStarter(t.Context(), account, id); !errors.Is(err, cause) {
		t.Fatalf("got %v", err)
	}
}

func last[T any](s []T) T { return s[len(s)-1] }

// sent is what an adapter hands the item module: the actor and the request.
type sent[Req any] struct {
	Actor item.Actor
	Req   Req
}

// callRenames are a call's fields where the item module takes them: the account and character as its actor, the others in the request under the names given, "" for the request itself.
func callRenames(fields map[string]string) map[string]string {
	out := map[string]string{"Account": "Actor.Account", "Character": "Actor.Character"}
	for from, to := range fields {
		out[from] = strings.TrimSuffix("Req."+to, ".")
	}
	return out
}

// Each call reaches the item module with every field, the account and character as its actor.
func TestEachItemCallKeepsItsFields(t *testing.T) {
	f := &itemFake{}
	e := adapter.NewEquipment(f)
	for name, diff := range map[string]func() []string{
		"Equip": func() []string {
			m := copytest.Match{Renames: callRenames(map[string]string{"Key": "Key", "Item": "ItemID", "EquipSlot": "EquipSlot", "Level": "Level", "Class": "Class", "Stats": "Stats"})}
			return copytest.Diff(m, func(c model.EquipCall) sent[item.EquipRequest] {
				_, _ = e.Equip(t.Context(), c)
				return sent[item.EquipRequest]{last(f.actors), last(f.equips)}
			})
		},
		"Unequip": func() []string {
			m := copytest.Match{Renames: callRenames(map[string]string{"Key": "Key", "EquipSlot": "EquipSlot", "ToSlot": "ToSlot"})}
			return copytest.Diff(m, func(c model.UnequipCall) sent[item.UnequipRequest] {
				_, _ = e.Unequip(t.Context(), c)
				return sent[item.UnequipRequest]{last(f.actors), last(f.unequips)}
			})
		},
		"Use": func() []string {
			m := copytest.Match{Renames: callRenames(map[string]string{"Key": "Key", "Item": "ItemID", "Template": "Template"})}
			return copytest.Diff(m, func(c model.UseCall) sent[item.UseRequest] {
				_, _, _ = e.Use(t.Context(), c)
				return sent[item.UseRequest]{last(f.actors), last(f.uses)}
			})
		},
		"HandIn": func() []string {
			m := copytest.Match{Renames: callRenames(map[string]string{"Quest": "Quest", "Completion": "Completion", "Take": "Take", "Give": "Give", "Give.Template": "Give.TemplateID", "Pieces": "Pieces", "Gold": "Gold"})}
			return copytest.Diff(m, func(c model.HandInCall) sent[item.HandInRequest] {
				_, _ = e.HandIn(t.Context(), c)
				return sent[item.HandInRequest]{last(f.actors), last(f.handIns)}
			})
		},
		"Give": func() []string {
			m := copytest.Match{
				Renames: callRenames(map[string]string{"Key": "Key", "Template": "TemplateID", "Stats": "Stats", "Promotes": "Promotes"}),
				Computed: map[string]string{
					"Req.Quantity":   "a gift is one item",
					"Req.Cause.Type": "a trainer's gift, always",
					"Req.Cause.ID":   "the gift's key, as TestGiveAddsOneItemUnderTheGiftsKey checks",
					"Req.Gold":       "a gift moves no gold",
					"Req.GoldCause":  "a gift moves no gold",
				},
			}
			return copytest.Diff(m, func(c model.GiftCall) sent[item.AddRequest] {
				_, _ = e.Give(t.Context(), c)
				return sent[item.AddRequest]{last(f.actors), last(f.adds)}
			})
		},
		"AddMany": func() []string {
			m := copytest.Match{
				Renames: callRenames(map[string]string{"Drops": "", "Drops.Template": "TemplateID"}),
				Computed: map[string]string{
					"Req.Cause.Type": "a drop's, always",
					"Req.Cause.ID":   "the drop's key, as TestLootAsksForAnOwnersDropsEachUnderItsOwnKey checks",
					"Req.Promotes":   "a drop promotes no one",
					"Req.Gold":       "a gold line's, which TestLootCreditsAGoldLine checks",
					"Req.GoldCause":  "a gold line's, which TestLootCreditsAGoldLine checks",
				},
			}
			return copytest.Diff(m, func(c model.GrantCall) sent[[]item.AddRequest] {
				_, _ = adapter.NewLoot(f).AddMany(t.Context(), c)
				return sent[[]item.AddRequest]{last(f.actors), last(f.batches)}
			})
		},
		"HandedIn": func() []string {
			type asked struct {
				Owner kernel.CharacterID
				Asked []model.Completion
			}
			return copytest.Diff(copytest.Match{}, func(a asked) any {
				_, _ = e.HandedIn(t.Context(), a.Owner, a.Asked)
				return struct {
					Owner kernel.CharacterID
					Asked []item.Completion
				}{last(f.owners), last(f.lookups)}
			})
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// slotsMatch is a match with each item result's changed slots at from as the world's at to: each item under its template, where it sits named by its slot.
func slotsMatch(m copytest.Match, from, to string) copytest.Match {
	if m.Renames == nil {
		m.Renames, m.Skip = map[string]string{}, map[string]string{}
	}
	m.Renames[from+".Changed"] = to + ".Slots"
	m.Renames[from+".Changed.Item.TemplateID"] = to + ".Slots.Item.Template"
	m.Renames[from+".Revision"] = to + ".Revision"
	m.Skip[from+".Changed.Item.Tab"] = "the slot names the item's tab"
	m.Skip[from+".Changed.Item.Slot"] = "the slot names it"
	m.Skip[from+".Changed.Item.EquipSlot"] = "an item in a tab is worn nowhere"
	m.Skip[from+".Changed.Item.Owner"] = "the owner is the character the world asked for"
	return m
}

// unworn is m with a result's equip slots and worn items skipped, for a call that changes neither.
func unworn(m copytest.Match, from string) copytest.Match {
	m.Skip[from+".Equipment"] = "only an equip, an unequip or a starter grant changes an equip slot"
	m.Skip[from+".Worn"] = "only an equip or an unequip lists what is worn"
	return unlooked(m, from)
}

// unlooked is m with a result's wardrobe pieces and look skipped, for a call that changes neither.
func unlooked(m copytest.Match, from string) copytest.Match {
	m.Skip[from+".Piece"] = "only an add to the wardrobe makes a piece, which the world never asks for"
	m.Skip[from+".Pieces"] = "only a hand-in gives pieces"
	m.Skip[from+".Look"] = "only a look or a trainer's gift changes the look"
	m.Skip[from+".Wallet"] = "only a credit, a debit or a gold line moves gold; the outcome carries a gold line's"
	m.Skip[from+".Sold"] = "only a market buy tells a seller, which TestTheMarketsCallsReachTheItemModuleAndBack reads"
	m.Skip[from+".Enhanced"] = "only a forge try has an outcome, which the forge's own answer carries"
	return m
}

// result is an item result under a name, so a match can name its root.
type result struct{ R item.Result }

// Each answer of the item module reaches the world with every field: each changed slot's item with its roll, and after an equip or unequip what is worn.
func TestEachItemAnswerKeepsItsFields(t *testing.T) {
	f := &itemFake{}
	e := adapter.NewEquipment(f)
	inventory := unworn(slotsMatch(copytest.Match{}, "R", ""), "R")
	equipped := unlooked(slotsMatch(copytest.Match{}, "R", ""), "R")
	equipped.Renames["R.Revision"] = "Worn.Revision"
	equipped.Renames["R.Equipment"] = "Equipment"
	equipped.Renames["R.Equipment.Item.TemplateID"] = "Equipment.Item.Template"
	equipped.Renames["R.Worn"] = "Worn.Items"
	equipped.Renames["R.Worn.TemplateID"] = "Worn.Items.Template"
	equipped.Skip["R.Equipment.Item.Owner"] = "the owner is the character the world asked for"
	equipped.Skip["R.Worn.Owner"] = "the owner is the character the world asked for"
	for _, field := range []string{"Tab", "Slot", "EquipSlot"} {
		equipped.Skip["R.Equipment.Item."+field] = "a worn item is in no tab, and its equip slot names where it is worn"
	}
	for _, field := range []string{"ID", "Tab", "Slot", "Quantity", "EquipSlot"} {
		equipped.Skip["R.Worn."+field] = "the stats count what is worn by its template and roll"
	}
	for name, diff := range map[string]func() []string{
		"Equip": func() []string {
			return copytest.Diff(equipped, func(r result) model.Equipped {
				f.result = r.R
				out, _ := e.Equip(t.Context(), model.EquipCall{})
				return out
			})
		},
		"Unequip": func() []string {
			return copytest.Diff(equipped, func(r result) model.Equipped {
				f.result = r.R
				out, _ := e.Unequip(t.Context(), model.UnequipCall{})
				return out
			})
		},
		"Use": func() []string {
			return copytest.Diff(inventory, func(r result) model.Inventory {
				f.result = r.R
				out, _, _ := e.Use(t.Context(), model.UseCall{})
				return out
			})
		},
		"HandIn": func() []string {
			handed := unworn(slotsMatch(copytest.Match{}, "R", "Items"), "R")
			delete(handed.Skip, "R.Pieces")
			delete(handed.Skip, "R.Wallet")
			handed.Renames["R.Pieces"] = "Pieces"
			handed.Renames["R.Wallet"], handed.Renames["R.Wallet.Balance"], handed.Renames["R.Wallet.Delta"] = "Wallet", "Wallet.Balance", "Wallet.Delta"
			handed.Computed = map[string]string{"Quest": "the call's", "Completion": "the call's"}
			return copytest.Diff(handed, func(r result) model.HandedIn {
				f.result = r.R
				out, _ := e.HandIn(t.Context(), model.HandInCall{})
				return out
			})
		},
		"Give": func() []string {
			gift := unworn(slotsMatch(copytest.Match{}, "R", ""), "R")
			delete(gift.Skip, "R.Look")
			gift.Renames["R.Look"] = "Look"
			return copytest.Diff(gift, func(r result) model.Gift {
				f.result = r.R
				out, _ := e.Give(t.Context(), model.GiftCall{})
				return out
			})
		},
		"SetLook": func() []string {
			return copytest.Diff(copytest.Match{}, func(look item.Look) model.Look {
				f.result = item.Result{Look: &look}
				out, _ := e.SetLook(t.Context(), model.LookCall{})
				return out
			})
		},
		"Look": func() []string {
			return copytest.Diff(copytest.Match{}, func(look item.Look) model.Look {
				f.look = look
				out, _ := e.Look(t.Context(), kernel.CharacterID{})
				return out
			})
		},
		"HandedIn": func() []string {
			m := unworn(slotsMatch(copytest.Match{}, "Result", "Items"), "Result")
			delete(m.Skip, "Result.Pieces")
			delete(m.Skip, "Result.Wallet")
			m.Renames["Result.Pieces"] = "Pieces"
			m.Renames["Result.Wallet"], m.Renames["Result.Wallet.Balance"], m.Renames["Result.Wallet.Delta"] = "Wallet", "Wallet.Balance", "Wallet.Delta"
			return copytest.Diff(m, func(handed []item.HandedIn) []model.HandedIn {
				f.handedIn = func([]item.Completion) []item.HandedIn { return handed }
				out, _ := e.HandedIn(t.Context(), kernel.CharacterID{}, []model.Completion{{}})
				return out
			})
		},
		"Worn": func() []string {
			m := copytest.Match{Renames: map[string]string{"Items.TemplateID": "Items.Template"}, Skip: map[string]string{"Gold": "what is worn is counted by its stats; gold isn't an item", "GoldRevision": "as Gold"}}
			m.Skip["Items.Owner"] = "the owner is the character the world asked for"
			for _, field := range []string{"ID", "Tab", "Slot", "Quantity", "EquipSlot"} {
				m.Skip["Items."+field] = "the stats count what is worn by its template and roll"
			}
			return copytest.Diff(m, func(inv item.Inventory) model.Worn {
				f.inventory = inv
				out, _ := e.Worn(t.Context(), kernel.CharacterID{})
				return out
			})
		},
		"AddMany": func() []string {
			type batch struct {
				Changed  []item.Slot
				Revision uint64
				Replayed result // a replayed drop's stored reply
			}
			m := slotsMatch(copytest.Match{}, "Replayed.R", "Outcomes.Replayed")
			m = unworn(m, "Replayed.R")
			m.Renames["Changed"] = "Added.Slots"
			m.Renames["Changed.Item.TemplateID"] = "Added.Slots.Item.Template"
			m.Renames["Revision"] = "Added.Revision"
			m.Skip["Changed.Item.Tab"] = "the slot names the item's tab"
			m.Skip["Changed.Item.Slot"] = "the slot names it"
			m.Skip["Changed.Item.EquipSlot"] = "an item in a tab is worn nowhere"
			m.Skip["Changed.Item.Owner"] = "the owner is the character the world asked for"
			m.Computed = map[string]string{"Outcomes.Reason": "a refused drop's rule, which TestLootReadsEachDropsAnswer reads", "Outcomes.Wallet": "a gold line's, which TestLootCreditsAGoldLine checks"}
			m.Enums = map[reflect.Type]any{reflect.TypeFor[model.GrantKind](): model.GrantReplayed}
			return copytest.Diff(m, func(b batch) model.Granted {
				f.batch = item.Batch{Outcomes: []item.Outcome{{Replayed: true, Result: b.Replayed.R}}, Changed: b.Changed, Revision: b.Revision}
				out, _ := adapter.NewLoot(f).AddMany(t.Context(), model.GrantCall{})
				return out
			})
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The marketplace's calls go to the item module as the actor, and what comes back is the slots, the gold and, for a buy, what the seller is told; a browse and a seller's own list keep every field, the roll too.
func TestTheMarketsCallsReachTheItemModuleAndBack(t *testing.T) {
	roll := &progression.ItemStats{PhysicalAttack: 12}
	listing := uuidv7.New()
	seller := kernel.NewCharacterID()
	soon := time.Now().Add(time.Hour)
	f := &itemFake{
		result: item.Result{
			Revision: 5,
			Changed:  []item.Slot{{Tab: "equip", Slot: 1}},
			Wallet:   &item.Wallet{Balance: 400, Delta: -100},
			Sold: &item.Sold{
				Seller:   seller,
				Listing:  listing,
				Template: "iron_sword",
				Quantity: 1,
				Price:    100,
				Fee:      5,
				Balance:  95,
			},
		},
		listings: []item.Listing{
			{
				ID:       listing,
				Seller:   seller,
				Template: "iron_sword",
				Quantity: 1,
				Price:    100,
				Stats:    roll,
				State:    "open",
				ListedAt: soon,
				Expires:  soon,
				Fee:      0,
			},
		},
		waiting: []item.Item{{ID: kernel.NewItemID(), TemplateID: "slime_gel", Quantity: 3}},
	}
	e := adapter.NewEquipment(f)
	c := model.ShopCall{
		Account:   kernel.NewAccountID(),
		Character: kernel.NewCharacterID(),
		Key:       "k-1",
		Item:      kernel.NewItemID(),
		Quantity:  2,
		Price:     90,
		Listing:   listing,
	}
	for name, call := range map[string]func(context.Context, model.ShopCall) (model.ShopResult, error){"list": e.List, "unlist": e.Unlist, "buy": e.MarketBuy, "collect": e.Collect} {
		got, err := call(t.Context(), c)
		if err != nil || got.Items.Revision != 5 || got.Wallet == nil ||
			*got.Wallet != (model.Wallet{Balance: 400, Delta: -100}) ||
			got.Sold == nil ||
			*got.Sold != (model.SoldNotice{Seller: seller, Template: "iron_sword", Quantity: 1, Price: 100, Fee: 5, Balance: 95}) {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
	}
	if f.lists[0] != (item.ListRequest{Key: "k-1", ItemID: c.Item, Quantity: 2, Price: 90}) ||
		f.unlists[0] != (item.UnlistRequest{Key: "k-1", Listing: listing}) ||
		f.marketBuys[0] != (item.MarketBuyRequest{Key: "k-1", Listing: listing}) ||
		f.collects[0] != (item.CollectRequest{Key: "k-1"}) {
		t.Fatalf("sent %+v %+v %+v %+v", f.lists, f.unlists, f.marketBuys, f.collects)
	}
	found, err := e.Search(
		t.Context(),
		model.MarketSearch{Kinds: []string{"weapon"}, Name: "sword", MinLevel: 3, Sort: "price", Page: 2},
	)
	if err != nil || len(found) != 1 || found[0].Stats == roll || *found[0].Stats != *roll || found[0].Price != 100 ||
		f.searches[0].Name != "sword" ||
		f.searches[0].Page != 2 ||
		f.searches[0].Kinds[0] != "weapon" {
		t.Fatalf("search %+v (sent %+v), %v", found, f.searches, err)
	}
	mine, err := e.Mine(t.Context(), c.Character)
	if err != nil || len(mine.Listings) != 1 || len(mine.Waiting) != 1 || mine.Waiting[0].Template != "slime_gel" ||
		mine.Waiting[0].Quantity != 3 {
		t.Fatalf("mine %+v, %v", mine, err)
	}
	f.err = kernel.ErrListingGone
	if _, err := e.MarketBuy(t.Context(), c); !errors.Is(err, kernel.ErrListingGone) {
		t.Fatalf("a refusal: %v", err)
	}
}

// A swap refused for one side's room or gold keeps the side it names, and stays a rule: the world resends a swap whose answer is unknown (transient), so a refusal turned into one would go again for ever with both sides locked.
func TestASwapRefusedForASideKeepsItsSideAndStaysARule(t *testing.T) {
	who := kernel.NewCharacterID()
	for name, rule := range map[string]error{"a full tab": kernel.ErrEquipTabFull, "too little gold": kernel.ErrNotEnoughGold} {
		f := &itemFake{
			err: &kernel.Lacks{Character: who, Err: fmt.Errorf("%w: %w", rule, errors.New("the model's cause"))},
		}
		_, err := adapter.NewEquipment(f).Swap(context.Background(), model.TradeCall{Key: "k"})
		if errors.Is(err, transient.ErrUnavailable) {
			t.Fatalf("%s: the refusal became unavailable, which the world sends again: %v", name, err)
		}
		lack, ok := errors.AsType[*kernel.Lacks](err)
		if !ok || lack.Character != who || !errors.Is(err, rule) {
			t.Fatalf("%s: %v; want the refusal for %v, still %v", name, err, who, rule)
		}
	}
}
