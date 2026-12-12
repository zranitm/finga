package e2e_test

import (
	"context"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/shared/gamedata"
	"finga/pkg/uuidv7"
	"finga/pkg/wsconn"
	"finga/test/e2etest"
)

// economy.md section 4: two players side by side trade an item and gold, judged by the world's answers: the invite, the open window, both offers, the locks and the confirms reach both; the offered item is held while the trade is open; the swap moves exactly what both saw, each hears its slots and gold and that the trade ended done, and a message to the finished trade is refused.
func TestTwoPlayersTradeAnItemForGold(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	annToken, ann := s.CreateCharacter(t, "trade_ann", "TradeAnn", "warrior")
	bobToken, bob := s.CreateCharacter(t, "trade_bob", "TradeBob", "warrior")
	s.Place(t, ann, "willowmere", gamedata.Point{X: 62, Z: 47}, 134, 0)
	s.Place(t, bob, "willowmere", gamedata.Point{X: 63, Z: 47}, 134, 0)
	ctx := context.Background()
	give := func(id string, template string, quantity int, gold int64) {
		key := uuidv7.New()
		actor := s.Actor(t, id)
		if gold > 0 {
			if _, err := s.Items.AddMany(
				ctx,
				actor,
				[]item.AddRequest{
					{
						Key:       key.String(),
						Gold:      gold,
						GoldCause: item.GoldDrop,
						Cause:     item.Cause{Type: item.CauseDrop, ID: key},
					},
				},
			); err != nil {
				t.Fatal(err)
			}
			return
		}
		if _, err := s.Items.Add(
			ctx,
			actor,
			item.AddRequest{
				Key:        key.String(),
				TemplateID: template,
				Quantity:   quantity,
				Cause:      item.Cause{Type: item.CauseDrop, ID: key},
			},
		); err != nil {
			t.Fatal(err)
		}
	}
	give(ann, "red_potion", 10, 0)
	give(bob, "", 0, 500)
	var potion string
	if err := s.DB.QueryRow(ctx, `SELECT id FROM items WHERE owner_id = $1 AND template_id = 'red_potion' AND location = 'inventory' ORDER BY quantity DESC LIMIT 1`, ann).
		Scan(&potion); err != nil {
		t.Fatal(err)
	}
	gold := func(id string) (n int64) {
		if err := s.DB.QueryRow(ctx, `SELECT coalesce((SELECT balance FROM wallets WHERE character_id = $1), 0)`, id).
			Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	_, annBefore, _ := s.ItemTotals(t, ann, "red_potion") // the starter kit's too
	_, bobBefore, _ := s.ItemTotals(t, bob, "red_potion")
	la, _ := s.Hello(t, annToken, ann)
	lb, _ := s.Hello(t, bobToken, bob)
	ok := func(m wsconn.Message, req string) {
		t.Helper()
		if m.ReqID != req || !m.Data.(*clientv1.Response).GetOk() {
			t.Fatalf("%s answered %+v", req, m)
		}
	}

	la.Send(wsconn.Message{ReqID: "t-1", Data: &clientv1.TradeInvite{TargetId: bob}})
	got := la.Gather("Response", "TradeState")
	ok(got["Response"], "t-1")
	invited := lb.Expect("TradeInvited").Data.(*clientv1.TradeInvited)
	if invited.GetFromId() != ann || invited.GetFromName() != "TradeAnn" {
		t.Fatalf("invited %+v", invited)
	}
	trade := invited.GetTradeId()

	lb.Send(wsconn.Message{ReqID: "t-2", Data: &clientv1.TradeRespond{TradeId: trade, Accept: true}})
	ok(
		lb.Gather("Response", "TradeState")["Response"],
		"t-2",
	) // the invited answers through the real message, and what it then hears is the open trade
	if len(lb.Trades) != 1 || !lb.Trades[0].GetOpen() {
		t.Fatalf(
			"the invited heard %d trade states; want the open one alone, none while the trade was only an invite",
			len(lb.Trades),
		)
	}
	if st := la.Expect("TradeState").Data.(*clientv1.TradeState); !st.GetOpen() || len(st.GetSides()) != 2 {
		t.Fatalf("state %+v; want it open", st)
	}

	la.Send(
		wsconn.Message{
			ReqID: "t-3",
			Data: &clientv1.TradeOffer{
				TradeId: trade,
				Items:   []*clientv1.TradeOfferItem{{ItemId: potion, Quantity: 4}},
				Gold:    0,
			},
		},
	)
	ok(la.Gather("Response", "TradeState")["Response"], "t-3")
	st := lb.Expect("TradeState").Data.(*clientv1.TradeState)
	for st.GetSides()[0].GetItems() == nil {
		st = lb.Expect("TradeState").Data.(*clientv1.TradeState)
	}
	if it := st.Sides[0].Items[0]; it.GetTemplate() != "red_potion" || it.GetQuantity() != 4 ||
		st.Sides[0].GetCharacterId() != ann {
		t.Fatalf("Bob sees %+v; want Ann's four red potions", st.Sides[0])
	}
	la.Send(
		wsconn.Message{
			ReqID: "t-4",
			Data:  &clientv1.InventoryDiscard{IdempotencyKey: e2etest.Key(), ItemId: potion, Quantity: 1},
		},
	)
	if r := la.Expect(
		"Response",
	); r.ReqID != "t-4" || r.Data.(*clientv1.Response).GetOk() ||
		r.Data.(*clientv1.Response).Code != code("ITEM_HELD") {
		t.Fatalf("a discard of the offered potions answered %+v; want ITEM_HELD", r)
	}

	lb.Send(wsconn.Message{ReqID: "t-5", Data: &clientv1.TradeOffer{TradeId: trade, Gold: 300}})
	ok(lb.Gather("Response", "TradeState")["Response"], "t-5")
	la.Send(wsconn.Message{ReqID: "t-6", Data: &clientv1.TradeLock{TradeId: trade}})
	ok(la.Gather("Response", "TradeState")["Response"], "t-6")
	lb.Send(wsconn.Message{ReqID: "t-7", Data: &clientv1.TradeLock{TradeId: trade}})
	ok(lb.Gather("Response", "TradeState")["Response"], "t-7")
	la.Send(wsconn.Message{ReqID: "t-8", Data: &clientv1.TradeConfirm{TradeId: trade}})
	ok(la.Gather("Response", "TradeState")["Response"], "t-8")
	if gold(ann) != 0 || gold(bob) != 500 {
		t.Fatal("gold moved before both confirmed")
	}
	lb.Send(wsconn.Message{ReqID: "t-9", Data: &clientv1.TradeConfirm{TradeId: trade}})
	gb := lb.Gather("Response", "InventoryChanged", "WalletChanged", "TradeEnded")
	ok(gb["Response"], "t-9")
	if w := gb["WalletChanged"].Data.(*clientv1.WalletChanged); w.GetCause() != "trade" || w.GetDelta() != -300 ||
		w.GetGold() != 200 {
		t.Fatalf("Bob's wallet %+v; want 300 given, 200 left", w)
	}
	if e := gb["TradeEnded"].Data.(*clientv1.TradeEnded); e.GetReason() != clientv1.TradeEnd_TRADE_END_DONE ||
		e.GetTradeId() != trade {
		t.Fatalf("Bob's end %+v", e)
	}
	ga := la.Gather("InventoryChanged", "WalletChanged", "TradeEnded")
	if w := ga["WalletChanged"].Data.(*clientv1.WalletChanged); w.GetCause() != "trade" || w.GetDelta() != 300 ||
		w.GetGold() != 300 {
		t.Fatalf("Ann's wallet %+v; want 300 more", w)
	}
	if e := ga["TradeEnded"].Data.(*clientv1.TradeEnded); e.GetReason() != clientv1.TradeEnd_TRADE_END_DONE {
		t.Fatalf("Ann's end %+v", e)
	}
	if _, q, _ := s.ItemTotals(t, ann, "red_potion"); q != annBefore-4 {
		t.Fatalf("Ann holds %d red potions; want %d, four fewer", q, annBefore-4)
	}
	if _, q, _ := s.ItemTotals(t, bob, "red_potion"); q != bobBefore+4 {
		t.Fatalf("Bob holds %d red potions; want %d, four more", q, bobBefore+4)
	}
	if gold(ann) != 300 || gold(bob) != 200 {
		t.Fatalf("gold: Ann %d, Bob %d; want 300 and 200", gold(ann), gold(bob))
	}
	var net int64
	if err := s.DB.QueryRow(ctx, `SELECT coalesce(sum(delta), 0) FROM wallet_events WHERE cause_type = 'trade'`).
		Scan(&net); err != nil ||
		net != 0 {
		t.Fatalf("the trade's gold nets %d (%v); want 0", net, err)
	}

	la.Send(wsconn.Message{ReqID: "t-10", Data: &clientv1.TradeCancel{TradeId: trade}})
	if r := la.Expect(
		"Response",
	); r.ReqID != "t-10" || r.Data.(*clientv1.Response).GetOk() ||
		r.Data.(*clientv1.Response).Code != code("NO_TRADE") {
		t.Fatalf("a cancel of the finished trade answered %+v; want NO_TRADE", r)
	}
	la.Send(
		wsconn.Message{
			ReqID: "t-11",
			Data:  &clientv1.InventoryDiscard{IdempotencyKey: e2etest.Key(), ItemId: potion, Quantity: 1},
		},
	)
	if r := la.Expect("Response"); r.ReqID != "t-11" || !r.Data.(*clientv1.Response).GetOk() {
		t.Fatalf("a discard once the trade ended answered %+v; want it free again", r)
	}
}
