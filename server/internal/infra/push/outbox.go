package push

import (
	"fmt"
	"log/slog"
	"sync"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/online"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// OutboxObserver counts what an outbox writes.
type OutboxObserver interface {
	MessageOut(msgType string)
	// WelcomeSent hears each Welcome's encoded size, kind login or rejoin.
	WelcomeSent(kind string, bytes int)
}

// pendingMax bounds deliveries held during a join; more means something is wrong.
const pendingMax = 128

// Outbox is one connection's sending side: the socket's writer, which ends the connection once, and the hold that keeps a join's deliveries back until its Welcome is out. No method blocks.
type Outbox struct {
	ws  wsconn.Conn
	obs OutboxObserver
	log *slog.Logger

	mu     sync.Mutex // each send and the end, one at a time, so nothing is queued after the end's Kicked
	ending bool       // the first End, Kick or Close wins; nothing is sent after it

	// holdMu orders the hold: deliveries wait for a join's Welcome or MapChange, and world ticks are shifted so they never go back on a restart.
	holdMu   sync.Mutex
	mapID    string
	holding  bool
	pending  []held
	lastTick uint64
	offset   uint64
	rebase   bool // the next Snapshot may start the ticks again
}

// held is a delivery waiting for the join; a world one has its tick shifted when it goes out.
type held struct {
	d     model.Delivery
	world bool
}

// NewOutbox writes to ws and counts every message on obs; what it is given to write is a message already made.
func NewOutbox(ws wsconn.Conn, obs OutboxObserver, log *slog.Logger) *Outbox {
	return &Outbox{ws: ws, obs: obs, log: log}
}

// ID names the connection.
func (o *Outbox) ID() string { return o.ws.ID() }

// MapID is the map the player's latest delivery or join named.
func (o *Outbox) MapID() string {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	return o.mapID
}

// Hold starts a join: deliveries are kept back until Release, and the next Snapshot may start the ticks again.
func (o *Outbox) Hold() {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	o.holding, o.pending, o.rebase = true, nil, true
}

// Abort ends a join that failed: nothing it held is coming.
func (o *Outbox) Abort() {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	o.holding, o.pending, o.rebase = false, nil, false
}

// Release sends the join's Welcome, then the held deliveries in order, and stops holding; written runs once the Welcome is written to the socket, never if it isn't, and may be nil.
func (o *Outbox) Release(mapID string, w *clientv1.Welcome, written func()) {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	o.mapID = mapID
	o.Welcome(w, written)
	for _, d := range o.pending {
		o.emit(d)
	}
	o.holding, o.pending = false, nil
}

// DeliverWorld sends a world delivery, held during a join, with its tick shifted; too many held ends the connection.
func (o *Outbox) DeliverWorld(d model.Delivery) { o.deliver(held{d, true}) }

// Deliver sends a delivery with no world tick to shift, a social or pvp one, held during a join; too many held ends the connection.
func (o *Outbox) Deliver(d model.Delivery) { o.deliver(held{d, false}) }

func (o *Outbox) deliver(h held) {
	if !o.holdOrEmit(h) {
		o.Close(wsconn.CloseInternal, string(model.EndDeliveryBacklog))
	}
}

// holdOrEmit emits or holds a delivery; false means too much is waiting.
func (o *Outbox) holdOrEmit(h held) bool {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	if !o.holding {
		o.emit(h)
		return true
	}
	if len(o.pending) >= pendingMax {
		return false
	}
	o.pending = append(o.pending, h)
	return true
}

// emit sends a delivery, a world one with its tick shifted. Called with holdMu held.
func (o *Outbox) emit(h held) {
	d := h.d
	if !h.world {
		o.push(d)
		return
	}
	if d.Starts && o.rebase {
		if d.Tick+o.offset <= o.lastTick {
			o.offset = o.lastTick + 1 - d.Tick
		}
		o.rebase = false
	}
	d.Tick += o.offset
	o.lastTick = max(o.lastTick, d.Tick)
	if d.MapID != "" {
		o.mapID = d.MapID
	}
	o.push(d)
}

// push sends a delivery as its message: the module made it, so it goes out as it is. Anything else is no message, which is a bug in the module's Push: nothing is sent, and the push's type is logged.
func (o *Outbox) push(d model.Delivery) {
	switch m := d.Event.(type) {
	case proto.Message, wsconn.Spliced, wsconn.Deferred:
		o.send(wsconn.Message{Tick: d.Tick, Data: m})
	case later:
		o.send(wsconn.Message{Tick: d.Tick, Data: deferred{o: o, make: m.make}})
	default:
		o.log.Error("a push is no message", "conn", o.ws.ID(), "push", fmt.Sprintf("%T", d.Event))
	}
}

// Join sends the join's Welcome made of w, then the held deliveries in order.
func (o *Outbox) Join(mapID string, w online.WelcomeParts) { o.Release(mapID, Welcome(w), w.Written) }

// EndSession ends the connection, sending the player what the protocol says of the reason.
func (o *Outbox) EndSession(reason model.EndReason) { o.Finish(Ending(reason)) }

// Welcome sends a join's Welcome: a login's, which has a token, or a rejoin's, which has none; written runs once it is written to the socket, never if it isn't, and may be nil.
func (o *Outbox) Welcome(w *clientv1.Welcome, written func()) {
	kind := "login"
	if w.GetToken() == "" {
		kind = "rejoin"
	}
	o.obs.WelcomeSent(kind, proto.Size(w))
	o.send(wsconn.Message{Data: w, Written: written})
}

// Finish ends the connection: it sends last, if there is one, then closes with the code and reason; the first Finish, Close or backlog wins, and nothing is sent after it.
func (o *Outbox) Finish(last proto.Message, code int, reason string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.end() {
		return
	}
	if last != nil {
		o.write(wsconn.Message{Data: last})
	}
	o.ws.Close(code, reason)
}

// end marks the connection ended and reports whether it was the first end. Called with mu held.
func (o *Outbox) end() (first bool) {
	first = !o.ending
	o.ending = true
	return first
}

// Reply answers a client message; reqID is empty when nobody waits for the answer.
func (o *Outbox) Reply(reqID string, data proto.Message) {
	o.send(wsconn.Message{ReqID: reqID, Data: data})
}

// Close closes the connection without a message.
func (o *Outbox) Close(code int, reason string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.end() {
		o.ws.Close(code, reason)
	}
}

// send enqueues a message, unless the connection ended.
func (o *Outbox) send(m wsconn.Message) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.ending {
		o.write(m)
	}
}

