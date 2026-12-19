package e2etest

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/playerclient"
	"finga/internal/handler/protocol"
	"finga/pkg/wsconn"
)

// Player is a REST session plus a binary Protobuf WebSocket, read in the background since a timed-out Read closes it.
type Player struct {
	t     *testing.T
	ID    string
	Token string // the session token after Hello rotated it
	Conn  *playerclient.Conn
	msgs  chan wsconn.Message
	done  chan struct{}    // closed when the reader stops (connection closed)
	held  []wsconn.Message // read past by hello, for the next read
	// seq is the last Seq sent: inputs and actions on one connection count up together, as the world drops an input no newer than the last it applied.
	Seq         uint32
	attackTicks uint64                // the basic attack's length in the world's ticks, from the Welcome
	TickHz      uint32                // the world's ticks a second, from the Welcome
	tick        uint64                // the newest frame read, Delta or Snapshot, in its map's ticks
	elapsed     uint64                // the world's ticks the frames read have stepped through, across maps
	moved       bool                  // a MapChange was read: the next frame is on the new map's clock
	Joined      uint64                // the tick of the Snapshot it joined to, in its map's ticks
	MapID       string                // the map it's on, from the Welcome and each MapChange read
	stack       *Stack                // whose game data a walk paths on
	bad         atomic.Pointer[error] // the first frame the server sent that wouldn't decode
}

// NextSeq numbers the next input or action this connection sends.
func (p *Player) NextSeq() uint32 {
	p.Seq++
	return p.Seq
}

// Enter signs username up, creates their character and connects it, checking the Welcome names it.
func (s *Stack) Enter(t *testing.T, username, charName, class string) *Player {
	t.Helper()
	api := playerclient.API{URL: s.URL}
	if made, err := api.SignUp(t.Context(), username, playerclient.Password); err != nil || !made {
		t.Fatalf("sign up %s: made %t, %v", username, made, err)
	}
	token, err := api.Login(t.Context(), username, playerclient.Password)
	if err != nil {
		t.Fatal(err)
	}
	id := s.newCharacter(t, token, charName, class)
	p := s.Connect(t, id)
	if w, _ := p.Hello(token); w.GetCharacter().GetName() != charName {
		t.Fatalf("welcome %+v", w)
	}
	return p
}

// Hello says Hello, then waits for the Welcome, the Snapshot and the login's PartyState, in either order. The PartyState comes from the social registration, so once it has, an invite finds the player on their map.
func (p *Player) Hello(token string) (*clientv1.Welcome, *clientv1.Snapshot) {
	p.t.Helper()
	p.Send(wsconn.Message{Data: &clientv1.Hello{Token: token, ProtocolVersion: protocol.Version, CharacterId: p.ID}})
	w := p.Expect("Welcome").Data.(*clientv1.Welcome)
	p.Token = w.Token // rotated on Hello; REST calls use this one from now on
	p.attackTicks, p.TickHz, p.MapID = uint64(
		w.GetCharacter().GetSheet().GetAttackLengthTicks(),
	), w.GetTickRateHz(), w.GetMapId()
	var snap *clientv1.Snapshot
	registered := false
	deadline := time.Now().Add(5 * time.Second)
	queue := p.held // what the Welcome's wait took off the connection with it
	p.held = nil
	next := func() (wsconn.Message, bool) {
		if len(queue) > 0 {
			m := queue[0]
			queue = queue[1:]
			return m, true
		}
		return p.receive(time.Until(deadline))
	}
	for snap == nil || !registered {
		m, ok := next()
		if !ok || time.Now().After(deadline) {
			p.t.Fatalf(
				"%s: within 5 s of the Welcome, a Snapshot %t and the registration's PartyState %t",
				p.ID,
				snap != nil,
				registered,
			)
		}
		switch d := m.Data.(type) {
		case *clientv1.Snapshot:
			if snap == nil {
				snap, p.Joined, p.tick = d, m.Tick, m.Tick // a wait's first frame counts from the join, not from the map's start
				continue
			}
		case *clientv1.PartyState:
			if !registered {
				registered = true
				continue
			}
		}
		if snap != nil {
			p.held = append(p.held, m)
		}
	}
	p.held = append(p.held, queue...)
	return w, snap
}

// Connect opens the WebSocket for a character without saying Hello.
func (s *Stack) Connect(t *testing.T, id string) *Player {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// A same-page browser Origin, so the server's origin check runs as it does for players.
	p := &Player{t: t, ID: id, msgs: make(chan wsconn.Message, 1024), done: make(chan struct{}), stack: s}
	conn, err := playerclient.Dial(
		ctx,
		s.URL,
		playerclient.DialOptions{
			Origin:     s.URL,
			Block:      true,
			OnBadFrame: func(err error) { p.bad.CompareAndSwap(nil, &err) },
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.CloseNow()
		if err := p.bad.Load(); err != nil {
			t.Errorf("%s: a frame from the server did not decode: %v", id, *err)
		}
	})
	p.Conn = conn
	go func() {
		defer close(p.done)
		view := protocol.NewExpander(id)
		forward := func(m wsconn.Message) {
			switch d := m.Data.(type) {
			case *clientv1.Snapshot:
				view.Snapshot(d)
			case *clientv1.Delta:
				view.Delta(d)
			}
			p.msgs <- m
		}
		for {
			select {
			case m := <-conn.Msgs:
				forward(m)
			case <-conn.Done:
				for {
					select {
					case m := <-conn.Msgs:
						forward(m)
					default:
						return
					}
				}
			}
		}
	}()
	return p
}

