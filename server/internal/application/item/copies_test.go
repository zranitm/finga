package item

import (
	model "finga/internal/model/item"
	"finga/internal/shared/kernel"
	"finga/pkg/copytest"
	"finga/pkg/uuidv7"
	"maps"
	"reflect"
	"testing"
)

// owners skips each item's owner below the result at prefix: callers asked as that owner, so it doesn't come back.
func owners(prefix string) map[string]string {
	const why = "the owner is the actor or character asked for"
	return map[string]string{prefix + "Changed.Item.Owner": why, prefix + "Equipment.Item.Owner": why, prefix + "Worn.Owner": why}
}

// causes fill each request's cause with a valid one; causeTypes' own test maps the rest.
var causes = map[reflect.Type]any{reflect.TypeFor[CauseType](): CauseDrop, reflect.TypeFor[model.CauseType](): model.CauseDrop}

type (
	// asked is a request as callers send it, and sent as it reaches the module.
	asked[Req any] struct {
		Actor Actor
		Req   Req
	}
	sent[In any] struct {
		Actor model.Actor
		In    In
	}
	// searchAsked is a browse as callers send it, and searchSent as it reaches the module.
	searchAsked struct{ Req SearchRequest }
	searchSent  struct{ In model.Search }
	// handedInAsked is HandedIn's question as callers ask it, and handedInSent as it reaches the module.
	handedInAsked struct {
		Owner kernel.CharacterID
		Asked []Completion
	}
	handedInSent struct {
		Owner kernel.CharacterID
		Asked []QuestCompletion
	}
)

