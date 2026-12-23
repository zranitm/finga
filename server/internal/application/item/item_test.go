package item

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/uuidv7"
)

var (
	actor = Actor{Account: kernel.NewAccountID(), Character: kernel.NewCharacterID()}
	key   = "k-" + uuidv7.NewString()
)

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

// A bad key, cause or batch size is refused before the module touches its store, which these tests leave out: reaching it would panic.
func TestAMalformedRequestNeverReachesTheModule(t *testing.T) {
	m := newModule(nil, nil, nil, nil, unheard{})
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
}

// A batch of drops none of which is well formed is answered drop by drop, each refused alone, with no store reached.
func TestAddManyRefusesEachMalformedDropAlone(t *testing.T) {
	m := newModule(nil, nil, nil, nil, unheard{})
	b, err := m.AddMany(
		t.Context(),
		actor,
		[]AddRequest{
			{Key: "bad", TemplateID: "slime_gel", Quantity: 1, Cause: Cause{Type: CauseDrop}},
			{},
			{Key: key, TemplateID: "slime_gel", Quantity: 1},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []error{kernel.ErrBadIdempotencyKey, kernel.ErrBadIdempotencyKey, kernel.ErrBadCause}
	for i, w := range want {
		if !errors.Is(b.Outcomes[i].Err, w) {
			t.Fatalf("drop %d refused by %v, want %v", i, b.Outcomes[i].Err, w)
		}
	}
}

// told is a push the module made, and where.
type told struct {
	To       kernel.Address
	Delivery Delivery
}

// heardPushes keeps what the module pushed.
type heardPushes struct{ got []told }

func (h *heardPushes) Push(to kernel.Address, d Delivery) bool {
	h.got = append(h.got, told{to, d})
	return true
}

// A command's changes are pushed to its character: the slots, once, when it changed any; one that changed nothing tells no one.
func TestAChangeIsPushedToItsCharacter(t *testing.T) {
	heard := &heardPushes{}
	m := newModule(nil, nil, nil, nil, heard)
	m.changed(actor, Result{Revision: 7, Changed: []model.Slot{{Tab: "gear", Slot: 2}}})
	want := []told{{
		kernel.ToCharacter(actor.Character),
		InventoryChanged{Changed: []Slot{{Tab: "gear", Slot: 2}}, Revision: 7},
	}}
	if !reflect.DeepEqual(heard.got, want) {
		t.Fatalf("pushed %+v, want %+v", heard.got, want)
	}
	m.changed(actor, Result{Revision: 8})
	if len(heard.got) != 1 {
		t.Fatalf("a change of no slot pushed %+v", heard.got[1:])
	}
}

// upkeepStore is a store that answers each upkeep call with err.
type upkeepStore struct {
	Store
	err error
}

func (s upkeepStore) PruneKeys(context.Context, time.Time, int) (int64, error) { return 0, s.err }

// Each upkeep call reaches the store and answers what it answered.
func TestUpkeepCallsReachTheStore(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("the store failed")
	m := newModule(upkeepStore{err: boom}, nil, nil, nil, unheard{})
	now := time.Now()
	for name, call := range map[string]func() error{
		"PruneKeys": func() error { _, err := m.PruneKeys(ctx, now, 1); return err },
	} {
		if err := call(); !errors.Is(err, boom) {
			t.Errorf("%s answered %v, want the store's error", name, err)
		}
	}
}

// A shop or market command tells its character the slots it changed, then the gold, under the cause; a command that failed tells no one, and one that moved no gold tells no gold.
func TestAShopCommandTellsTheSlotsThenTheGoldUnderItsCause(t *testing.T) {
	res := Result{
		Revision: 9,
		Changed:  []model.Slot{{Tab: "use", Slot: 0}},
		Wallet:   &model.Wallet{Balance: 410, Delta: -90, Revision: 41},
	}
	for cause, want := range map[string]string{causeShop: "shop", causeMarket: "market"} {
		heard := &heardPushes{}
		m := newModule(nil, nil, nil, nil, heard)
		if got, err := m.settled(actor, res, nil, cause); err != nil || got.Revision != 9 {
			t.Fatalf("settled %+v, %v", got, err)
		}
		to := kernel.ToCharacter(actor.Character)
		wantPushes := []told{
			{to, InventoryChanged{Changed: []Slot{{Tab: "use", Slot: 0}}, Revision: 9}},
			{to, WalletChanged{Balance: 410, Delta: -90, Cause: want, Revision: 41}},
		}
		if !reflect.DeepEqual(heard.got, wantPushes) {
			t.Fatalf("%s: pushed %+v, want %+v", cause, heard.got, wantPushes)
		}
	}
	heard := &heardPushes{}
	m := newModule(nil, nil, nil, nil, heard)
	refused := errors.New("refused")
	if _, err := m.settled(actor, res, refused, causeShop); !errors.Is(err, refused) || len(heard.got) != 0 {
		t.Fatalf("a failed command: %v, pushed %+v", err, heard.got)
	}
	res.Wallet = nil
	_, _ = m.settled(actor, res, nil, causeShop)
	if len(heard.got) != 1 {
		t.Fatalf("a command that moved no gold pushed %+v", heard.got)
	}
}

// A sale tells the seller their gold, as their wallet stands, and then the notice; a result with no notice, as a replayed buy's, tells no one.
func TestASaleTellsTheSellerTheGoldAndTheNoticeOnce(t *testing.T) {
	seller := kernel.NewCharacterID()
	heard := &heardPushes{}
	m := newModule(nil, nil, nil, nil, heard)
	m.sold(Result{})
	if len(heard.got) != 0 {
		t.Fatalf("a result with no sale pushed %+v", heard.got)
	}
	m.sold(Result{Sold: &model.SoldNotice{
		Seller: seller, Template: "iron_sword", Quantity: 1, Price: 400, Fee: 20, Balance: 1380, Revision: 63,
	}})
	to := kernel.ToCharacter(seller)
	want := []told{
		{to, WalletChanged{Balance: 1380, Delta: 380, Cause: causeMarket, Revision: 63}},
		{to, MarketSold{Template: "iron_sword", Quantity: 1, Price: 400, Fee: 20, Balance: 1380}},
	}
	if !reflect.DeepEqual(heard.got, want) {
		t.Fatalf("pushed %+v, want %+v", heard.got, want)
	}
}
