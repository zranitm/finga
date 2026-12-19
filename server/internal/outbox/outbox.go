// Package outbox is one connection's sending side: the socket's writer, which ends the connection once, and the hold that keeps a join's deliveries back until its Welcome is out.
package outbox

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/players"
	"finga/internal/wire"
	"finga/pkg/wsconn"
)

// Observer counts what the outbox writes.
type Observer interface {
	MessageOut(msgType string)
	// WelcomeSent hears each Welcome's encoded size, kind login or rejoin.
	WelcomeSent(kind string, bytes int)
}

// pendingMax bounds deliveries held during a join; more means something is wrong.
const pendingMax = 128

// Outbox is one connection's writing side. No method blocks.
type Outbox struct {
	ws       wsconn.Conn
	obs      Observer
	log      *slog.Logger
	welcomes *wire.Welcomes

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

// New writes to ws and counts every message on obs; welcomes build the Welcome a join answers with, and every other push is a message its module already made.
func New(ws wsconn.Conn, obs Observer, log *slog.Logger, welcomes *wire.Welcomes) *Outbox {
	return &Outbox{ws: ws, obs: obs, log: log, welcomes: welcomes}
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

// Release sends the join's Welcome, then the held deliveries in order, and stops holding.
func (o *Outbox) Release(mapID string, w model.Welcome) {
	o.holdMu.Lock()
	defer o.holdMu.Unlock()
	o.mapID = mapID
	o.Welcome(w)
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
		o.End(model.EndDeliveryBacklog)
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
	case proto.Message, wsconn.Spliced:
		o.send(wsconn.Message{Tick: d.Tick, Data: m})
	default:
		o.log.Error("a push is no message", "conn", o.ws.ID(), "push", fmt.Sprintf("%T", d.Event))
	}
}

// Welcome answers a Hello that joined, or follows a rejoin, which has no token.
func (o *Outbox) Welcome(w model.Welcome) {
	msg, err := o.welcomes.Of(w)
	if err != nil {
		o.log.Error("a Welcome could not be built", "conn", o.ws.ID(), "err", err)
		o.End(model.EndWelcomeFailed)
		return
	}
	kind := "login"
	if w.Token == "" {
		kind = "rejoin"
	}
	o.obs.WelcomeSent(kind, proto.Size(msg))
	o.send(wsconn.Message{Data: msg, Written: w.Written})
}

// End kicks with the protocol's reason where it has one; any other end closes as internal, and the client reconnects.
func (o *Outbox) End(reason model.EndReason) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.end() {
		return
	}
	switch reason {
	case model.EndLoggedInElsewhere:
		o.kick(clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE)
	case model.EndSessionExpired:
		o.kick(clientv1.KickReason_KICK_REASON_SESSION_EXPIRED)
	case model.EndServerRestart:
		o.kick(clientv1.KickReason_KICK_REASON_SERVER_RESTART)
	default:
		o.ws.Close(wsconn.CloseInternal, string(reason))
	}
}

// kick sends Kicked, then closes with the reason's short name. Called with mu held.
func (o *Outbox) kick(reason clientv1.KickReason) {
	o.write(wsconn.Message{Data: &clientv1.Kicked{Reason: reason}})
	o.ws.Close(wsconn.CloseKicked, strings.ToLower(strings.TrimPrefix(reason.String(), "KICK_REASON_")))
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

// Kick sends Kicked with the reason, then closes with the reason's short name, like logged_in_elsewhere.
func (o *Outbox) Kick(reason clientv1.KickReason) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.end() {
		o.kick(reason)
	}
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