// Send encodes m and writes it to the connection.
func (p *Player) Send(m wsconn.Message) {
	p.t.Helper()
	if err := p.Conn.SendMessage(context.Background(), m); err != nil {
		p.t.Fatal(err)
	}
}

// Read gives what hello held first, then the next message off the connection.
func (p *Player) Read(d time.Duration) (wsconn.Message, bool) {
	m, ok := wsconn.Message{}, true
	if len(p.held) > 0 {
		m, p.held = p.held[0], p.held[1:]
	} else {
		m, ok = p.receive(d)
	}
	switch d := m.Data.(type) {
	case *clientv1.MapChange:
		p.MapID, p.moved = d.GetMapId(), true
	case *clientv1.Delta, *clientv1.Snapshot:
		p.step(m.Tick)
	}
	return m, ok
}

// receive is the next message off the connection, waiting up to d; with no d, only one already come.
func (p *Player) receive(d time.Duration) (wsconn.Message, bool) {
	if err := p.bad.Load(); err != nil {
		p.t.Fatalf("%s: a frame from the server did not decode: %v", p.ID, *err)
	}
	if d <= 0 {
		select {
		case m := <-p.msgs:
			return m, true
		default:
			return wsconn.Message{}, false
		}
	}
	select {
	case m := <-p.msgs:
		return m, true
	case <-p.done:
		select {
		case m := <-p.msgs:
			return m, true
		default:
			return wsconn.Message{}, false
		}
	case <-time.After(d):
		return wsconn.Message{}, false
	}
}

// Closed is whether the connection closes within d.
func (p *Player) Closed(d time.Duration) bool {
	select {
	case <-p.done:
		return true
	case <-time.After(d):
		return false
	}
}

// Expect waits for a message of msgType, for up to 15 s of the world's ticks.
func (p *Player) Expect(msgType string) wsconn.Message {
	p.t.Helper()
	var got wsconn.Message
	if !p.Await(15*time.Second, func(m wsconn.Message) bool { got = m; return m.Type == msgType }) {
		p.t.Fatalf("no %s within 15 s", msgType)
	}
	return got
}

// Gather waits for one message of each type, in any order, for up to 15 s of the world's ticks, and passes over the rest: a command's Response and the push its change makes come from different goroutines and race.
func (p *Player) Gather(types ...string) map[string]wsconn.Message {
	p.t.Helper()
	return gather(p.t, p.Await, byType, types)
}

// GatherBy is Gather by what key makes of each message: the name it counts for, or "" for none, so a message of the right type that is another command's (a feat's PiecesAdded) is passed over.
func (p *Player) GatherBy(key func(wsconn.Message) string, names ...string) map[string]wsconn.Message {
	p.t.Helper()
	return gather(p.t, p.Await, key, names)
}

// byType names a message by its type.
func byType(m wsconn.Message) string { return m.Type }

// gather is what Gather and GatherBy do over the await of whoever reads, a looter's, which observes each message, or a player's: one message for each of names, as key names them, in any order.
func gather(
	t *testing.T,
	await func(time.Duration, func(wsconn.Message) bool) bool,
	key func(wsconn.Message) string,
	names []string,
) map[string]wsconn.Message {
	t.Helper()
	got := map[string]wsconn.Message{}
	await(15*time.Second, func(m wsconn.Message) bool {
		if name := key(m); slices.Contains(names, name) {
			if _, seen := got[name]; !seen {
				got[name] = m
			}
		}
		return len(got) == len(names)
	})
	if len(got) != len(names) {
		t.Fatalf("got %d of %v within 15 s", len(got), names)
	}
	return got
}

// Position is the next view of the player of that a Delta brings, within d of the world's ticks.
func (p *Player) Position(of string, d time.Duration) (*clientv1.PlayerView, bool) {
	v, _, ok := p.PositionAt(of, d)
	return v, ok
}

// PositionAt is position, with the tick of the frame that carried it.
func (p *Player) PositionAt(of string, d time.Duration) (*clientv1.PlayerView, uint64, bool) {
	var v *clientv1.PlayerView
	var at uint64
	ok := p.Await(d, func(m wsconn.Message) bool {
		if delta, is := m.Data.(*clientv1.Delta); is {
			for _, pv := range delta.Players {
				if pv.GetId() == of {
					v, at = pv, m.Tick
					return true
				}
			}
		}
		return false
	})
	return v, at, ok
}

// Moving is the first view of of that walks, past any from before, such as a landing still queued on a busy machine, within d of the world's ticks.
func (p *Player) Moving(of string, d time.Duration) (*clientv1.PlayerView, bool) {
	var v *clientv1.PlayerView
	ok := p.Await(d, func(m wsconn.Message) bool {
		if delta, is := m.Data.(*clientv1.Delta); is {
			for _, pv := range delta.Players {
				if pv.GetId() == of && pv.GetVx() != 0 {
					v = pv
					return true
				}
			}
		}
		return false
	})
	return v, ok
}

// Drain reads and drops what comes for d of the world's ticks.
func (p *Player) Drain(d time.Duration) {
	p.Await(d, nil)
}
