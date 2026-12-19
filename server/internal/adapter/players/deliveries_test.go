package players

import (
	"testing"

	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/copytest"
)

// cut is what a test's Framer made of a frame for a recipient.
type cut struct {
	Frame     *world.Frame
	Recipient world.Recipient
}

// framer is the Framer of a test: the cut is the frame and the recipient it was made for.
type framer struct{}

func (framer) Frame(f *world.Frame, r world.Recipient) any { return cut{Frame: f, Recipient: r} }

// deliveryOf is the events a stream's delivery becomes.
func deliveryOf(d world.Delivery) []model.WorldEvent {
	var got []model.WorldEvent
	delivered(d, framer{}, func(ev model.WorldEvent) { got = append(got, ev) })
	return got
}

// A frame becomes one delivery per recipient, all cut from one copy of it, with its tick, each for its recipient.
func TestAFrameBecomesOneDeliveryPerRecipientSharingTheFrame(t *testing.T) {
	a, b := kernel.NewCharacterID(), kernel.NewCharacterID()
	got := deliveryOf(world.Delivery{Tick: 9, Event: world.Frame{
		Parts: []world.Part{{RemovedMobs: []uint64{1}}},
		Recipients: []world.Recipient{
			{Character: a, Connection: "c-a", AckSeq: 3},
			{Character: b, Connection: "c-b", AckSeq: 4},
		},
	}})
	if len(got) != 2 {
		t.Fatalf("%d events", len(got))
	}
	var frame *world.Frame
	for i, want := range []struct {
		character kernel.CharacterID
		conn      string
		ack       uint32
	}{{a, "c-a", 3}, {b, "c-b", 4}} {
		d, ok := got[i].(model.WorldDelivery)
		if !ok || d.Character != want.character || d.Connection != want.conn || d.Delivery.Tick != 9 ||
			d.Delivery.Starts ||
			d.Delivery.MapID != "" {
			t.Fatalf("event %d is %+v", i, got[i])
		}
		framed, ok := d.Delivery.Event.(cut)
		if !ok || framed.Recipient.AckSeq != want.ack || framed.Recipient.Character != want.character {
			t.Fatalf("event %d carries %+v", i, d.Delivery.Event)
		}
		if frame != nil && framed.Frame != frame {
			t.Fatal("the recipients' deliveries share no frame")
		}
		frame = framed.Frame
	}
	if len(frame.Parts) != 1 || len(frame.Parts[0].RemovedMobs) != 1 {
		t.Fatalf("the shared frame is %+v", frame)
	}
}

// A delivery that starts a join's ticks, or names a map the player is on from then, says so as the world sent it; no other does, whatever its message.
func TestAStartingDeliveryAndAMapChangeSayWhatTheyAre(t *testing.T) {
	for _, c := range []struct {
		event  any
		starts bool
		mapID  string
	}{
		{world.Snapshot{MapID: "town"}, false, ""}, // a Snapshot's own type says nothing: the world marks the delivery
		{"a snapshot's message", true, ""},
		{"a map change's message", false, "forest"},
		{world.Damage{Amount: 3}, false, ""},
	} {
		got := deliveryOf(
			world.Delivery{
				Character: kernel.NewCharacterID(),
				Conn:      "c",
				Tick:      4,
				MapID:     c.mapID,
				Starts:    c.starts,
				Event:     c.event,
			},
		)
		d, ok := got[0].(model.WorldDelivery)
		if len(got) != 1 || !ok || d.Delivery.Starts != c.starts || d.Delivery.MapID != c.mapID ||
			d.Delivery.Tick != 4 {
			t.Errorf("%T became %+v", c.event, got)
		}
	}
}

// Every world event but a frame and a detach reaches its player as it is, with the tick, connection and character the world named.
func TestEveryOtherWorldEventReachesItsPlayerAsItIs(t *testing.T) {
	type streamed struct {
		Character kernel.CharacterID
		Conn      string
		Tick      uint64
	}
	type delivered struct {
		Character  kernel.CharacterID
		Connection string
		Delivery   struct{ Tick uint64 }
	}
	m := copytest.Match{Renames: map[string]string{"Conn": "Connection", "Tick": "Delivery.Tick"}}
	if got := m.Diff(func(s streamed) delivered {
		out := deliveryOf(
			world.Delivery{Character: s.Character, Conn: s.Conn, Tick: s.Tick, Event: world.ExpGained{Amount: 1}},
		)
		d := out[0].(model.WorldDelivery)
		return delivered{d.Character, d.Connection, struct{ Tick uint64 }{d.Delivery.Tick}}
	}); len(got) > 0 {
		t.Error(got)
	}
}

// A detach names the connection and the character that must join again.
func TestADetachNamesItsConnectionAndCharacter(t *testing.T) {
	id := kernel.NewCharacterID()
	got := deliveryOf(world.Delivery{Character: id, Conn: "c-1", Event: world.Detached{}})
	if d, ok := got[0].(model.Detached); len(got) != 1 || !ok || d.Connection != "c-1" || d.Character != id {
		t.Fatalf("became %+v", got)
	}
}
