package players

import (
	"context"
	"log/slog"
	"testing"

	"finga/internal/application/item"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/model/progression"
	"finga/pkg/hub"
)

// itemModule records the last call and answers with inv.
type itemModule struct {
	req        any
	inv        item.Inventory
	cleared    []kernel.CharacterID
	pushes     *hub.Hub[item.Told]
	subscribed chan struct{} // closed once the adapter has subscribed
}

func (m *itemModule) Subscribe(node string) *hub.Sub[item.Told] {
	if m.pushes == nil {
		m.pushes = hub.New[item.Told](4)
	}
	sub := m.pushes.Subscribe(node)
	if m.subscribed != nil {
		close(m.subscribed)
	}
	return sub
}

func (m *itemModule) ClearBuyBack(_ context.Context, owner kernel.CharacterID) error {
	m.cleared = append(m.cleared, owner)
	return nil
}

func (m *itemModule) Inventory(_ context.Context, owner kernel.CharacterID) (item.Inventory, error) {
	m.req = owner
	return m.inv, nil
}

// An inventory reaches the Welcome as the item module has it.
func TestAnInventoryIsHandedOnAsTheModuleHasIt(t *testing.T) {
	m := &itemModule{inv: item.Inventory{Revision: 7, Items: []item.Item{{TemplateID: "red_potion", Quantity: 3}}}}
	owner := kernel.NewCharacterID()
	got, err := NewItems(m, slog.New(slog.DiscardHandler), nil).Inventory(t.Context(), owner)
	inv, ok := got.(item.Inventory)
	if err != nil || !ok || inv.Revision != 7 || len(inv.Items) != 1 || inv.Items[0].TemplateID != "red_potion" ||
		m.req != owner {
		t.Fatalf("got %+v (%v), asked for %v", got, err, m.req)
	}
}

// The rolls of an inventory handed on are copies, so the Welcome holds none of the module's.
func TestAnInventorysRollsAreCopied(t *testing.T) {
	roll := &progression.ItemStats{STR: 3}
	m := &itemModule{inv: item.Inventory{Items: []item.Item{{TemplateID: "short_bow", Stats: roll}}}}
	got, err := NewItems(m, slog.New(slog.DiscardHandler), nil).Inventory(t.Context(), kernel.NewCharacterID())
	if err != nil {
		t.Fatal(err)
	}
	inv := got.(item.Inventory)
	if inv.Items[0].Stats == roll || *inv.Items[0].Stats != *roll {
		t.Fatalf(
			"the roll went on as %p %+v, the module's is %p %+v",
			inv.Items[0].Stats,
			inv.Items[0].Stats,
			roll,
			roll,
		)
	}
	roll.STR = 9
	if inv.Items[0].Stats.STR != 3 {
		t.Fatal("the module's roll changed under the Welcome's")
	}
	if m.inv.Items[0].Stats != roll {
		t.Fatal("the module's own inventory was rewritten")
	}
}

// A login ends what the character sold to a shop and may buy back, through the item module.
func TestAClearOfTheBuyBackGoesToTheModuleForTheCharacter(t *testing.T) {
	m := &itemModule{}
	who := kernel.NewCharacterID()
	if err := NewItems(
		m,
		slog.New(slog.DiscardHandler),
		nil,
	).ClearBuyBack(t.Context(), who); err != nil || len(m.cleared) != 1 ||
		m.cleared[0] != who {
		t.Fatalf("cleared %v for %v, err %v", m.cleared, who, err)
	}
}

// The module's pushes reach the server as deliveries for the character they name, each as the module sent it.
func TestTheModulesPushesAreHandedOnToTheirCharacter(t *testing.T) {
	m := &itemModule{subscribed: make(chan struct{})}
	who := kernel.NewCharacterID()
	delivered := make(chan model.ItemDelivery, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		NewItems(
			m,
			slog.New(slog.DiscardHandler),
			nil,
		).FollowDeliveries(ctx, "node", func(d model.ItemDelivery) { delivered <- d })
	}()
	<-m.subscribed
	m.pushes.Broadcast(item.Told{To: who, Delivery: item.PiecesAdded{Piece: "knight_plate"}})
	got := <-delivered
	if got.Character != who || got.Delivery.Event != (item.PiecesAdded{Piece: "knight_plate"}) {
		t.Fatalf("delivered %+v", got)
	}
	cancel()
	<-done
}