// write enqueues a message, typed by its data's name when unset; a full queue closes the connection. Called with mu held.
func (o *Outbox) write(m wsconn.Message) {
	if _, later := m.Data.(wsconn.Deferred); later {
		_ = o.ws.Send(m) // its message is counted when the writer makes it
		return
	}
	if m.Type == "" {
		switch data := m.Data.(type) {
		case proto.Message:
			m.Type = string(data.ProtoReflect().Descriptor().Name())
		case wsconn.Spliced:
			m.Type = string(data.Own.ProtoReflect().Descriptor().Name())
		}
	}
	o.obs.MessageOut(m.Type)
	_ = o.ws.Send(m) // a full queue or a closed connection ends in OnClose, which reports it
}

// later is a delivery's message made when the connection's writer reaches it, so the map's tick, which pushes it, never makes or encodes it: make is called once, on the writer's goroutine, and the event it reads must not change after the push. A message it cannot make is logged and skipped, and the messages around it keep their order.
type later struct{ make func() (any, error) }

type deferred struct {
	o    *Outbox
	make func() (any, error)
}

// Resolve makes the message and counts it; false when it is no message.
func (d deferred) Resolve() (any, bool) {
	data, err := d.make()
	if err != nil {
		d.o.log.Error("a push is no message", "conn", d.o.ws.ID(), "err", err)
		return nil, false
	}
	switch m := data.(type) {
	case proto.Message:
		d.o.obs.MessageOut(string(m.ProtoReflect().Descriptor().Name()))
	case wsconn.Spliced:
		d.o.obs.MessageOut(string(m.Own.ProtoReflect().Descriptor().Name()))
	default:
		d.o.log.Error("a push is no message", "conn", d.o.ws.ID(), "push", fmt.Sprintf("%T", data))
		return nil, false
	}
	return data, true
}