// Each conversion between the facade and the module carries every field, so one added on both sides and missed in between shows.
func TestEveryConversionKeepsEveryField(t *testing.T) {
	ctx := t.Context()
	f := &fakeCases{}
	m := newModule(t, f)
	results := map[string]func() (Result, error){
		"Add":           func() (Result, error) { return m.Add(ctx, actor, AddRequest{Key: key, Cause: Cause{Type: CauseDrop}}) },
		"Move":          func() (Result, error) { return m.Move(ctx, actor, MoveRequest{Key: key}) },
		"Discard":       func() (Result, error) { return m.Discard(ctx, actor, DiscardRequest{Key: key}) },
		"DiscardMany":   func() (Result, error) { return m.DiscardMany(ctx, actor, DiscardManyRequest{Key: key}) },
		"Use":           func() (Result, error) { res, _, err := m.Use(ctx, actor, UseRequest{Key: key}); return res, err },
		"GrantStarter":  func() (Result, error) { return m.GrantStarter(ctx, actor) },
		"Equip":         func() (Result, error) { return m.Equip(ctx, actor, EquipRequest{Key: key}) },
		"Unequip":       func() (Result, error) { return m.Unequip(ctx, actor, UnequipRequest{Key: key}) },
		"HandIn":        func() (Result, error) { return m.HandIn(ctx, actor, HandInRequest{}) },
		"AddToWardrobe": func() (Result, error) { return m.AddToWardrobe(ctx, actor, WardrobeRequest{Key: key}) },
		"SetLook":       func() (Result, error) { return m.SetLook(ctx, actor, LookRequest{Key: key}) },
		"Debit":         func() (Result, error) { return m.Debit(ctx, actor, GoldRequest{Key: key}) },
		"Enhance":       func() (Result, error) { return m.Enhance(ctx, actor, EnhanceRequest{Key: key}) },
		"ShopBuy":       func() (Result, error) { return m.ShopBuy(ctx, actor, ShopBuyRequest{Key: key}) },
		"ShopSell":      func() (Result, error) { return m.ShopSell(ctx, actor, ShopSellRequest{Key: key}) },
		"BuyBack":       func() (Result, error) { return m.BuyBack(ctx, actor, BuyBackRequest{Key: key}) },
		"MarketList":    func() (Result, error) { return m.MarketList(ctx, actor, ListRequest{Key: key}) },
		"MarketUnlist":  func() (Result, error) { return m.MarketUnlist(ctx, actor, UnlistRequest{Key: key}) },
		"MarketBuy":     func() (Result, error) { return m.MarketBuy(ctx, actor, MarketBuyRequest{Key: key}) },
		"MarketCollect": func() (Result, error) { return m.MarketCollect(ctx, actor, CollectRequest{Key: key}) },
	}
	for name, call := range results {
		got := copytest.Diff(copytest.Match{Skip: owners("")}, func(res Changes) Result {
			f.result = res
			out, err := call()
			if err != nil {
				t.Fatal(err)
			}
			return out
		})
		if len(got) > 0 {
			t.Errorf("%s's result: %v", name, got)
		}
	}

	const keyCheck = "a valid key stands in for the fill, as checkKey refuses others; each call checks it reached the module as sent"
	keys := map[string]string{"Req.Key": keyCheck}
	for name, diff := range map[string]func() []string{
		"Inventory": func() []string {
			return copytest.Diff(copytest.Match{Skip: map[string]string{"Items.Owner": "the owner is the character asked for"}}, func(inv model.Inventory) Inventory {
				f.inventory = inv
				out, err := m.Inventory(ctx, actor.Character)
				if err != nil || f.owner != actor.Character {
					t.Fatalf("asked for %v's inventory, err %v", f.owner, err)
				}
				return out
			})
		},
		"Add's request": func() []string {
			match := copytest.Match{
				Renames:  map[string]string{"Req": "In"},
				Skip:     keys,
				Computed: map[string]string{"In.Key": keyCheck, "In.Cause.Quest": "only a hand-in's cause names a quest, which no Add sends"},
				Enums:    causes,
			}
			return copytest.Diff(match, func(a asked[AddRequest]) sent[AddInput] {
				a.Req.Key = key
				if _, err := m.Add(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				in := f.in.(AddInput)
				if in.Key != key {
					t.Errorf("Add sent key %q, not %q", in.Key, key)
				}
				return sent[AddInput]{f.actor, in}
			})
		},
		"AddMany's drops": func() []string {
			match := copytest.Match{
				Renames:  map[string]string{"Req": "In"},
				Skip:     keys,
				Computed: map[string]string{"In.Key": keyCheck, "In.Cause.Quest": "only a hand-in's cause names a quest, which no drop sends"},
				Enums:    causes,
			}
			return copytest.Diff(match, func(a asked[[]AddRequest]) sent[[]AddInput] {
				want := make([]string, len(a.Req))
				for i := range a.Req {
					want[i] = "k-" + uuidv7.NewString()
					a.Req[i].Key = want[i]
				}
				if _, err := m.AddMany(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				for i, in := range f.drops {
					if in.Key != want[i] {
						t.Errorf("drop %d sent key %q, not %q", i, in.Key, want[i])
					}
				}
				return sent[[]AddInput]{f.actor, f.drops}
			})
		},
		"AddMany's batch": func() []string {
			skip := owners("Outcomes.Result.")
			maps.Copy(skip, map[string]string{"Changed.Item.Owner": "the owner is the actor asked for"})
			return copytest.Diff(copytest.Match{Skip: skip}, func(b DropBatch) Batch { // each outcome's error left nil; TestAddManyAnswersEachDrop maps the errors
				f.batch = b
				drops := make([]AddRequest, len(b.Outcomes))
				for i := range drops {
					drops[i] = AddRequest{Key: "k-" + uuidv7.NewString(), Cause: Cause{Type: CauseDrop}}
				}
				out, err := m.AddMany(ctx, actor, drops)
				if err != nil {
					t.Fatal(err)
				}
				return out
			})
		},
		"Charged's answer": func() []string {
			return copytest.Diff(copytest.Match{}, func(w model.Wallet) Wallet {
				f.wallet, f.found = w, true
				out, found, err := m.Charged(ctx, actor.Character, GoldReset, uuidv7.New())
				if err != nil || !found || f.owner != actor.Character {
					t.Fatalf("asked after %v's charge: %v, found %v", f.owner, err, found)
				}
				return out
			})
		},
		"Debit's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[GoldRequest]) sent[GoldInput] {
				a.Req.Key = key
				if _, err := m.Debit(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[GoldInput]{f.actor, f.in.(GoldInput)}
			})
		},
		"Enhance's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[EnhanceRequest]) sent[EnhanceInput] {
				a.Req.Key = key
				if _, err := m.Enhance(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[EnhanceInput]{f.actor, f.in.(EnhanceInput)}
			})
		},
		"ShopBuy's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[ShopBuyRequest]) sent[ShopBuyInput] {
				a.Req.Key = key
				if _, err := m.ShopBuy(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[ShopBuyInput]{f.actor, f.in.(ShopBuyInput)}
			})
		},
		"ShopSell's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[ShopSellRequest]) sent[ShopSellInput] {
				a.Req.Key = key
				if _, err := m.ShopSell(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[ShopSellInput]{f.actor, f.in.(ShopSellInput)}
			})
		},
		"BuyBack's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[BuyBackRequest]) sent[BuyBackInput] {
				a.Req.Key = key
				if _, err := m.BuyBack(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[BuyBackInput]{f.actor, f.in.(BuyBackInput)}
			})
		},
		"Sales' sales": func() []string {
			return copytest.Diff(copytest.Match{Skip: map[string]string{"Key": "the sell call's key stays in the module", "Owner": "the owner is the character asked for", "Item": "the item sold is destroyed, and stays in the module", "SoldAt": "the module orders by it"}}, func(found []model.ShopSale) []Sale {
				f.sales = found
				out, err := m.Sales(ctx, actor.Character)
				if err != nil || f.owner != actor.Character {
					t.Fatalf("asked for %v's sales, err %v", f.owner, err)
				}
				return out
			})
		},
		"MarketList's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[ListRequest]) sent[ListInput] {
				a.Req.Key = key
				if _, err := m.MarketList(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[ListInput]{f.actor, f.in.(ListInput)}
			})
		},
		"MarketUnlist's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[UnlistRequest]) sent[UnlistInput] {
				a.Req.Key = key
				if _, err := m.MarketUnlist(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[UnlistInput]{f.actor, f.in.(UnlistInput)}
			})
		},
		"MarketBuy's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[MarketBuyRequest]) sent[MarketBuyInput] {
				a.Req.Key = key
				if _, err := m.MarketBuy(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[MarketBuyInput]{f.actor, f.in.(MarketBuyInput)}
			})
		},
		"MarketCollect's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[CollectRequest]) sent[CollectInput] {
				a.Req.Key = key
				if _, err := m.MarketCollect(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[CollectInput]{f.actor, f.in.(CollectInput)}
			})
		},
		"MarketWaiting's items": func() []string {
			return copytest.Diff(copytest.Match{Skip: map[string]string{"Owner": "the owner is the character asked for"}}, func(found []model.Item) []Item {
				f.inventory = model.Inventory{Items: found}
				out, err := m.MarketWaiting(ctx, actor.Character)
				if err != nil || f.owner != actor.Character {
					t.Fatalf("asked for %v's collect, err %v", f.owner, err)
				}
				return out
			})
		},
		"MarketSearch's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Computed: map[string]string{
				"In.Kinds": "a kind is a string on the facade and a Kind in the module", "In.Sort": "a sort is a string on the facade and a SortBy in the module",
				"In.PageSize": "the module sets the page's size from the market's rules", "In.Requester": "no browse names a requester yet",
			}}
			return copytest.Diff(match, func(a searchAsked) searchSent {
				if _, err := m.MarketSearch(ctx, a.Req); err != nil {
					t.Fatal(err)
				}
				return searchSent{f.in.(model.Search)}
			})
		},
		"MarketSearch's listings": func() []string {
			skip := map[string]string{"Item": "the item is destroyed or moved with the listing, and stays in the module", "Kind": "what a browse filters on stays in the module", "Level": "as Kind", "Stars": "as Kind", "Class": "as Kind", "Name": "as Kind", "Buyer": "a seller hears of a sale by its notice"}
			return copytest.Diff(copytest.Match{Skip: skip}, func(found []model.Listing) []Listing {
				f.listings = found
				out, err := m.MarketSearch(ctx, SearchRequest{})
				if err != nil {
					t.Fatal(err)
				}
				return out
			})
		},
		"AddToWardrobe's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[WardrobeRequest]) sent[WardrobeInput] {
				a.Req.Key = key
				if _, err := m.AddToWardrobe(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[WardrobeInput]{f.actor, f.in.(WardrobeInput)}
			})
		},
		"SetLook's request": func() []string {
			match := copytest.Match{Renames: map[string]string{"Req": "In"}, Skip: keys, Computed: map[string]string{"In.Key": keyCheck}}
			return copytest.Diff(match, func(a asked[LookRequest]) sent[LookInput] {
				a.Req.Key = key
				if _, err := m.SetLook(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[LookInput]{f.actor, f.in.(LookInput)}
			})
		},
		"Wardrobe's pieces": func() []string {
			return copytest.Diff(copytest.Match{}, func(found []model.Piece) []Piece {
				f.pieces = found
				out, err := m.Wardrobe(ctx, actor.Account)
				if err != nil || f.account != actor.Account {
					t.Fatalf("asked for %v's wardrobe, err %v", f.account, err)
				}
				return out
			})
		},
		"Look's look": func() []string {
			return copytest.Diff(copytest.Match{}, func(look model.Look) Look {
				f.look = look
				out, err := m.Look(ctx, actor.Character)
				if err != nil || f.owner != actor.Character {
					t.Fatalf("asked for %v's look, err %v", f.owner, err)
				}
				return out
			})
		},
		"HandIn's request": func() []string {
			return copytest.Diff(copytest.Match{Renames: map[string]string{"Req": "In"}}, func(a asked[HandInRequest]) sent[HandInInput] {
				if _, err := m.HandIn(ctx, a.Actor, a.Req); err != nil {
					t.Fatal(err)
				}
				return sent[HandInInput]{f.actor, f.in.(HandInInput)}
			})
		},
		"HandedIn's completions": func() []string {
			return copytest.Diff(copytest.Match{}, func(a handedInAsked) handedInSent {
				if _, err := m.HandedIn(ctx, a.Owner, a.Asked); err != nil {
					t.Fatal(err)
				}
				return handedInSent{f.owner, f.asked}
			})
		},
		"HandedIn's answers": func() []string {
			skip := owners("Result.")
			maps.Copy(skip, map[string]string{
				"ID":          "the hand-in's cause ID stays in the module",
				"Fingerprint": "the lines a hand-in was made with, which only the module compares",
			})
			return copytest.Diff(copytest.Match{Skip: skip}, func(found []HandIn) []HandedIn {
				f.handedIn = found
				out, err := m.HandedIn(ctx, actor.Character, nil)
				if err != nil {
					t.Fatal(err)
				}
				return out
			})
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}
