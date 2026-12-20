package push

import (
	"log/slog"
	"slices"
	"testing"

	"finga/internal/infra/push/message"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// A map's event is delivered as a world delivery: held through a join, and its tick shifted past the last one sent after a restart of the world's ticks.
func TestAMapsEventsAreDeliveredAsWorldDeliveries(t *testing.T) {
	o, s := outboxOver()
	frames := message.NewCache()
	tell := func(tick uint64, starts bool) {
		t.Helper()
		d := model.Delivery{Tick: tick, Starts: starts, Event: world.ExpGained{Amount: 1}}
		World(o, frames, d)
	}
	o.Hold()
	tell(5, true)
	o.Release("town", &clientv1.Welcome{}, nil)
	tell(6, false)
	o.Hold() // the world restarted: its ticks start from 1
	tell(1, true)
	o.Release("town", &clientv1.Welcome{}, nil)
	var ticks []uint64
	s.mu.Lock()
	for _, m := range s.sent {
		if m.Type == "ExpGained" {
			ticks = append(ticks, m.Tick)
		}
	}
	s.mu.Unlock()
	if want := []uint64{5, 6, 7}; !slices.Equal(ticks, want) {
		t.Fatalf("ticks %v, want %v", ticks, want)
	}
}

// plain keeps what the outbox sent as it is, as a connection's queue does before its writer reaches it.
type plain struct {
	socket
	counted []string
}

func (p *plain) MessageOut(msgType string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counted = append(p.counted, msgType)
}

func (p *plain) Send(m wsconn.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, m)
	return nil
}

// A world delivery is made on the connection's writer, not by the map's tick: pushing it makes and counts nothing, and the writer's resolve makes the message, once.
func TestAWorldDeliveryIsMadeWhenTheWriterReachesIt(t *testing.T) {
	p := &plain{}
	o := NewOutbox(p, p, slog.New(slog.DiscardHandler))
	World(o, message.NewCache(), model.Delivery{Tick: 4, Event: world.ExpGained{Amount: 1}})
	if len(p.sent) != 1 || len(p.counted) != 0 {
		t.Fatalf("sent %d, counted %v; want one queued message, none made yet", len(p.sent), p.counted)
	}
	later, ok := p.sent[0].Data.(wsconn.Deferred)
	if !ok || p.sent[0].Tick != 4 {
		t.Fatalf("queued %+v, want a deferred message at tick 4", p.sent[0])
	}
	data, ok := later.Resolve()
	if _, isProto := data.(proto.Message); !ok || !isProto || len(p.counted) != 1 || p.counted[0] != "ExpGained" {
		t.Fatalf("resolved %T (%v), counted %v; want the ExpGained, counted once", data, ok, p.counted)
	}
}

// An event no map raises is logged and skipped by the writer; the next message is untouched.
func TestAnEventThatIsNoMessageIsSkippedByTheWriter(t *testing.T) {
	p := &plain{}
	o := NewOutbox(p, p, slog.New(slog.DiscardHandler))
	World(o, message.NewCache(), model.Delivery{Tick: 4, Event: struct{ unknown int }{}})
	later := p.sent[0].Data.(wsconn.Deferred)
	if data, ok := later.Resolve(); ok || data != nil || len(p.counted) != 0 {
		t.Fatalf("resolved %v, %v, counted %v; want it skipped", data, ok, p.counted)
	}
}
