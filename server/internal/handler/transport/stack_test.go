package transport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/config"
	adapter "finga/internal/adapter/players"
	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/social"
	"finga/internal/application/world"
	hitem "finga/internal/handler/item"
	"finga/internal/handler/protocol"
	hpvp "finga/internal/handler/pvp"
	hsocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	hworld "finga/internal/handler/world"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"
	"finga/internal/model/progression"
	"finga/internal/model/sim"
	worldmodel "finga/internal/model/world"
	"finga/internal/players"
	"finga/pkg/configload"
	"finga/pkg/observability/logger"
	"finga/pkg/panics"
	"finga/pkg/uuidv7"
	"finga/pkg/wsconn"
)

const (
	tokenAlice = "tok-alice"
	tokenBob   = "tok-bob"
	nodeID     = "gw-test"
)

var (
	alice     = kernel.NewAccountID()
	bob       = kernel.NewAccountID()
	aylaID    = kernel.NewCharacterID()
	robinID   = kernel.NewCharacterID()
	brunoID   = kernel.NewCharacterID()
	sessAlice = kernel.NewSessionID()
	sessBob   = kernel.NewSessionID()
)

type observer interface {
	players.CommandsObserver
	transport.WSObserver
	players.ConnectionsObserver
}

// serverURL is where a client dials; the harness's transport ignores the address.
const serverURL = "ws://server"

type harness struct {
	http    *http.Client
	world   *fakeWorld
	account *fakeAccount
	obs     *fakeObserver
	streams *players.Streams
}

// The modules as the adapters and the handlers call them, together.
type (
	worldModule interface {
		adapter.WorldModule
		hworld.World
		hsocial.Says
	}
	itemModule interface {
		adapter.ItemModule
		hitem.Items
	}
	socialModule interface {
		adapter.SocialModule
		hsocial.Social
		hsocial.Chat
	}
	pvpModule interface {
		adapter.PvpModule
		hpvp.Queue
	}
)

// deps are the modules the server calls, faked, and its settings.
type deps struct {
	ID                   string
	Account              adapter.OwnModule
	World                worldModule
	Items                itemModule
	Social               socialModule
	Pvp                  pvpModule
	Logger               *slog.Logger
	Observer             observer
	CORSOrigins          []string
	HelloTimeout         time.Duration
	JoinTimeout          time.Duration
	CommandQueue         int
	Limits               map[string]transport.Rates
	SessionCheckInterval time.Duration
	Traces               trace.TracerProvider
	WithoutPvpRoutes     bool // the pvp messages have no route, to meet one that is refused as not implemented
}

// build wires d as the composition root does, over the in-process adapters: one registry under both flows.
func (d deps) build() (*players.Streams, http.Handler) {
	worldPort := adapter.NewWorld(d.World, d.Logger, nil)
	socialPort := adapter.NewSocial(d.Social, d.Logger, nil)
	pvpPort := adapter.NewPvp(d.Pvp, d.Logger, nil)
	recorder := panics.NewRecorder(d.Logger, nil)
	items := adapter.NewItems(d.Items, d.Logger, recorder)
	guard := adapter.NewGuard(d.Account)
	sessions := players.NewConnections(
		players.ConnectionsDeps{
			World:    worldPort,
			Social:   socialPort,
			Pvp:      pvpPort,
			Items:    items,
			Logger:   d.Logger,
			Panics:   recorder,
			Traces:   d.Traces,
			Observer: d.Observer,
		},
		players.ConnectionsOptions{Node: d.ID, JoinTimeout: d.JoinTimeout},
	)
	sends := players.CommandsDeps{
		Sessions: guard,
		Registry: sessions,
		Items:    items,
		Logger:   d.Logger,
		Observer: d.Observer,
	}
	pushes := players.StreamsDeps{
		Sessions: guard,
		Registry: sessions,
		World:    worldPort,
		Social:   socialPort,
		Pvp:      pvpPort,
		Items:    items,
		Account:  adapter.NewSessionEnds(d.Account, d.Logger, nil),
		Logger:   d.Logger,
		Panics:   recorder,
		Traces:   d.Traces,
	}
	sendServer := players.NewCommands(sends, players.CommandsOptions{JoinTimeout: d.JoinTimeout})
	return players.NewStreams(
			pushes,
			players.StreamsOptions{SessionCheckInterval: d.SessionCheckInterval},
		), newServer(
			sendServer,
			d,
			transport.ServerOptions{
				HelloTimeout: d.HelloTimeout,
				CommandQueue: d.CommandQueue,
				Limits:       d.Limits,
				Observer:     d.Observer,
				Logger:       d.Logger,
				Panics:       recorder,
				Traces:       d.Traces,
				Origins:      d.CORSOrigins,
			},
		)
}

// newHarness runs the server over a fake world and waits until it follows the world's stream.
func newHarness(t *testing.T, opts ...func(*deps)) *harness {
	t.Helper()
	return newHarnessOn(t, newFakeWorld(), opts...)
}

func newHarnessOn(t *testing.T, fw *fakeWorld, opts ...func(*deps)) *harness {
	t.Helper()
	obs := newFakeObserver()
	acc := newFakeAccount()
	d := deps{
		ID:                   nodeID,
		Account:              acc,
		World:                fw,
		Items:                &fakeItems{},
		Social:               newFakeSocial(),
		Pvp:                  newFakePvp(),
		Logger:               slog.New(slog.DiscardHandler),
		Observer:             obs,
		HelloTimeout:         200 * time.Millisecond,
		JoinTimeout:          time.Second, // room for two jittered backoffs: the stream's resubscribe and the join's retries
		CommandQueue:         64,
		Limits:               shippedLimits(),
		SessionCheckInterval: time.Minute,
		Traces:               traces,
	}
	for _, o := range opts {
		o(&d)
	}
	streams, handler := d.build()
	client := serve(t, handler)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var itemsUp <-chan struct{}
	if fi, ok := d.Items.(*fakeItems); ok {
		itemsUp = fi.watch()
	}
	go func() { defer close(done); _ = streams.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case <-fw.deliveries.subscribed:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never subscribed to the world")
	}
	if itemsUp != nil {
		select {
		case <-itemsUp:
		case <-time.After(5 * time.Second):
			t.Fatal("the server never subscribed to the item module")
		}
	}
	return &harness{http: client, world: fw, account: acc, obs: obs, streams: streams}
}

// client speaks one subprotocol: binary frames, or protojson text frames as finga.v1.json.
type client struct {
	t     *testing.T
	c     *websocket.Conn
	codec wsconn.Codec
	frame websocket.MessageType
}

func (h *harness) dial(t *testing.T) *client {
	t.Helper()
	return h.dialAs(t, protocol.SubprotocolProto)
}

func (h *harness) dialAs(t *testing.T, subprotocol string) *client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(
		ctx,
		serverURL,
		&websocket.DialOptions{HTTPClient: h.http, Subprotocols: []string{subprotocol}},
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	if c.Subprotocol() != subprotocol {
		t.Fatalf("the server chose %q, want %q", c.Subprotocol(), subprotocol)
	}
	if subprotocol == protocol.SubprotocolJSON {
		return &client{t: t, c: c, codec: protocol.ClientCodec(wsconn.JSON), frame: websocket.MessageText}
	}
	return &client{t: t, c: c, codec: protocol.ClientCodec(wsconn.Binary), frame: websocket.MessageBinary}
}

func (c *client) send(m wsconn.Message) {
	c.t.Helper()
	b, err := c.codec.Encode(m)
	if err != nil {
		c.t.Fatal(err)
	}
	c.sendRaw(b)
}

func (c *client) sendRaw(b []byte) {
	c.t.Helper()
	if err := c.c.Write(context.Background(), c.frame, b); err != nil {
		c.t.Fatal(err)
	}
}

// read returns the next message, or the close status when the server closed.
func (c *client) read() (wsconn.Message, websocket.StatusCode) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	frame, data, err := c.c.Read(ctx)
	if err != nil {
		status := websocket.CloseStatus(err)
		if status == -1 {
			c.t.Fatalf("read: %v", err)
		}
		return wsconn.Message{}, status
	}
	if frame != c.frame {
		c.t.Fatalf("a %v frame on a %s connection", frame, c.c.Subprotocol())
	}
	m, err := c.codec.Decode(data)
	if err != nil {
		c.t.Fatalf("decode %q: %v", data, err)
	}
	return m, -1
}

func (c *client) expect(msgType string) wsconn.Message {
	c.t.Helper()
	for {
		m, status := c.read()
		if status != -1 {
			c.t.Fatalf("closed with %d while waiting for %s", status, msgType)
		}
		if m.Type == msgType {
			return m
		}
	}
}

// expectEach reads until one of each type has come, in whatever order, skipping the rest: a join's Snapshot comes on the world's stream and its PartyState on social's, in no set order.
func (c *client) expectEach(types ...string) map[string]wsconn.Message {
	c.t.Helper()
	got := map[string]wsconn.Message{}
	for len(got) < len(types) {
		m, status := c.read()
		if status != -1 {
			c.t.Fatalf("closed with %d while waiting for %v", status, types)
		}
		if _, seen := got[m.Type]; !seen && slices.Contains(types, m.Type) {
			got[m.Type] = m
		}
	}
	return got
}

func (c *client) hello(token string, charID kernel.CharacterID) {
	c.t.Helper()
	c.send(
		wsconn.Message{
			Data: &clientv1.Hello{Token: token, ProtocolVersion: protocol.Version, CharacterId: charID.String()},
		},
	)
}

func (c *client) expectKick(reason clientv1.KickReason) {
	c.t.Helper()
	m := c.expect("Kicked")
	if got := m.Data.(*clientv1.Kicked).GetReason(); got != reason {
		c.t.Fatalf("kicked for %s, want %s", got, reason)
	}
	if _, status := c.read(); status != websocket.StatusCode(wsconn.CloseKicked) {
		c.t.Fatalf("close status %d after Kicked", status)
	}
}

func TestHelloHappyPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		w := c.expect("Welcome")
		welcome := w.Data.(*clientv1.Welcome)
		if welcome.GetCharacter().GetId() != aylaID.String() || welcome.GetCharacter().GetName() != "Ayla" ||
			welcome.GetCharacter().GetMaxHp() != 204 ||
			welcome.GetMapId() != "town" ||
			welcome.ServerTime == 0 ||
			welcome.GetTickRateHz() != 30 {
			t.Fatalf("welcome %+v", welcome)
		}
		s := c.expect("Snapshot")
		snap := s.Data.(*clientv1.Snapshot)
		if s.Tick != 1 || len(snap.Players) != 1 || snap.Players[0].GetId() != aylaID.String() ||
			snap.Players[0].X != 13 ||
			snap.Players[0].Z != 2 {
			t.Fatalf("snapshot %+v (tick %d)", snap, s.Tick)
		}
		joined := h.world.joins()
		if len(joined) != 1 || joined[0].p.Character != aylaID || joined[0].account != alice ||
			joined[0].node != nodeID ||
			joined[0].p.Conn != connectionOf(h.world, aylaID) {
			t.Fatalf("joined %+v", joined)
		}
		if welcome.GetCharacter().GetStats().GetStr() != 12 {
			t.Fatalf("welcome character %+v", welcome.Character)
		}
		online := h.obs.onlineAfter(t, 1)
		h.obs.mu.Lock()
		defer h.obs.mu.Unlock()
		if online != 1 || h.obs.in["Hello"] != 1 || h.obs.out["Welcome"] != 1 || h.obs.out["Snapshot"] != 1 {
			t.Fatalf("online %d, in %v, out %v", online, h.obs.in, h.obs.out)
		}
	})
}

func TestNoHelloInTimeClosesTheConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		start := time.Now()
		_, status := c.read()
		if status != websocket.StatusCode(wsconn.CloseKicked) {
			t.Fatalf("status %d", status)
		}
		if waited := time.Since(start); waited != 200*time.Millisecond {
			t.Fatalf("closed after %v, want the Hello timeout of 200 ms", waited)
		}
		if len(h.world.joins()) != 0 {
			t.Fatal("joined without Hello")
		}
	})
}

func TestHelloFailures(t *testing.T) {
	tests := []struct {
		name   string
		hello  *clientv1.Hello
		reason clientv1.KickReason
	}{
		{
			"a bad token",
			&clientv1.Hello{Token: "nope", ProtocolVersion: protocol.Version, CharacterId: aylaID.String()},
			clientv1.KickReason_KICK_REASON_UNAUTHENTICATED,
		},
		{
			"someone else's character",
			&clientv1.Hello{Token: tokenAlice, ProtocolVersion: protocol.Version, CharacterId: brunoID.String()},
			clientv1.KickReason_KICK_REASON_UNAUTHENTICATED,
		},
		{
			"an unknown character",
			&clientv1.Hello{
				Token:           tokenAlice,
				ProtocolVersion: protocol.Version,
				CharacterId:     kernel.NewCharacterID().String(),
			},
			clientv1.KickReason_KICK_REASON_UNAUTHENTICATED,
		},
		{
			"a malformed character ID",
			&clientv1.Hello{Token: tokenAlice, ProtocolVersion: protocol.Version, CharacterId: "ayla"},
			clientv1.KickReason_KICK_REASON_UNAUTHENTICATED,
		},
		{
			"an old protocol version",
			&clientv1.Hello{Token: tokenAlice, ProtocolVersion: protocol.Version - 1, CharacterId: aylaID.String()},
			clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL,
		},
		{
			"a future protocol version",
			&clientv1.Hello{Token: tokenAlice, ProtocolVersion: protocol.Version + 1, CharacterId: aylaID.String()},
			clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t)
				c := h.dial(t)
				c.send(wsconn.Message{Data: tt.hello})
				c.expectKick(tt.reason)
				if len(h.world.joins()) != 0 {
					t.Fatal("joined after a failed Hello")
				}
				h.obs.mu.Lock()
				defer h.obs.mu.Unlock()
				if h.obs.online != 0 {
					t.Fatalf("players online %d after a failed Hello", h.obs.online)
				}
			})
		})
	}
	for _, tt := range []struct {
		name string
		err  error
	}{
		// Internal, not unauthenticated (which would log the client out), so it reconnects.
		{"a full instance", refusal(kernel.ErrMapBusy)},
		{"a character on a map the world does not run", refusal(kernel.ErrNoMap)},
		{"a world that cannot answer", errDown},
	} {
		t.Run(tt.name+" closes as internal without a Welcome", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t)
				h.world.joinErr = tt.err
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				if m, status := c.read(); status != websocket.StatusInternalError {
					t.Fatalf("got %+v, status %d", m, status)
				}
			})
		})
	}
}

func TestMessagesBeforeHelloAreRejected(t *testing.T) {
	tests := []struct {
		name string
		msg  wsconn.Message
	}{
		{"an input", wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}}},
		{"a ping", wsconn.Message{Data: &clientv1.Ping{ClientTime: 1}}},
		{"an attack", wsconn.Message{Data: &clientv1.Attack{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t)
				c := h.dial(t)
				c.send(tt.msg)
				if _, status := c.read(); status != websocket.StatusCode(wsconn.CloseKicked) {
					t.Fatalf("status %d", status)
				}
				if h.world.inputCount() != 0 {
					t.Fatal("an input before Hello reached the world")
				}
			})
		})
	}
}

func TestIdentityComesFromTheConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dialAs(t, protocol.SubprotocolJSON)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		// A smuggled character_id is ignored; the input is routed as Ayla's, with its mode and the tick of the mobs her client drew.
		c.sendRaw(
			[]byte(
				`{"seq":5,"input":{"right":true,"walk":true,"view":1234,"character_id":"` + brunoID.String() + `"}}`,
			),
		)
		in := waitFor(t, "the input", h.world.inputList, 1)
		if len(in) != 1 || in[0].p.Character != aylaID || in[0].p.Conn != h.world.joins()[0].p.Conn || in[0].seq != 5 ||
			!in[0].keys.Right ||
			!in[0].keys.Walk ||
			in[0].view != 1234 {
			t.Fatalf("inputs %+v", in)
		}
		part(t, "a second Hello on an active session is refused", func() {
			c.hello(tokenAlice, robinID)
			if _, status := c.read(); status != websocket.StatusCode(wsconn.CloseKicked) {
				t.Fatalf("status %d", status)
			}
		})
	})
}

func TestSecondLoginKicksTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		first := h.dial(t)
		first.hello(tokenAlice, aylaID)
		first.expect("Snapshot")
		second := h.dial(t)
		second.hello(tokenAlice, robinID) // same account, another character
		second.expect("Snapshot")
		first.expectKick(clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE)
		left := waitFor(t, "Ayla's leave", h.world.leaves, 1)
		if left[0].Character != aylaID || left[0].Conn != h.world.joins()[0].p.Conn {
			t.Fatalf("left %+v, want Ayla's, through her connection", left)
		}
		second.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 1}})
		second.expect("Pong")
		// Ayla counted, Robin counted, Ayla's connection closed.
		if online := h.obs.onlineAfter(t, 3); online != 1 {
			t.Fatalf("players online %d, want 1", online)
		}
	})
}

// The exact burst at one instant is checked in package receive, under a fake clock.
func TestRateLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fw := newFakeWorld()
		fw.tickRate = 20
		h := newHarnessOn(t, fw)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		for seq := uint32(1); seq <= 40; seq++ {
			c.send(wsconn.Message{Seq: seq, Data: &clientv1.Input{Right: true}})
		}
		// Commands reach the world in order: once the Attack is in, every input before it was handled.
		c.send(wsconn.Message{Seq: 41, Data: &clientv1.Attack{}})
		waitFor(t, "the attack", h.world.attackList, 1)
		if got := h.world.inputCount(); got < 30 || got >= 40 {
			t.Fatalf("%d inputs forwarded of 40 sent at once, want the burst of 30 and what refilled meanwhile", got)
		}
		part(t, "a limited command with a request ID is answered RATE_LIMITED", func() {
			for i := range 6 {
				c.send(
					wsconn.Message{
						ReqID: fmt.Sprintf("r-%d", i),
						Data: &clientv1.InventoryMove{
							IdempotencyKey: "k",
							ItemId:         kernel.NewItemID().String(),
							Tab:            "use",
							Slot:           int32(i),
						},
					},
				)
			}
			// The refused one is answered at once on the read loop, ahead of the queue: match by request ID.
			codes := map[string]int32{} // 0 is ok
			for range 6 {
				m := c.expect("Response")
				r := m.Data.(*clientv1.Response)
				codes[m.ReqID] = r.Code
			}
			if codes["r-5"] != int32(transport.RateLimited.Code) || codes["r-0"] != 0 || len(codes) != 6 {
				t.Fatalf("codes %v", codes)
			}
		})
	})
}

// The input limit follows the world's tick rate, so one input a tick always passes, at any rate.
func TestTheInputLimitFollowsTheTickRate(t *testing.T) {
	for _, hz := range []int{20, 60} {
		t.Run(fmt.Sprintf("%d Hz", hz), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fw := newFakeWorld()
				fw.tickRate = hz
				h := newHarnessOn(t, fw)
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				c.expect("Snapshot")
				n := 2 * hz
				for seq := range uint32(n) {
					c.send(wsconn.Message{Seq: seq + 1, Data: &clientv1.Input{Right: true}})
					time.Sleep(time.Second / time.Duration(hz))
				}
				c.send(wsconn.Message{Data: &clientv1.Attack{}})
				waitFor(t, "the attack", h.world.attackList, 1)
				if got := h.world.inputCount(); got != n {
					t.Fatalf("%d of %d inputs, one a tick, reached the world", got, n)
				}
			})
		})
	}
}

func TestWorldEventsReachTheClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.delta(aylaID, 9, 3, world.Part{
			Players: []world.PlayerView{
				{
					ID:    robinID,
					Name:  "Robin",
					Class: "bowman",
					Level: 2,
					HP:    100,
					MaxHP: 105,
					State: sim.State{X: 10, Y: 0.5, Z: 20, VX: 5, HX: -1, OnGround: true},
				},
			},
			Removed: []kernel.CharacterID{brunoID},
		}, 6)
		m := c.expect("Delta")
		d := m.Data.(*clientv1.Delta)
		if m.Tick != 9 || d.AckSeq != 3 || d.Energy == nil || d.GetEnergy() != 6 || len(d.Players) != 1 ||
			d.Players[0].GetId() != robinID.String() ||
			d.Players[0].GetVx() != 5 ||
			d.Players[0].GetZ() != 20 ||
			d.Players[0].GetHx() != -1 ||
			!d.Players[0].OnGround ||
			d.RemovedPlayers[0] != brunoID.String() {
			t.Fatalf("delta %+v (tick %d)", d, m.Tick)
		}
		h.world.enter(aylaID, 10, "forest", world.Teleport{MapID: "forest", X: 2, Z: 1, Yaw: -0.5})
		mc := c.expect("MapChange")
		if mc.Data.(*clientv1.MapChange).GetMapId() != "forest" {
			t.Fatalf("map change %+v", mc.Data)
		}
	})
}

// A frame shared by two players carries each one's pouches to that player alone.
func TestAPouchReachesOnlyItsOwnersDelta(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		ayla, bruno := h.dial(t), h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Snapshot")
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")
		mine := world.Pouches{
			Changed: []world.PouchView{
				{ID: 3, Kind: world.PouchSmall, Items: []world.PouchItem{{ID: 1, Template: "slime_gel", Quantity: 1}}},
			},
			Gone: []uint64{2},
		}
		h.world.frame(
			12,
			world.Frame{Parts: []world.Part{{RemovedMobs: []uint64{7}}}},
			world.Recipient{Character: aylaID, Parts: []int{0}, Pouches: mine},
			world.Recipient{Character: brunoID, Parts: []int{0}},
		)
		if d := ayla.expect("Delta").Data.(*clientv1.Delta); len(d.Pouches) != 1 || len(d.PouchesGone) != 1 ||
			!slices.Equal(d.RemovedMobs, []uint32{7}) {
			t.Fatalf("Ayla's delta %+v, want her pouch, its gone one, and the shared frame", d)
		}
		if d := bruno.expect("Delta").Data.(*clientv1.Delta); len(d.Pouches) != 0 || len(d.PouchesGone) != 0 ||
			!slices.Equal(d.RemovedMobs, []uint32{7}) {
			t.Fatalf("Bruno's delta %+v, want the shared frame and none of Ayla's pouches", d)
		}
	})
}

func TestCloseLeavesTheMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		_ = c.c.Close(websocket.StatusNormalClosure, "bye")
		left := waitFor(t, "the leave", h.world.leaves, 1)
		if p := left[0]; p.Character != aylaID || p.Conn != h.world.joins()[0].p.Conn {
			t.Fatalf("left %+v", left)
		}
		synctest.Wait()
		h.obs.mu.Lock()
		defer h.obs.mu.Unlock()
		if h.obs.online != 0 {
			t.Fatalf("players online %d after close", h.obs.online)
		}
	})
}

// Deliveries already on their way to a connection that closed are not taken for a ghost's: its close leaves once, as a drop, which a match holds a while.
func TestACloseLeavesTheMapOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.joined(t)
		_ = c.c.Close(websocket.StatusNormalClosure, "bye")
		waitFor(t, "the leave", h.world.leaves, 1)
		if drops := h.world.dropList(); len(drops) != 1 {
			t.Fatalf("drops %v, want the close's leave a drop", drops)
		}
		for range 3 {
			h.world.delta(aylaID, 9, 0, world.Part{})
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if left := h.world.leaves(); len(left) != 1 {
			t.Fatalf("leaves %v, want the close's one", left)
		}
	})
}

// waitFor lets every goroutine run until it blocks, then expects at least n of what get lists.
func waitFor[T any](t *testing.T, what string, get func() []T, n int) []T {
	t.Helper()
	synctest.Wait()
	got := get()
	if len(got) < n {
		t.Fatalf("waiting for %s: have %d of %d", what, len(got), n)
	}
	return got
}

// part runs one named step of a test whose steps share a harness; a bubble cannot run subtests.
func part(t *testing.T, name string, f func()) {
	t.Helper()
	t.Log(name)
	f()
}

func TestARefusedCommandAnswersWithAResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		soc := newFakeSocial()
		soc.err = refusal(kernel.ErrNoParty)
		h := newHarness(t, func(d *deps) { d.Social = soc })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		c.send(wsconn.Message{ReqID: "r-1", Data: &clientv1.PartyLeave{}})
		m := c.expect("Response")
		if m.ReqID != "r-1" || m.Data.(*clientv1.Response).GetOk() ||
			m.Data.(*clientv1.Response).Code != int32(pubOf(kernel.ErrNoParty).Code) {
			t.Fatalf("response %+v", m)
		}
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Attack{}}) // no request ID: silently ignored
		c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 1}})
		c.expect("Pong")
	})
}

// Each command is counted under its type and the code it ended with: OK, a refusal's name, or Internal for a panic; and it runs under its type as the operation.
func TestEachCommandIsMeasuredByItsTypeAndCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		soc := newFakeSocial()
		soc.err = refusal(kernel.ErrNoParty)
		h := newHarness(t, func(d *deps) {
			d.Social = soc
			d.Items = panickingItems{&fakeItems{}}
		})
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		c.send(wsconn.Message{ReqID: "r-1", Data: &clientv1.PartyLeave{}})
		c.expect("Response")
		c.send(wsconn.Message{ReqID: "r-2", Data: &clientv1.InventoryDiscard{
			IdempotencyKey: "k", ItemId: kernel.NewItemID().String(), Quantity: 1,
		}})
		c.expect("Response")
		synctest.Wait()
		want := []string{
			"Hello OK",
			"PartyLeave " + pubOf(kernel.ErrNoParty).Name,
			"InventoryDiscard " + transport.Internal.Name,
		}
		if got := h.obs.commandsEnded(); !slices.Equal(got, want) {
			t.Fatalf("commands ended %q, want %q", got, want)
		}
		soc.mu.Lock()
		defer soc.mu.Unlock()
		if soc.leaveOperation != "PartyLeave" {
			t.Fatalf("PartyLeave's call ran under the operation %q", soc.leaveOperation)
		}
	})
}

func TestOriginCheckAppliesToTheServer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, func(d *deps) { d.CORSOrigins = []string{"http://localhost:5173"} })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, res, err := websocket.Dial(
			ctx,
			serverURL,
			&websocket.DialOptions{
				HTTPClient: h.http,
				HTTPHeader: http.Header{"Origin": []string{"http://evil.example"}},
			},
		)
		if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
			t.Fatalf("err %v res %v", err, res)
		}
	})
}

func TestTheJSONSubprotocolSpeaksProtojsonInTextFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dialAs(t, protocol.SubprotocolJSON)
		c.sendRaw(
			fmt.Appendf(
				nil,
				`{"hello":{"token":%q,"protocol_version":%d,"character_id":%q}}`,
				tokenAlice,
				protocol.Version,
				aylaID,
			),
		)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		frame, data, err := c.c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var env struct {
			Welcome *struct {
				MapID     string `json:"map_id"`
				Character struct {
					MaxHP int `json:"max_hp"`
				} `json:"character"`
			} `json:"welcome"`
		}
		if err := json.Unmarshal(
			data,
			&env,
		); err != nil || frame != websocket.MessageText || env.Welcome == nil || env.Welcome.MapID != "town" ||
			env.Welcome.Character.MaxHP != 204 {
			t.Fatalf("a %v frame %s (%v), want Welcome as protojson text with the .proto field names", frame, data, err)
		}
	})
}

func TestAClientWithoutAKnownSubprotocolIsClosedAsAPolicyViolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, asked := range [][]string{nil, {"finga.v0.json"}} {
			c, _, err := websocket.Dial(ctx, serverURL, &websocket.DialOptions{HTTPClient: h.http, Subprotocols: asked})
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = c.Read(ctx)
			if ce, ok := errors.AsType[websocket.CloseError](
				err,
			); !ok || ce.Code != websocket.StatusCode(wsconn.CloseNoSubprotocol) ||
				!strings.Contains(ce.Reason, protocol.SubprotocolProto) {
				t.Fatalf(
					"asking for %v: read %v, want a %d close naming %s",
					asked,
					err,
					wsconn.CloseNoSubprotocol,
					protocol.SubprotocolProto,
				)
			}
			_ = c.CloseNow()
		}
		h.obs.mu.Lock()
		defer h.obs.mu.Unlock()
		if len(h.obs.in) != 0 || len(h.obs.out) != 0 {
			t.Fatalf("in %v, out %v: a connection without a codec reached the handler", h.obs.in, h.obs.out)
		}
	})
}

func TestAttackIsRoutedAsTheSenderWithItsAimAndLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		c.send(wsconn.Message{Seq: 3, Data: &clientv1.Attack{Aim: 1.25, Target: "m:42"}})
		attacks := waitFor(t, "the attack", h.world.attackList, 1)
		if len(attacks) != 1 || attacks[0].p.Character != aylaID || attacks[0].p.Conn != h.world.joins()[0].p.Conn ||
			attacks[0].aim != 1.25 ||
			attacks[0].target != (world.EntityRef{Mob: 42}) {
			t.Fatalf("attacks %+v", attacks)
		}
		for _, bad := range []string{"m:0", "m:x", "p:not-an-id", "42"} {
			c.send(wsconn.Message{Seq: 4, Data: &clientv1.Attack{Target: bad}}) // refused: none reaches the world
		}
		c.send(wsconn.Message{Seq: 5, Data: &clientv1.Attack{Aim: 0.5, Target: "p:" + robinID.String()}})
		c.send(wsconn.Message{Seq: 6, Data: &clientv1.Attack{Aim: 0.25}})
		attacks = waitFor(t, "the player's and the unlocked attacks", h.world.attackList, 3)
		if len(attacks) != 3 || attacks[1].target != (world.EntityRef{Player: robinID}) ||
			attacks[2].target != (world.EntityRef{}) {
			t.Fatalf("attacks after the malformed locks, a player's and none %+v", attacks)
		}
	})
}

func TestCombatEventsReachTheClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.push(
			aylaID,
			5,
			world.Damage{
				Source: world.EntityRef{Player: aylaID},
				Target: world.EntityRef{Mob: 7},
				Amount: 21,
				Crit:   true,
			},
		)
		m := c.expect("Damage")
		d := m.Data.(*clientv1.Damage)
		if d.Source != "p:"+aylaID.String() || d.Target != "m:7" || d.Amount != 21 || !d.Crit || m.Tick != 5 {
			t.Fatalf("damage %+v", d)
		}
		h.world.push(
			aylaID,
			6,
			world.Damage{Source: world.EntityRef{Mob: 7}, Target: world.EntityRef{Player: aylaID}, Miss: true},
		)
		if d := c.expect("Damage").Data.(*clientv1.Damage); d.Source != "m:7" || !d.Miss {
			t.Fatalf("damage %+v", d)
		}
		h.world.push(aylaID, 7, world.SkillUsed{Caster: aylaID, Skill: "strike", Stage: 1, Aim: -1.5})
		if u := c.expect("SkillUsed").Data.(*clientv1.SkillUsed); u.GetCaster() != aylaID.String() ||
			u.GetSkill() != "strike" ||
			u.GetStage() != 1 ||
			u.GetAim() != -1.5 {
			t.Fatalf("skill used %+v", u)
		}
		h.world.push(aylaID, 7, world.AttackUsed{Attacker: aylaID, Length: 18, Aim: 1.5})
		if a := c.expect("AttackUsed").Data.(*clientv1.AttackUsed); a.GetAttacker() != aylaID.String() ||
			a.GetAim() != 1.5 ||
			a.GetLengthTicks() != 18 {
			t.Fatalf("attack used %+v", a)
		}
		h.world.push(aylaID, 7, world.MobAttacked{Mob: 7, Attack: 1, Yaw: -1.5, ToX: 13.625, ToY: 0.5, ToZ: 3.25})
		if a := c.expect("MobAttacked").Data.(*clientv1.MobAttacked); a.GetMob() != 7 || a.GetAttack() != 1 ||
			a.GetYaw() != -1.5 ||
			a.GetToX() != 13.625 ||
			a.GetToY() != 0.5 ||
			a.GetToZ() != 3.25 {
			t.Fatalf("mob attacked %+v", a)
		}
		h.world.push(
			aylaID,
			8,
			world.TeleportCancelled{Reason: world.TeleportHit},
		)
		if m := c.expect(
			"TeleportCancelled",
		); m.Data.(*clientv1.TeleportCancelled).GetReason() != clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_HIT ||
			m.Tick != 8 {
			t.Fatalf("teleport cancelled %+v, want HIT on tick 8", m)
		}
		h.world.push(aylaID, 7, world.FieldBoss{Mob: 9, Type: "king_slime"})
		if b := c.expect("FieldBoss").Data.(*clientv1.FieldBoss); b.GetMobId() != 9 || b.GetType() != "king_slime" {
			t.Fatalf("field boss %+v", b)
		}
		h.world.push(aylaID, 7, world.FieldBossGone{Mob: 9, Type: "king_slime", BackIn: 300 * time.Second})
		if g := c.expect("FieldBossGone").Data.(*clientv1.FieldBossGone); g.GetMobId() != 9 ||
			g.GetType() != "king_slime" ||
			g.GetBackInMs() != 300000 {
			t.Fatalf("field boss gone %+v", g)
		}
		h.world.push(aylaID, 7, world.Died{ID: aylaID, X: 1, Y: 2})
		if d := c.expect("Died").Data.(*clientv1.Died); d.GetCharacterId() != aylaID.String() || d.X != 1 {
			t.Fatalf("died %+v", d)
		}
		h.world.push(
			aylaID,
			8,
			world.Respawned{ID: aylaID, MapID: "town", X: 13, Z: 2, Yaw: 1.5, HP: 102},
		)
		if r := c.expect("Respawned").Data.(*clientv1.Respawned); r.GetMapId() != "town" || r.GetHp() != 102 {
			t.Fatalf("respawned %+v", r)
		}
		h.world.push(aylaID, 9, world.ExpGained{Amount: 5, Exp: 15})
		if e := c.expect("ExpGained").Data.(*clientv1.ExpGained); e.Amount != 5 || e.Exp != 15 {
			t.Fatalf("exp %+v", e)
		}
		h.world.push(
			aylaID,
			10,
			world.LevelUp{
				ID:    aylaID,
				Name:  "Ayla",
				Class: "warrior",
				Level: 2,
				Exp:   3,
				Stats: gamedata.Stats{STR: 15, VIT: 12},
				HP:    252,
				MaxHP: 252,
			},
		)
		lu := c.expect("LevelUp").Data.(*clientv1.LevelUp)
		if lu.GetCharacter().GetLevel() != 2 || lu.GetCharacter().GetMaxHp() != 252 ||
			lu.GetCharacter().GetStats().GetStr() != 15 ||
			lu.GetCharacter().GetName() != "Ayla" {
			t.Fatalf("level-up %+v", lu)
		}
		h.world.delta(aylaID, 11, 0, world.Part{
			Mobs: []world.MobView{
				{ID: 7, Type: "green_slime", X: 9.375, Z: 4, Yaw: -1.5, HP: 9, MaxHP: 30},
			},
			RemovedMobs: []uint64{6},
		})
		dl := c.expect("Delta").Data.(*clientv1.Delta)
		if len(dl.Mobs) != 1 || dl.Mobs[0].Type != "green_slime" || dl.Mobs[0].GetHp() != 9 ||
			len(dl.RemovedMobs) != 1 ||
			dl.RemovedMobs[0] != 6 {
			t.Fatalf("delta %+v", dl)
		}
	})
}

func TestCommandsAfterATeleportStillCarryTheConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.enter(aylaID, 3, "forest", world.Teleport{MapID: "forest", X: 2, Z: 1, Yaw: -0.5})
		c.expect("MapChange")
		c.send(wsconn.Message{Seq: 9, Data: &clientv1.Input{Left: true}})
		in := waitFor(t, "the input", h.world.inputList, 1)
		if len(in) != 1 || in[0].p.Conn != h.world.joins()[0].p.Conn {
			t.Fatalf("inputs %+v", in)
		}
	})
}

func TestInventoryInWelcomeAndCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		potion := item.Item{ID: kernel.NewItemID(), TemplateID: "red_potion", Tab: "use", Slot: 0, Quantity: 5}
		items := &fakeItems{inventory: []item.Item{potion}, revision: 4}
		h := newHarness(t, func(d *deps) { d.Items = items })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		w := c.expect("Welcome").Data.(*clientv1.Welcome)
		if len(w.Inventory) != 1 || w.Inventory[0].GetItemId() != potion.ID.String() ||
			w.Inventory[0].Template != "red_potion" ||
			w.Inventory[0].Quantity != 5 ||
			w.InventoryRevision != 4 {
			t.Fatalf("welcome inventory %+v at revision %d, want the potion at 4", w.Inventory, w.InventoryRevision)
		}
		c.expect("Snapshot")

		part(
			t,
			"TakeLoot reaches the world with its picks, and its Response answers each, a refusal with its code",
			func() {
				h.world.mu.Lock()
				h.world.taken = []world.PickAnswer{{Pouch: 3, Item: 1}, {Pouch: 3, Item: 2, Err: kernel.ErrEtcTabFull}}
				h.world.mu.Unlock()
				c.send(
					wsconn.Message{
						ReqID: "t-1",
						Data: &clientv1.TakeLoot{
							Picks: []*clientv1.LootPick{{Pouch: 3, Item: 1}, {Pouch: 3, Item: 2}},
						},
					},
				)
				r := c.expect("Response")
				want := &clientv1.Response{Ok: true, Picks: []*clientv1.PickAnswer{
					{
						Pick: &clientv1.LootPick{Pouch: 3, Item: 1},
					},
					{Pick: &clientv1.LootPick{Pouch: 3, Item: 2}, Code: int32(pubOf(kernel.ErrEtcTabFull).Code)},
				}}
				if r.ReqID != "t-1" || !proto.Equal(r.Data.(*clientv1.Response), want) {
					t.Fatalf("response %+v, want %v", r, want)
				}
				if takes := h.world.takeCalls(); len(takes) != 1 ||
					!slices.Equal(takes[0], []world.Pick{{Pouch: 3, Item: 1}, {Pouch: 3, Item: 2}}) {
					t.Fatalf("takes %+v", takes)
				}
				picks := make([]*clientv1.LootPick, failure.MaxPicks+1)
				for k := range picks {
					picks[k] = &clientv1.LootPick{Pouch: 3, Item: uint32(k)}
				}
				c.send(wsconn.Message{ReqID: "t-2", Data: &clientv1.TakeLoot{Picks: picks}})
				if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
					r.Code != int32(transport.MalformedBody.Code) ||
					len(h.world.takeCalls()) != 1 {
					t.Fatalf(
						"a take of %d picks answered %+v; want it refused as malformed before the world",
						len(picks),
						r,
					)
				}
			},
		)
		part(
			t,
			"InventoryMove answers ok and sends the changed slots at their revision, with the connection's identity",
			func() {
				moved := item.Item{ID: potion.ID, TemplateID: "red_potion", Tab: "use", Slot: 3, Quantity: 5}
				items.mu.Lock()
				items.changed, items.revision = []item.Slot{
					{Tab: "use", Slot: 0},
					{Tab: "use", Slot: 3, Item: &moved},
				}, 5
				items.mu.Unlock()
				c.send(
					wsconn.Message{
						ReqID: "r-1",
						Data: &clientv1.InventoryMove{
							IdempotencyKey: "k-1",
							ItemId:         potion.ID.String(),
							Tab:            "use",
							Slot:           3,
						},
					},
				)
				got := c.expectEach(
					"Response",
					"InventoryChanged",
				) // the answer and the item stream's push come in either order
				if r := got["Response"]; r.ReqID != "r-1" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v", r)
				}
				ic := got["InventoryChanged"].Data.(*clientv1.InventoryChanged)
				if len(ic.Slots) != 2 || ic.Slots[0].Item != nil || ic.Slots[1].Slot != 3 ||
					ic.Slots[1].GetItem().GetQuantity() != 5 ||
					ic.Revision != 5 {
					t.Fatalf("inventory changed %+v, want both slots at revision 5", ic)
				}
				items.mu.Lock()
				defer items.mu.Unlock()
				mv := items.moves
				if len(mv) != 1 || mv[0].req.Key != "k-1" || mv[0].req.Slot != 3 || mv[0].req.Tab != "use" ||
					mv[0].req.ItemID != potion.ID ||
					mv[0].actor.Character != aylaID ||
					mv[0].actor.Account != alice {
					t.Fatalf("moves %+v", mv)
				}
			},
		)
		part(t, "InventoryDiscard maps a rule error to the Response code", func() {
			items.err = refusal(kernel.ErrBadQuantity)
			c.send(
				wsconn.Message{
					ReqID: "r-2",
					Data:  &clientv1.InventoryDiscard{IdempotencyKey: "k-2", ItemId: potion.ID.String(), Quantity: 9},
				},
			)
			r := c.expect("Response").Data.(*clientv1.Response)
			if r.GetOk() || r.Code != int32(pubOf(kernel.ErrBadQuantity).Code) {
				t.Fatalf("response %+v", r)
			}
			items.err = nil
		})
		part(t, "a malformed item ID is BAD_ID without reaching the item module", func() {
			before := len(items.discards)
			c.send(
				wsconn.Message{
					ReqID: "r-3",
					Data:  &clientv1.InventoryDiscard{IdempotencyKey: "k-3", ItemId: "nope", Quantity: 1},
				},
			)
			r := c.expect("Response").Data.(*clientv1.Response)
			if r.GetOk() || r.Code != int32(transport.BadID.Code) {
				t.Fatalf("response %+v", r)
			}
			if len(items.discards) != before {
				t.Fatal("the item module was called")
			}
		})
		part(
			t,
			"InventoryDiscardMany passes every item under one key and sends the emptied slots; a bad batch is BAD_ITEM_BATCH",
			func() {
				other := kernel.NewItemID()
				items.mu.Lock()
				items.changed, items.revision = []item.Slot{{Tab: "use", Slot: 3}, {Tab: "etc", Slot: 0}}, 6
				items.mu.Unlock()
				c.send(
					wsconn.Message{
						ReqID: "r-4",
						Data: &clientv1.InventoryDiscardMany{
							IdempotencyKey: "k-4",
							ItemIds:        []string{potion.ID.String(), other.String()},
						},
					},
				)
				got := c.expectEach("Response", "InventoryChanged")
				if r := got["Response"]; r.ReqID != "r-4" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v", r)
				}
				if ic := got["InventoryChanged"].Data.(*clientv1.InventoryChanged); len(ic.Slots) != 2 ||
					ic.Slots[0].Item != nil ||
					ic.Slots[1].Item != nil ||
					ic.Revision != 6 {
					t.Fatalf("inventory changed %+v, want both slots emptied at revision 6", ic)
				}
				items.mu.Lock()
				dm := items.discardMany
				items.mu.Unlock()
				if len(dm) != 1 || dm[0].req.Key != "k-4" ||
					!slices.Equal(dm[0].req.ItemIDs, []kernel.ItemID{potion.ID, other}) ||
					dm[0].actor.Character != aylaID {
					t.Fatalf("discard many %+v", dm)
				}
				items.err = refusal(kernel.ErrBadBatchSize)
				c.send(wsconn.Message{ReqID: "r-5", Data: &clientv1.InventoryDiscardMany{IdempotencyKey: "k-5"}})
				if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
					r.Code != int32(pubOf(kernel.ErrBadBatchSize).Code) {
					t.Fatalf("response %+v", r)
				}
				items.err = nil
			},
		)
		part(t, "the player's own pouches, and what became of their items, reach the client", func() {
			sword := &progression.ItemStats{PhysicalAttack: 17}
			h.world.frame(12, world.Frame{}, world.Recipient{Character: aylaID, Pouches: world.Pouches{
				Changed: []world.PouchView{
					{ID: 3, Kind: world.PouchBox, X: 10, Y: 1, Z: 20, GoneIn: 2 * time.Minute, Items: []world.PouchItem{
						{
							ID:       1,
							Template: "slime_gel",
							Quantity: 2,
						},
						{ID: 2, Template: "iron_sword", Quantity: 1, Stats: sword},
					}},
				},
				Gone: []uint64{2},
			}})
			d := c.expect("Delta").Data.(*clientv1.Delta)
			want := &clientv1.PouchView{
				Id:       3,
				Kind:     clientv1.PouchKind_POUCH_KIND_BOX,
				X:        10,
				Y:        1,
				Z:        20,
				GoneInMs: 120000,
				Items: []*clientv1.PouchItem{
					{
						Item:     1,
						Template: "slime_gel",
						Quantity: 2,
					},
					{Item: 2, Template: "iron_sword", Quantity: 1, Stats: &clientv1.ItemStats{PhysicalAttack: 17}},
				},
			}
			if len(d.Pouches) != 1 || !proto.Equal(d.Pouches[0], want) || !slices.Equal(d.PouchesGone, []uint32{2}) {
				t.Fatalf("delta %+v, want the box %v and pouch 2 gone", d, want)
			}
			loot := &clientv1.Loot{
				Kind:      clientv1.LootKind_LOOT_KIND_TAKEN,
				MapId:     "forest",
				PouchId:   1,
				OwnerId:   aylaID.String(),
				OwnerName: "Ayla",
				Items:     []*clientv1.LootItem{{Template: "slime_gel", Quantity: 2}},
			}
			h.world.push(
				aylaID,
				13,
				world.Loot{
					Kind:      world.LootTaken,
					MapID:     "forest",
					Pouch:     1,
					Owner:     aylaID,
					OwnerName: "Ayla",
					Items:     []world.LootItem{{Template: "slime_gel", Quantity: 2}},
				},
			)
			if l := c.expect("Loot"); l.Tick == 0 || !proto.Equal(l.Data.(*clientv1.Loot), loot) {
				t.Fatalf("loot %+v, want %v", l, loot)
			}
			h.world.push(aylaID, 14, world.InventoryChanged{Revision: 6, Slots: []world.Slot{
				{
					Tab:  gamedata.Etc,
					Slot: 1,
					Item: &world.SlotItem{ID: kernel.NewItemID(), Template: "slime_gel", Quantity: 2},
				},
			}})
			ic := c.expect("InventoryChanged").Data.(*clientv1.InventoryChanged)
			if len(ic.Slots) != 1 || ic.Slots[0].GetItem().GetTemplate() != "slime_gel" || ic.Revision != 6 {
				t.Fatalf("inventory changed %+v, want the gel at revision 6", ic)
			}
		})
	})
}

func TestEquipmentInWelcomeAndCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		potion := item.Item{ID: kernel.NewItemID(), TemplateID: "red_potion", Tab: "use", Slot: 0, Quantity: 5}
		leatherCap := item.Item{
			ID:         kernel.NewItemID(),
			TemplateID: "leather_cap",
			Tab:        "equip",
			Slot:       2,
			Quantity:   1,
			Stats:      &progression.ItemStats{PhysicalDefense: 3, MaxHP: 30},
		}
		sword := item.Item{
			ID:         kernel.NewItemID(),
			TemplateID: "wooden_sword",
			Quantity:   1,
			EquipSlot:  "weapon",
			Stats:      &progression.ItemStats{PhysicalAttack: 10},
		}
		items := &fakeItems{inventory: []item.Item{potion, leatherCap, sword}, revision: 4}
		h := newHarness(t, func(d *deps) { d.Items = items })
		h.world.mu.Lock()
		h.world.chars[aylaID].view.Sheet = world.Sheet{
			Primary: gamedata.Stats{STR: 12, VIT: 10},
			Derived: progression.Derived{
				PhysicalAttack:  34.5,
				PhysicalDefense: 5,
				CritRate:        0.05,
				MaxHP:           204,
			},
			DerivedWorn: progression.Derived{PhysicalAttack: 10},
		}
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		w := c.expect("Welcome").Data.(*clientv1.Welcome)
		if len(w.Inventory) != 2 || w.Inventory[1].GetItemId() != leatherCap.ID.String() ||
			w.Inventory[1].GetStats().GetMaxHp() != 30 ||
			w.Inventory[0].GetStats() != nil {
			t.Fatalf("welcome inventory %+v; want the potion with no stats, the cap with its roll", w.Inventory)
		}
		if len(w.Equipment) != 1 || w.Equipment[0].GetEquipSlot() != "weapon" ||
			w.Equipment[0].GetItem().GetItemId() != sword.ID.String() ||
			w.Equipment[0].GetItem().GetStats().GetPhysicalAttack() != 10 ||
			w.Equipment[0].GetItem().GetTab() != "" {
			t.Fatalf("welcome equipment %+v; want the sword in the weapon slot with its roll", w.Equipment)
		}
		if s := w.GetCharacter().
			GetSheet(); s.GetPrimary().GetStr() != 12 || s.GetPrimary().GetVit() != 10 || s.GetDerived().GetPhysicalAttack() != 34.5 || s.GetDerived().GetCritRate() != 0.05 || s.GetDerived().GetMaxHp() != 204 ||
			s.GetDerivedWorn().GetPhysicalAttack() != 10 {
			t.Fatalf("welcome sheet %+v", s)
		}
		c.expect("Snapshot")

		part(t, "Equip goes to the world as the sender, answering once it applied", func() {
			c.send(
				wsconn.Message{
					ReqID: "e-1",
					Data:  &clientv1.Equip{IdempotencyKey: "k-1", ItemId: leatherCap.ID.String()},
				},
			)
			if r := c.expect("Response"); r.ReqID != "e-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v", r)
			}
			equips, _ := h.world.equipCalls()
			if len(equips) != 1 || equips[0].p.Character != aylaID ||
				equips[0].p.Conn != connectionOf(h.world, aylaID) ||
				equips[0].key != "k-1" ||
				equips[0].item != leatherCap.ID ||
				equips[0].equipSlot != "" {
				t.Fatalf("equips %+v", equips)
			}
		})
		part(t, "the world's InventoryChanged carries the equip slots and rolls, and StatsChanged the sheet", func() {
			h.world.push(aylaID, 20, world.InventoryChanged{
				Revision: 5,
				Slots:    []world.Slot{{Tab: gamedata.Equip, Slot: 2}},
				Equipment: []world.EquipSlot{
					{
						Slot: "hat",
						Item: &world.SlotItem{
							ID:       leatherCap.ID,
							Template: "leather_cap",
							Quantity: 1,
							Stats:    &progression.ItemStats{PhysicalDefense: 3, MaxHP: 30},
						},
					},
				},
			})
			ic := c.expect("InventoryChanged").Data.(*clientv1.InventoryChanged)
			if len(ic.Slots) != 1 || ic.Slots[0].Item != nil || len(ic.Equipment) != 1 ||
				ic.Equipment[0].GetEquipSlot() != "hat" ||
				ic.Equipment[0].GetItem().GetItemId() != leatherCap.ID.String() ||
				ic.Equipment[0].GetItem().GetStats().GetPhysicalDefense() != 3 ||
				ic.Revision != 5 {
				t.Fatalf("inventory changed %+v", ic)
			}
			h.world.push(aylaID, 20, world.StatsChanged{
				Sheet: &world.Sheet{
					Derived:     progression.Derived{PhysicalDefense: 8, MaxHP: 234},
					DerivedWorn: progression.Derived{PhysicalDefense: 3, MaxHP: 30},
				},
				HP:    204,
				MaxHP: 234,
			})
			m := c.expect("StatsChanged")
			sc := m.Data.(*clientv1.StatsChanged)
			if m.Tick != 20 || sc.Hp != 204 || sc.MaxHp != 234 || sc.GetSheet().GetDerived().GetMaxHp() != 234 ||
				sc.GetSheet().GetDerivedWorn().GetPhysicalDefense() != 3 {
				t.Fatalf("stats changed %+v at tick %d", sc, m.Tick)
			}
			// Then the cap comes off into the slot asked for: the item goes back in a tab, the equip slot empties.
			h.world.push(aylaID, 21, world.InventoryChanged{
				Revision: 6,
				Slots: []world.Slot{
					{
						Tab:  gamedata.Equip,
						Slot: 7,
						Item: &world.SlotItem{
							ID:       leatherCap.ID,
							Template: "leather_cap",
							Quantity: 1,
							Stats:    &progression.ItemStats{PhysicalDefense: 3},
						},
					},
				},
				Equipment: []world.EquipSlot{{Slot: "hat"}},
			})
			ic = c.expect("InventoryChanged").Data.(*clientv1.InventoryChanged)
			if len(ic.Equipment) != 1 || ic.Equipment[0].GetEquipSlot() != "hat" || ic.Equipment[0].Item != nil ||
				ic.Slots[0].GetItem().GetStats().GetPhysicalDefense() != 3 {
				t.Fatalf("after unequip %+v; want the hat slot empty and the cap with its roll in the tab", ic)
			}
		})
		part(t, "Unequip carries its equip slot, and the tab slot when one is asked for", func() {
			to := int32(7)
			c.send(
				wsconn.Message{
					ReqID: "u-1",
					Data:  &clientv1.Unequip{IdempotencyKey: "k-2", EquipSlot: "hat", ToSlot: &to},
				},
			)
			c.send(wsconn.Message{ReqID: "u-2", Data: &clientv1.Unequip{IdempotencyKey: "k-3", EquipSlot: "weapon"}})
			for _, req := range []string{"u-1", "u-2"} {
				if r := c.expect("Response"); r.ReqID != req || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to %s", r, req)
				}
			}
			_, unequips := h.world.equipCalls()
			if len(unequips) != 2 || unequips[0].key != "k-2" || unequips[0].equipSlot != "hat" ||
				unequips[0].toSlot == nil ||
				*unequips[0].toSlot != 7 ||
				unequips[1].equipSlot != "weapon" ||
				unequips[1].toSlot != nil ||
				unequips[1].p.Character != aylaID {
				t.Fatalf("unequips %+v", unequips)
			}
		})
		part(t, "a refusal answers the item module's rule, or the world's own", func() {
			for _, tt := range []struct {
				err  error
				msg  proto.Message
				code transport.Public
			}{
				{refusal(kernel.ErrLevelTooLow), &clientv1.Equip{IdempotencyKey: "k-4", ItemId: leatherCap.ID.String()}, pubOf(kernel.ErrLevelTooLow)},
				{refusal(kernel.ErrWrongEquipSlot), &clientv1.Equip{IdempotencyKey: "k-5", ItemId: leatherCap.ID.String(), EquipSlot: "ring_9"}, pubOf(kernel.ErrWrongEquipSlot)},
				{refusal(kernel.ErrNothingWorn), &clientv1.Unequip{IdempotencyKey: "k-6", EquipSlot: "cape"}, pubOf(kernel.ErrNothingWorn)},
				{refusal(kernel.ErrCharacterDead), &clientv1.Unequip{IdempotencyKey: "k-7", EquipSlot: "weapon"}, pubOf(kernel.ErrCharacterDead)},
				{errDown, &clientv1.Equip{IdempotencyKey: "k-8", ItemId: leatherCap.ID.String()}, transport.Unavailable},
			} {
				time.Sleep(time.Second) // under the inventory limit of 5 a second
				h.world.failEquips(tt.err)
				c.send(wsconn.Message{ReqID: "r-" + tt.code.Name, Data: tt.msg})
				if r := c.expect(
					"Response",
				); r.ReqID != "r-"+tt.code.Name || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(tt.code.Code) {
					t.Fatalf("response %+v, want %s", r, tt.code.Name)
				}
			}
			h.world.failEquips(nil)
		})
		part(t, "a malformed item ID is BAD_ID without reaching the world", func() {
			before, _ := h.world.equipCalls()
			c.send(wsconn.Message{ReqID: "r-9", Data: &clientv1.Equip{IdempotencyKey: "k-9", ItemId: "nope"}})
			if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() || r.Code != int32(transport.BadID.Code) {
				t.Fatalf("response %+v", r)
			}
			if after, _ := h.world.equipCalls(); len(after) != len(before) {
				t.Fatal("the world was called")
			}
		})
		part(
			t,
			"Enhance goes to the world as the sender with its blacksmith and level, answering once it applied",
			func() {
				time.Sleep(time.Second)
				c.send(
					wsconn.Message{
						ReqID: "f-1",
						Data: &clientv1.Enhance{
							IdempotencyKey: "k-10",
							NpcId:          "willowbrook_blacksmith",
							ItemId:         sword.ID.String(),
							At:             11,
						},
					},
				)
				if r := c.expect("Response"); r.ReqID != "f-1" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v", r)
				}
				got := h.world.enhanceCalls()
				if len(got) != 1 || got[0].p.Character != aylaID || got[0].npc != "willowbrook_blacksmith" ||
					got[0].key != "k-10" ||
					got[0].item != sword.ID ||
					got[0].at != 11 {
					t.Fatalf("enhances %+v", got)
				}
			},
		)
		part(
			t,
			"a refusal answers the item module's rule, and a malformed item ID is BAD_ID without reaching the world",
			func() {
				for _, tt := range []struct {
					err  error
					code transport.Public
				}{
					{refusal(kernel.ErrEnhanceStale), pubOf(kernel.ErrEnhanceStale)},
					{refusal(kernel.ErrNotAWeapon), pubOf(kernel.ErrNotAWeapon)},
					{refusal(kernel.ErrMaxEnhanced), pubOf(kernel.ErrMaxEnhanced)},
					{refusal(kernel.ErrNotEnoughGold), pubOf(kernel.ErrNotEnoughGold)},
				} {
					time.Sleep(time.Second)
					h.world.failEquips(tt.err)
					c.send(
						wsconn.Message{
							ReqID: "r-" + tt.code.Name,
							Data: &clientv1.Enhance{
								IdempotencyKey: "k-" + tt.code.Name,
								NpcId:          "willowbrook_blacksmith",
								ItemId:         sword.ID.String(),
							},
						},
					)
					if r := c.expect(
						"Response",
					); r.ReqID != "r-"+tt.code.Name || r.Data.(*clientv1.Response).GetOk() ||
						r.Data.(*clientv1.Response).Code != int32(tt.code.Code) {
						t.Fatalf("response %+v, want %s", r, tt.code.Name)
					}
				}
				h.world.failEquips(nil)
				before := len(h.world.enhanceCalls())
				time.Sleep(time.Second)
				c.send(
					wsconn.Message{
						ReqID: "r-bad",
						Data: &clientv1.Enhance{
							IdempotencyKey: "k-bad",
							NpcId:          "willowbrook_blacksmith",
							ItemId:         "nope",
						},
					},
				)
				if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
					r.Code != int32(transport.BadID.Code) ||
					len(h.world.enhanceCalls()) != before {
					t.Fatalf("response %+v, calls %d from %d", r, len(h.world.enhanceCalls()), before)
				}
			},
		)
		part(
			t,
			"a trade's messages go to the world as the sender's acts, and a malformed ID is BAD_ID without reaching it",
			func() {
				trade := uuidv7.New()
				other := kernel.NewCharacterID()
				for k, m := range []struct {
					data any
					want world.TradeAct
				}{
					{&clientv1.TradeInvite{TargetId: other.String()}, world.TradeAct{Kind: world.TradeInvite, Target: other}},
					{&clientv1.TradeRespond{TradeId: trade.String(), Accept: true}, world.TradeAct{Kind: world.TradeRespond, Trade: trade, Accept: true}},
					{&clientv1.TradeOffer{TradeId: trade.String(), Items: []*clientv1.TradeOfferItem{{ItemId: sword.ID.String(), Quantity: 2}}, Gold: 50}, world.TradeAct{Kind: world.TradeSet, Trade: trade, Items: []world.TradeAsk{{Item: sword.ID, Quantity: 2}}, Gold: 50}},
					{&clientv1.TradeLock{TradeId: trade.String()}, world.TradeAct{Kind: world.TradeLock, Trade: trade}},
					{&clientv1.TradeConfirm{TradeId: trade.String()}, world.TradeAct{Kind: world.TradeConfirm, Trade: trade}},
					{&clientv1.TradeCancel{TradeId: trade.String()}, world.TradeAct{Kind: world.TradeCancel, Trade: trade}},
				} {
					time.Sleep(time.Second)
					c.send(wsconn.Message{ReqID: "t-" + strconv.Itoa(k), Data: m.data})
					if r := c.expect("Response").Data.(*clientv1.Response); !r.GetOk() {
						t.Fatalf("trade message %d: %+v", k, r)
					}
					if got := h.world.tradeActs(); len(got) != k+1 || !reflect.DeepEqual(got[k], m.want) {
						t.Fatalf("trade acts %+v; want %+v last", got, m.want)
					}
				}
				before := len(h.world.tradeActs())
				time.Sleep(time.Second)
				c.send(wsconn.Message{ReqID: "t-bad", Data: &clientv1.TradeLock{TradeId: "nope"}})
				if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
					len(h.world.tradeActs()) != before {
					t.Fatalf("a malformed trade id: %+v, acts %d from %d", r, len(h.world.tradeActs()), before)
				}
			},
		)
		part(t, "a trade's events reach the client with both sides, their items and gold", func() {
			trade := uuidv7.New()
			h.world.push(
				aylaID,
				40,
				world.TradeInvited{Trade: trade, From: brunoID, Name: "Bob", Expires: 900},
			)
			if e := c.expect("TradeInvited").Data.(*clientv1.TradeInvited); e.GetTradeId() != trade.String() ||
				e.GetFromId() != brunoID.String() ||
				e.GetFromName() != "Bob" ||
				e.GetExpiresTick() != 900 {
				t.Fatalf("invited %+v", e)
			}
			h.world.push(
				aylaID,
				41,
				world.TradeState{Trade: trade, Open: true, Sides: [2]world.TradeSide{
					{
						Character: brunoID,
						Name:      "Bob",
						Items: []worldmodel.TradeItem{
							{ID: sword.ID, Template: "iron_sword", Quantity: 1, Enhancement: 3},
						},
						Gold:   20,
						Locked: true,
					},
					{Character: aylaID, Name: "Ayla", Confirmed: true},
				}},
			)
			st := c.expect("TradeState").Data.(*clientv1.TradeState)
			if st.GetTradeId() != trade.String() || !st.GetOpen() || len(st.GetSides()) != 2 ||
				st.Sides[0].GetName() != "Bob" ||
				st.Sides[0].GetGold() != 20 ||
				!st.Sides[0].GetLocked() ||
				!st.Sides[1].GetConfirmed() ||
				len(st.Sides[0].Items) != 1 ||
				st.Sides[0].Items[0].GetTemplate() != "iron_sword" ||
				st.Sides[0].Items[0].GetEnhancement() != 3 ||
				st.Sides[0].Items[0].GetTab() != "" {
				t.Fatalf("state %+v", st)
			}
			for _, r := range []struct {
				why  world.TradeEnd
				want clientv1.TradeEnd
			}{{"done", clientv1.TradeEnd_TRADE_END_DONE}, {"cancelled", clientv1.TradeEnd_TRADE_END_CANCELLED}, {"expired", clientv1.TradeEnd_TRADE_END_EXPIRED}, {"combat", clientv1.TradeEnd_TRADE_END_COMBAT}, {"died", clientv1.TradeEnd_TRADE_END_DIED}, {"left", clientv1.TradeEnd_TRADE_END_LEFT}, {"apart", clientv1.TradeEnd_TRADE_END_APART}} {
				h.world.push(aylaID, 42, world.TradeEnded{Trade: trade, Reason: r.why})
				if e := c.expect("TradeEnded").Data.(*clientv1.TradeEnded); e.GetReason() != r.want ||
					e.GetTradeId() != trade.String() {
					t.Fatalf("ended %+v; want %v", e, r.want)
				}
			}
		})
		part(
			t,
			"an item offered in a trade is refused by a move, a discard and a wardrobe add as ITEM_HELD, without reaching the item module",
			func() {
				h.world.holdItems(sword.ID)
				defer h.world.holdItems()
				for k, m := range []any{
					&clientv1.InventoryMove{IdempotencyKey: "k-h1", ItemId: sword.ID.String(), Tab: "equip", Slot: 3},
					&clientv1.InventoryDiscard{IdempotencyKey: "k-h2", ItemId: sword.ID.String(), Quantity: 1},
					&clientv1.InventoryDiscardMany{IdempotencyKey: "k-h3", ItemIds: []string{sword.ID.String()}},
					&clientv1.AddToWardrobe{IdempotencyKey: "k-h4", ItemId: sword.ID.String()},
				} {
					time.Sleep(time.Second)
					c.send(wsconn.Message{ReqID: "h-" + strconv.Itoa(k), Data: m})
					if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
						r.Code != int32(pubOf(kernel.ErrItemHeld).Code) {
						t.Fatalf("held item, message %d: %+v", k, r)
					}
				}
			},
		)
		part(t, "the world's Enhanced reaches the client with its chances and rolls", func() {
			roll := 2
			h.world.push(
				aylaID,
				30,
				world.Enhanced{
					Item:        sword.ID,
					Result:      "broken",
					From:        11,
					To:          11,
					Chance:      30,
					Roll:        60,
					BreakChance: 5,
					BreakRoll:   &roll,
				},
			)
			e := c.expect("Enhanced").Data.(*clientv1.Enhanced)
			if e.GetItemId() != sword.ID.String() || e.GetResult() != clientv1.EnhanceResult_ENHANCE_RESULT_BROKEN ||
				e.GetFrom() != 11 ||
				e.GetTo() != 11 ||
				e.GetChance() != 30 ||
				e.GetRoll() != 60 ||
				e.GetBreakChance() != 5 ||
				e.BreakRoll == nil ||
				e.GetBreakRoll() != 2 {
				t.Fatalf("enhanced %+v", e)
			}
			h.world.push(
				aylaID,
				31,
				world.Enhanced{Item: sword.ID, Result: "succeeded", To: 1, Chance: 100, Roll: 7},
			)
			if e := c.expect("Enhanced").Data.(*clientv1.Enhanced); e.GetResult() != clientv1.EnhanceResult_ENHANCE_RESULT_SUCCEEDED ||
				e.BreakRoll != nil ||
				e.GetTo() != 1 {
				t.Fatalf("enhanced %+v; want a success with no break roll", e)
			}
		})
	})
}

func TestUseItemAnswersOnceTheWorldApplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		potion := kernel.NewItemID().String()

		part(t, "UseItem goes to the world as the sender, with the template the client means", func() {
			c.send(
				wsconn.Message{
					ReqID: "p-1",
					Data:  &clientv1.UseItem{IdempotencyKey: "k-1", ItemId: potion, Template: "red_potion"},
				},
			)
			if r := c.expect("Response"); r.ReqID != "p-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v", r)
			}
			uses := h.world.useCalls()
			if len(uses) != 1 || uses[0].p.Character != aylaID || uses[0].p.Conn != connectionOf(h.world, aylaID) ||
				uses[0].key != "k-1" || uses[0].item.String() != potion || uses[0].template != "red_potion" {
				t.Fatalf("uses %+v", uses)
			}
		})
		part(t, "a refusal answers the world's rule, or the item module's", func() {
			for _, tt := range []struct {
				err  error
				code transport.Public
			}{
				{refusal(kernel.ErrHPFull), pubOf(kernel.ErrHPFull)},
				{refusal(kernel.ErrNotUsable), pubOf(kernel.ErrNotUsable)}, // the world's and the item module's: one rule in the kernel
				{refusal(kernel.ErrItemNotFound), pubOf(kernel.ErrItemNotFound)},
				{refusal(kernel.ErrCharacterDead), pubOf(kernel.ErrCharacterDead)},
			} {
				h.world.failUses(tt.err)
				c.send(
					wsconn.Message{
						ReqID: "r-" + tt.code.Name,
						Data: &clientv1.UseItem{
							IdempotencyKey: "k-" + tt.code.Name,
							ItemId:         potion,
							Template:       "red_potion",
						},
					},
				)
				if r := c.expect(
					"Response",
				); r.ReqID != "r-"+tt.code.Name || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(tt.code.Code) {
					t.Fatalf("response %+v, want %s", r, tt.code.Name)
				}
				time.Sleep(time.Second) // under the potion limit of 5 a second
			}
			h.world.failUses(nil)
		})
		part(t, "a malformed item ID is BAD_ID without reaching the world", func() {
			before := len(h.world.useCalls())
			c.send(
				wsconn.Message{
					ReqID: "r-9",
					Data:  &clientv1.UseItem{IdempotencyKey: "k-9", ItemId: "nope", Template: "red_potion"},
				},
			)
			if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() || r.Code != int32(transport.BadID.Code) {
				t.Fatalf("response %+v", r)
			}
			if len(h.world.useCalls()) != before {
				t.Fatal("the world was called")
			}
		})
	})
}

func TestAnUnexpectedCommandErrorIsInternalAndLoggedWithItsCause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		// The item module failed with no rule: in one process the server gets its error, cause and all, and logs it.
		items := &fakeItems{err: fmt.Errorf("discard: %w", errors.New("pq: connection reset"))}
		h := newHarness(t, func(d *deps) {
			d.Items = items
			d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
		})
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		c.send(
			wsconn.Message{
				ReqID: "r-1",
				Data: &clientv1.InventoryDiscard{
					IdempotencyKey: "k",
					ItemId:         kernel.NewItemID().String(),
					Quantity:       1,
				},
			},
		)
		r := c.expect("Response").Data.(*clientv1.Response)
		if r.GetOk() || r.Code != int32(transport.Internal.Code) || strings.Contains(r.String(), "connection reset") {
			t.Fatalf("response %+v; the cause must stay out of it", r)
		}
		got := logs.String()
		if !strings.Contains(got, `"msg":"command failed"`) ||
			!strings.Contains(got, "discard: pq: connection reset") ||
			!strings.Contains(got, `"type":"InventoryDiscard"`) {
			t.Fatalf("log %s, want the message type and the module's error with its cause", got)
		}
	})
}

// An inventory command whose item module never answers is unavailable 3.5 s in, inside the 5 s the server gives it, not internal at that deadline, and logs no failure.
func TestAnUnansweredInventoryCommandIsUnavailable(t *testing.T) {
	for _, m := range []proto.Message{
		&clientv1.InventoryMove{IdempotencyKey: "k", ItemId: kernel.NewItemID().String(), Tab: "use", Slot: 1},
		&clientv1.InventoryDiscard{IdempotencyKey: "k", ItemId: kernel.NewItemID().String(), Quantity: 1},
		&clientv1.InventoryDiscardMany{IdempotencyKey: "k", ItemIds: []string{kernel.NewItemID().String()}},
		&clientv1.AddToWardrobe{IdempotencyKey: "k", ItemId: kernel.NewItemID().String()},
	} {
		t.Run(string(m.ProtoReflect().Descriptor().Name()), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logs := &lockedBuffer{}
				h := newHarness(t, func(d *deps) {
					d.Items = &fakeItems{hang: true}
					d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
				})
				c := h.joined(t)
				began := time.Now()
				c.send(wsconn.Message{ReqID: "r-1", Data: m})
				r := c.expect("Response").Data.(*clientv1.Response)
				if took := time.Since(
					began,
				); r.Code != int32(transport.Unavailable.Code) || took < 3500*time.Millisecond ||
					took >= 4*time.Second {
					t.Fatalf("response %+v after %v; want unavailable at 3.5 s", r, took)
				}
				if strings.Contains(logs.String(), `"command failed"`) {
					t.Fatalf("log %s; want no failure logged", logs.String())
				}
			})
		})
	}
}

// panickingItems is an item module whose Discard panics on the connection's command goroutine, as a bug in the server's adapter would.
type panickingItems struct{ itemModule }

func (panickingItems) Discard(context.Context, item.Actor, item.DiscardRequest) (item.Result, error) {
	panic("nil map in the server")
}

// A panic in a command answers internal, keeps the connection and marks the command's trace as failed.
func TestAPanicInACommandAnswersInternalAndTheConnectionLivesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		h := newHarness(t, func(d *deps) {
			d.Items = panickingItems{&fakeItems{}}
			d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
		})
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		before := len(spans.Ended())
		c.send(
			wsconn.Message{
				ReqID: "r-1",
				Data: &clientv1.InventoryDiscard{
					IdempotencyKey: "k",
					ItemId:         kernel.NewItemID().String(),
					Quantity:       1,
				},
			},
		)
		m := c.expect("Response")
		synctest.Wait()
		i := slices.IndexFunc(
			spans.Ended()[before:],
			func(s sdktrace.ReadOnlySpan) bool { return s.Name() == "ws.InventoryDiscard" },
		)
		if i < 0 {
			t.Fatal("the command kept no trace")
		}
		root := spans.Ended()[before+i]
		if root.Status().Code != otelcodes.Error || root.Status().Description != "panic" {
			t.Fatalf("the command's span ended %+v; want an error", root.Status())
		}
		if attrs := attribute.NewSet(root.Attributes()...); !attrs.HasValue("character_id") {
			t.Fatalf("the span names no character: %v", root.Attributes())
		}
		if r := m.Data.(*clientv1.Response); m.ReqID != "r-1" || r.GetOk() ||
			r.Code != int32(transport.Internal.Code) ||
			strings.Contains(r.String(), "nil map") {
			t.Fatalf("response %q %+v; the panic must stay out of it", m.ReqID, r)
		}
		c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 5}})
		c.expect("Pong")
		got := logs.String()
		for _, want := range []string{`"msg":"panic recovered"`, `"flow":"ws"`, `"panic":"nil map in the server"`, `"type":"InventoryDiscard"`, `"req_id":"r-1"`, `"conn":`} {
			if !strings.Contains(got, want) {
				t.Fatalf("log lacks %s: %s", want, got)
			}
		}
	})
}

// panicsOnceJoining is a world module whose first Join panics on the Hello's goroutine, during its join.
type panicsOnceJoining struct {
	worldModule
	done *atomic.Bool
}

func (w panicsOnceJoining) Join(
	ctx context.Context,
	node string,
	acc kernel.AccountID,
	p world.Presence,
) (world.View, error) {
	if w.done.CompareAndSwap(false, true) {
		panic("nil map in the server")
	}
	return w.worldModule.Join(ctx, node, acc, p)
}

// panicsOnceListing is an item module whose first Inventory panics on the Hello's goroutine, after its world join.
type panicsOnceListing struct {
	itemModule
	done *atomic.Bool
}

func (i panicsOnceListing) Inventory(ctx context.Context, owner kernel.CharacterID) (item.Inventory, error) {
	if i.done.CompareAndSwap(false, true) {
		panic("nil map in the server")
	}
	return i.itemModule.Inventory(ctx, owner)
}

// A Hello that panics closes its connection as internal and leaves its character free for the next Hello.
func TestAPanickingHelloClosesAndFreesItsCharacter(t *testing.T) {
	for _, tt := range []struct {
		name string
		wrap func(d *deps)
	}{
		{"in its world join", func(d *deps) { d.World = panicsOnceJoining{d.World, &atomic.Bool{}} }},
		{"after its world join", func(d *deps) { d.Items = panicsOnceListing{&fakeItems{}, &atomic.Bool{}} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, tt.wrap)
				first := h.dial(t)
				first.hello(tokenAlice, aylaID)
				if m, status := first.read(); status != websocket.StatusInternalError {
					t.Fatalf("got %+v, status %d; want the connection closed as internal", m, status)
				}
				second := h.dial(t)
				second.hello(tokenAlice, aylaID)
				second.expect("Welcome")
				second.expect("Snapshot")
			})
		})
	}
}

// Each command runs in a trace of its own, whose ID the world's calls and log lines carry, kept or not.
func TestEachCommandCarriesItsOwnTraceID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		c.send(wsconn.Message{ReqID: "r-1", Data: &clientv1.SwitchChannel{Channel: 2}})
		c.send(wsconn.Message{ReqID: "r-2", Data: &clientv1.SwitchChannel{Channel: 3}})
		ids := waitFor(t, "the switches", h.world.traceIDList, 3)
		if slices.Contains(ids, trace.TraceID{}.String()) || ids[0] == ids[1] || ids[1] == ids[2] || ids[0] == ids[2] {
			t.Fatalf("the Hello's join and two channel switches carried %q", ids)
		}
	})
}

// A command that answers after its calls keeps its trace, with the calls as children; one that only queues keeps none.
func TestAnAnsweredCommandKeepsItsTrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		before := len(spans.Ended())
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		synctest.Wait()
		ended := spans.Ended()[before:]
		var root sdktrace.ReadOnlySpan
		for _, s := range ended {
			if s.Name() == "ws.Hello" {
				root = s
			}
		}
		if root == nil || root.Parent().IsValid() || !root.SpanContext().IsSampled() {
			t.Fatalf("no sampled ws.Hello root among %d spans", len(ended))
		}
		if root.SpanKind() != trace.SpanKindServer {
			t.Fatalf("the root's kind is %s; want server, as the player's request", root.SpanKind())
		}
		attrs := attribute.NewSet(root.Attributes()...)
		if v, _ := attrs.Value("character_id"); v.AsString() != aylaID.String() {
			t.Fatalf("the root's character_id is %q", v.AsString())
		}
		if v, _ := attrs.Value("conn"); v.AsString() == "" {
			t.Fatal("the root names no connection")
		}
		before, calls := len(spans.Ended()), len(h.world.callList())
		c.send(wsconn.Message{Data: &clientv1.Attack{}})
		waitFor(t, "the attack", h.world.callList, calls+1)
		if got := spans.Ended()[before:]; len(got) != 0 {
			t.Fatalf("an Attack kept %d spans, the first %s", len(got), got[0].Name())
		}
	})
}

// A command opens a trace of its own, and only the routes that say so open none: a recorder of every span, whatever the sampler would keep, sees the command's ws.<Type> and nothing of an Input, an Attack or an EnterPortal.
func TestOnlyAnUntracedRouteOpensNoSpan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		every := tracetest.NewSpanRecorder()
		h := newHarness(t, func(d *deps) {
			d.Traces = sdktrace.NewTracerProvider(
				sdktrace.WithSampler(sdktrace.AlwaysSample()),
				sdktrace.WithSpanProcessor(every),
			)
		})
		c := h.joined(t)
		synctest.Wait()
		before := len(every.Ended())
		calls := len(h.world.callList())
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{}})
		c.send(wsconn.Message{Seq: 2, Data: &clientv1.Attack{}})
		c.send(wsconn.Message{Seq: 3, Data: &clientv1.EnterPortal{}})
		waitFor(t, "the three actions", h.world.callList, calls+3)
		synctest.Wait()
		for _, s := range every.Ended()[before:] {
			t.Errorf("an untraced route opened the span %s", s.Name())
		}
		c.send(wsconn.Message{ReqID: "r-1", Data: &clientv1.PartyLeave{}})
		c.expect("Response")
		synctest.Wait()
		var roots []string
		for _, s := range every.Ended()[before:] {
			if !s.Parent().IsValid() {
				roots = append(roots, s.Name())
			}
		}
		if !slices.Contains(roots, "ws.PartyLeave") {
			t.Fatalf("a command opened the roots %v, want ws.PartyLeave", roots)
		}
	})
}

// failingPortals is a world whose Input fails in a way the server cannot name, and whose Attack finds it out of reach.
type failingPortals struct{ worldModule }

func (failingPortals) Input(context.Context, world.Presence, uint32, sim.Input, uint32) error {
	return errors.New("world bug")
}

func (failingPortals) Attack(context.Context, world.Presence, float32, world.EntityRef) error {
	return errDown
}

func TestAWorldCommandsUnexpectedFailureIsLoggedSampled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		fw := newFakeWorld()
		h := newHarnessOn(t, fw, func(d *deps) {
			d.World = failingPortals{fw}
			d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
		})
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		failures := func() int {
			synctest.Wait()
			return strings.Count(logs.String(), `"msg":"command failed"`)
		}
		c.send(wsconn.Message{Data: &clientv1.Attack{}}) // a world out of reach is no bug: its stream's warnings tell
		for range 2 {                                    // a burst of inputs
			c.send(wsconn.Message{Data: &clientv1.Input{}})
		}
		if n := failures(); n != 1 || !strings.Contains(logs.String(), `"type":"Input"`) ||
			!strings.Contains(logs.String(), "world bug") {
			t.Fatalf("%d failures logged, want the first of a burst with its cause: %s", n, logs.String())
		}
		time.Sleep(15 * time.Second) // past the log's gap, before a ping this client is not reading to answer
		c.send(wsconn.Message{Data: &clientv1.Input{}})
		if n := failures(); n != 2 {
			t.Fatalf("%d failures logged, want one more once the burst is long past", n)
		}
	})
}

// lockedBuffer is a log destination the server's goroutines can share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Each close logs which side ended it and its code, so a connection dropped with no close frame stands apart from a goodbye or a kick.
func TestAClosedConnectionLogsWhoEndedItAndItsCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		h := newHarness(t, func(d *deps) { d.Logger = slog.New(slog.NewJSONHandler(logs, nil)) })
		_ = h.dial(t).c.Close(websocket.StatusGoingAway, "tab closed")
		_ = h.dial(t).c.CloseNow()
		bad := h.dial(t)
		bad.sendRaw([]byte{0xff, 0xff})
		if _, status := bad.read(); status != websocket.StatusCode(wsconn.CloseBadMessage) {
			t.Fatalf("closed with %d, want %d", status, wsconn.CloseBadMessage)
		}
		synctest.Wait()
		type closed struct {
			End    string `json:"end"`
			Code   int    `json:"code"`
			Reason string `json:"reason"`
		}
		var got []closed
		for line := range strings.Lines(logs.String()) {
			var e struct {
				Msg string `json:"msg"`
				closed
			}
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				t.Fatal(err)
			}
			if e.Msg == "ws closed" {
				got = append(got, e.closed)
			}
		}
		slices.SortFunc(got, func(a, b closed) int { return a.Code - b.Code }) // the three end on their own goroutines
		want := []closed{
			{End: "client", Code: int(websocket.StatusGoingAway), Reason: "tab closed"},
			{End: "dropped", Code: wsconn.CloseDropped},
			{End: "server", Code: wsconn.CloseBadMessage, Reason: "bad message"},
		}
		if !slices.Equal(got, want) {
			t.Fatalf("logged closes %+v, want %+v", got, want)
		}
	})
}

// The handler rejects a malformed message before any use case runs.
func TestAMalformedItemIDNeverReachesTheItemService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &fakeItems{}
		h := newHarness(t, func(d *deps) { d.Items = items })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		c.send(
			wsconn.Message{
				ReqID: "r-2",
				Data:  &clientv1.InventoryDiscard{IdempotencyKey: "k", ItemId: "x", Quantity: 1},
			},
		)
		if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() || r.Code != int32(transport.BadID.Code) {
			t.Fatalf("a malformed item ID: %+v", r)
		}
		items.mu.Lock()
		defer items.mu.Unlock()
		if len(items.discards) != 0 {
			t.Fatalf("the item module saw %v", items.discards)
		}
	})
}

func TestEnterPortalIsRoutedAsTheSender(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		c.send(wsconn.Message{Seq: 7, Data: &clientv1.EnterPortal{}})
		portals := waitFor(t, "the portal", h.world.portalList, 1)
		if len(portals) != 1 || portals[0].Character != aylaID {
			t.Fatalf("portals %v", portals)
		}
	})
}

// socialHarness builds the server over fs and waits for its first subscription.
func socialHarness(t *testing.T, fs *fakeSocial, opts ...func(*deps)) *harness {
	t.Helper()
	h := newHarness(t, append(opts, func(d *deps) { d.Social = fs })...)
	select {
	case <-fs.deliveries.subscribed:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never subscribed to the social module")
	}
	synctest.Wait() // the subscription's registration round has run with no one on, so a login after it registers once
	return h
}

// A connection the world detached (a portal's transfer failed) joins again, where the player was saved.
func TestADetachedConnectionJoinsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.push(aylaID, 0, world.Detached{})
		c.expect("Snapshot")
		if joins := h.world.joins(); len(joins) != 2 || joins[1].p.Conn != joins[0].p.Conn {
			t.Fatalf("joins %v, want the same connection joined again", joins)
		}
	})
}

// Deliveries for a connection the server does not have mean a stray presence: the server takes it off its map, once, as a drop, since no logout came through it.
func TestAPresenceWithoutAConnectionIsTakenOffItsMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		for range 5 {
			h.world.deliveries.send(frameTo(brunoID, "c-ghost", 9, 0))
		}
		time.Sleep(time.Second)
		left := waitFor(t, "the ghost's leave", h.world.leaves, 1)
		if p := left[0]; len(left) != 1 || p.Conn != "c-ghost" || p.Character != brunoID ||
			len(h.world.dropList()) != 1 {
			t.Fatalf("leaves %v, drops %v; want one for the ghost, a drop", left, h.world.dropList())
		}
	})
}

// A Leave the world was too busy to take is tried again.
func TestALeaveTheWorldRefusedIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.mu.Lock()
		h.world.leaveFails = 1
		h.world.mu.Unlock()
		_ = c.c.Close(websocket.StatusNormalClosure, "bye")
		time.Sleep(time.Second)
		if left := waitFor(t, "the leaves", h.world.leaves, 2); len(left) != 2 {
			t.Fatalf("leaves %v, want the refused one and its retry", left)
		}
	})
}

// A Leave the server sends on its own runs in a trace of its own: the refused call and its retry carry one trace ID.
func TestABackgroundLeaveRunsInOneTrace(t *testing.T) {
	for _, tt := range []struct {
		name  string
		leave func(h *harness, c *client)
	}{
		{"a close's", func(_ *harness, c *client) { _ = c.c.Close(websocket.StatusNormalClosure, "bye") }},
		{"a ghost's", func(h *harness, _ *client) { h.world.deliveries.send(frameTo(brunoID, "c-ghost", 9, 0)) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t)
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				c.expect("Snapshot")
				h.world.mu.Lock()
				h.world.leaveFails = 1
				h.world.mu.Unlock()
				tt.leave(h, c)
				time.Sleep(time.Second)
				waitFor(t, "the leaves", h.world.leaves, 2)
				if ids := h.world.leaveTraceIDs(); len(ids) != 2 || ids[0] != ids[1] ||
					ids[0] == (trace.TraceID{}).String() {
					t.Fatalf("the Leave and its retry carried %q; want one trace", ids)
				}
			})
		})
	}
}

// A rejoin runs in a trace of its own, so its failure's log line carries the trace ID its world call did.
func TestAFailedRejoinLogsUnderItsCallsTrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		log, err := logger.New(logs, logger.Config{Level: "info", Format: "json"})
		if err != nil {
			t.Fatal(err)
		}
		h := newHarness(t, func(d *deps) { d.Logger = log })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		h.world.mu.Lock()
		h.world.joinErr = errors.New("world bug")
		h.world.mu.Unlock()
		h.world.deliveries.cut(t)
		_, _ = c.read()
		ids := waitFor(t, "the rejoin", h.world.traceIDList, 2)
		var line struct {
			TraceID string `json:"trace_id"`
		}
		for l := range strings.Lines(logs.String()) {
			if strings.Contains(l, `"msg":"rejoin failed"`) {
				_ = json.Unmarshal([]byte(l), &line)
			}
		}
		if line.TraceID == "" || line.TraceID != ids[1] {
			t.Fatalf("rejoin failed logged trace %q; its Join carried %q", line.TraceID, ids[1])
		}
	})
}

// Registering every player again after social's stream breaks is one trace, which each registration carries.
func TestARegistrationRoundRunsInOneTrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		h := socialHarness(t, fs)
		ayla, bruno := h.dial(t), h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Snapshot")
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")
		synctest.Wait()
		fs.deliveries.cut(t)
		<-fs.deliveries.subscribed
		synctest.Wait()
		ids := fs.onlineTraceIDs()
		if len(ids) != 4 || ids[2] != ids[3] || ids[2] == (trace.TraceID{}).String() || ids[2] == ids[0] ||
			ids[2] == ids[1] {
			t.Fatalf("registrations carried %q; want each login's own, then one for the round", ids)
		}
	})
}

// A Hello that fails after its world join took the character from the older connection: as the login never happened, the older one is joined again.
func TestAHelloFailingAfterItsJoinRejoinsTheOlderConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		older := h.dial(t)
		older.hello(tokenAlice, aylaID)
		older.expect("Snapshot")
		conn := connectionOf(h.world, aylaID)
		h.account.mu.Lock()
		h.account.rotateErr = errDown // the newer Hello fails at its last step, after its join
		h.account.mu.Unlock()
		newer := h.dial(t)
		newer.hello(tokenAlice, aylaID)
		older.expect("Snapshot") // its rejoin's; a Kicked first would close it
		if last := connectionOf(h.world, aylaID); last != conn {
			t.Fatalf("the last join came through %s, want the older connection %s", last, conn)
		}
	})
}

// A Hello whose world join outlived its deadline may or may not have taken the character: the older connection is joined again either way.
func TestAHelloWhoseJoinTimedOutRejoinsTheOlderConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		older := h.dial(t)
		older.hello(tokenAlice, aylaID)
		older.expect("Snapshot")
		conn := connectionOf(h.world, aylaID)
		late, rejoin := make(chan struct{}), make(chan struct{})
		h.world.mu.Lock()
		h.world.joinGate, h.world.joining = late, make(chan struct{}, 1)
		h.world.mu.Unlock()
		newer := h.dial(t)
		newer.hello(tokenAlice, aylaID)
		<-h.world.joining
		h.world.mu.Lock()
		h.world.joinGate = rejoin // joins from here on wait at their own gate
		h.world.mu.Unlock()
		time.Sleep(2 * time.Second) // past the Hello's deadline, and the rejoin's spread
		close(late)                 // the world finishes the newer join, its reply lost to the server
		synctest.Wait()
		close(rejoin)
		older.expect("Snapshot")
		if last := connectionOf(h.world, aylaID); last != conn {
			t.Fatalf("the last join came through %s, want the older connection %s", last, conn)
		}
	})
}

// joinSeqOf is the sequence the fake world gave the character's last join: its place among all joins.
func joinSeqOf(fw *fakeWorld, id kernel.CharacterID) uint64 {
	var seq uint64
	for k, j := range fw.joins() {
		if j.p.Character == id {
			seq = uint64(k + 1) //nolint:gosec // a test's few joins
		}
	}
	return seq
}

// connectionOf is the connection the character's last world join came through.
func connectionOf(fw *fakeWorld, id kernel.CharacterID) string {
	conn := ""
	for _, j := range fw.joins() {
		if j.p.Character == id {
			conn = j.p.Conn
		}
	}
	return conn
}

// A party delivery that comes while a Hello is still under way waits for Welcome, as the world's do.
func TestASocialDeliveryDuringHelloFollowsWelcome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		items := &fakeItems{gate: make(chan struct{})}
		h := newHarness(t, func(d *deps) { d.Social, d.Items = fs, items })
		<-fs.deliveries.subscribed
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		synctest.Wait() // joined, waiting for the inventory
		fs.deliveries.send(
			social.Told{
				To:       aylaID,
				Delivery: social.Invited{To: aylaID, Invite: invite1, From: brunoID, FromName: "Bruno"},
			},
		)
		synctest.Wait()
		close(items.gate)
		if m, _ := c.read(); m.Type != "Welcome" {
			t.Fatalf("first %s, want Welcome", m.Type)
		}
		c.expect("PartyInvited")
	})
}

// Registering players again runs beside the social stream: one that hangs holds up no other player.
func TestAHungRegistrationHoldsUpNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		h := socialHarness(t, fs)
		ayla, bruno := h.dial(t), h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Snapshot")
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")
		synctest.Wait()
		fs.set(func(f *fakeSocial) { f.hang = map[kernel.CharacterID]bool{aylaID: true} })
		fs.deliveries.cut(t)
		<-fs.deliveries.subscribed
		synctest.Wait()
		start := time.Now()
		fs.deliveries.send(
			social.Told{
				To:       brunoID,
				Delivery: social.Invited{To: brunoID, Invite: invite1, From: aylaID, FromName: "Ayla"},
			},
		)
		bruno.expect("PartyInvited")
		if waited := time.Since(start); waited > time.Second {
			t.Fatalf("Bruno's invite waited %v behind Ayla's registration", waited)
		}
		registered := false
		for _, p := range fs.onlineCalls() {
			registered = registered || p.ID == brunoID && p.Connection != ""
		}
		if !registered {
			t.Fatal("Bruno was not registered again")
		}
	})
}

// A login's registration with social runs beside its commands: a social that does not answer holds up none of them, and the gauge counts the login waiting.
func TestASlowSocialHoldsUpNoCommandAfterWelcome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		h := socialHarness(t, fs)
		gate := make(chan struct{})
		fs.set(func(f *fakeSocial) { f.gate = gate })
		c := h.joined(t)
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
		synctest.Wait()
		if got := h.world.inputCount(); got != 1 {
			t.Fatalf("%d inputs reached the world while social held the registration, want 1", got)
		}
		if n := h.obs.registering(); n != 1 {
			t.Fatalf("%d logins counted waiting to register, want 1", n)
		}
		close(gate)
		synctest.Wait()
		if n := h.obs.registering(); n != 0 {
			t.Fatalf("%d logins counted waiting after social answered, want 0", n)
		}
	})
}

// A registration still on its way when the connection closes cannot land after the close's Offline.
func TestARegistrationRacingTheCloseLeavesThePlayerOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		h := socialHarness(t, fs)
		ayla := h.joined(t)
		synctest.Wait()
		gate := make(chan struct{})
		fs.set(func(f *fakeSocial) { f.gate = gate })
		fs.deliveries.cut(t)
		<-fs.deliveries.subscribed
		synctest.Wait() // Ayla's registration again waits in the module
		_ = ayla.c.Close(websocket.StatusNormalClosure, "bye")
		synctest.Wait()
		close(gate)
		synctest.Wait()
		if last := fs.lastLanded(aylaID); last != "offline" {
			t.Fatalf("Ayla is %s after her connection closed", last)
		}
	})
}

// A Hello naming another account's character takes none of its player's deliveries while the world checks it.
func TestAHelloForAnotherAccountsCharacterLeavesItsPlayerAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		h := socialHarness(t, fs)
		ayla := h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Snapshot")
		gate, joining := make(chan struct{}), make(chan struct{}, 1)
		h.world.mu.Lock()
		h.world.joinGate, h.world.joining = gate, joining
		h.world.mu.Unlock()

		intruder := h.dial(t)
		intruder.hello(tokenBob, aylaID)
		<-joining
		fs.deliveries.send(
			social.Told{
				To:       aylaID,
				Delivery: social.Invited{To: aylaID, Invite: invite1, From: brunoID, FromName: "Bruno"},
			},
		)
		if inv := ayla.expect("PartyInvited").Data.(*clientv1.PartyInvited); inv.GetInviteId() != invite1.String() {
			t.Fatalf("invited %+v", inv)
		}
		close(gate)
		intruder.expectKick(clientv1.KickReason_KICK_REASON_UNAUTHENTICATED)
		h.world.delta(aylaID, 9, 7, world.Part{})
		if d := ayla.expect("Delta").Data.(*clientv1.Delta); d.AckSeq != 7 {
			t.Fatalf("delta %+v", d)
		}
	})
}

func TestChatRouting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		fs.recipients = []kernel.CharacterID{aylaID, brunoID}
		h := socialHarness(t, fs)
		ayla := h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Snapshot")
		bruno := h.dial(t)
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")

		part(t, "a map line goes to the sender's map with the connection's identity", func() {
			ayla.send(
				wsconn.Message{
					ReqID: "chat-1",
					Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "hello map"},
				},
			)
			if r := ayla.expect("Response"); r.ReqID != "chat-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v; want ok for chat-1", r)
			}
			says := waitFor(t, "the map line", h.world.sayList, 1)
			if len(says) != 1 || says[0].p.Character != aylaID || says[0].p.Conn != connectionOf(h.world, aylaID) ||
				says[0].name != "Ayla" ||
				says[0].text != "hello map" {
				t.Fatalf("says %+v", says)
			}
		})
		part(t, "a map line from the world reaches the client as ChatMessage", func() {
			h.world.push(
				brunoID,
				3,
				world.Chat{Sender: aylaID, SenderName: "Ayla", Text: "hello map"},
			)
			cm := bruno.expect("ChatMessage").Data.(*clientv1.ChatMessage)
			if cm.Channel != clientv1.ChatChannel_CHAT_CHANNEL_MAP || cm.Sender != aylaID.String() ||
				cm.SenderName != "Ayla" ||
				cm.Text != "hello map" {
				t.Fatalf("chat message %+v", cm)
			}
		})
		part(t, "a party line the social module delivers reaches every recipient, the sender included", func() {
			ayla.send(
				wsconn.Message{
					ReqID: "chat-2",
					Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_PARTY, Text: "psst"},
				},
			)
			for _, got := range []map[string]wsconn.Message{
				ayla.expectEach("ChatMessage", "Response"), // the Response comes before or after the push, in no set order
				bruno.expectEach("ChatMessage"),
			} {
				cm := got["ChatMessage"].Data.(*clientv1.ChatMessage)
				if cm.Channel != clientv1.ChatChannel_CHAT_CHANNEL_PARTY || cm.Sender != aylaID.String() ||
					cm.SenderName != "Ayla" ||
					cm.Text != "psst" {
					t.Fatalf("party chat %+v", cm)
				}
			}
		})
		part(t, "a line on no channel is refused", func() {
			ayla.send(wsconn.Message{ReqID: "chat-3", Data: &clientv1.ChatSend{Text: "where?"}})
			if r := ayla.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
				r.Code != int32(pubOf(kernel.ErrBadChatChannel).Code) {
				t.Fatalf("response %+v", r)
			}
		})
		part(t, "a refused line answers a Response with its request ID", func() {
			fs.mu.Lock()
			fs.chatErr = refusal(kernel.ErrChatTooLong)
			fs.mu.Unlock()
			ayla.send(
				wsconn.Message{
					ReqID: "chat-4",
					Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "..."},
				},
			)
			r := ayla.expect("Response")
			if r.ReqID != "chat-4" || r.Data.(*clientv1.Response).GetOk() ||
				r.Data.(*clientv1.Response).Code != int32(pubOf(kernel.ErrChatTooLong).Code) {
				t.Fatalf("response %+v", r)
			}
		})
		part(t, "each refusal of the social module's chat answers its code, a busy module as unavailable", func() {
			for k, tt := range []struct {
				err  error
				code int32
			}{
				{refusal(kernel.ErrChatEmpty), int32(pubOf(kernel.ErrChatEmpty).Code)},
				{refusal(kernel.ErrChatTooLong), int32(pubOf(kernel.ErrChatTooLong).Code)},
				{refusal(kernel.ErrBadChatChannel), int32(pubOf(kernel.ErrBadChatChannel).Code)},
				{refusal(kernel.ErrChatNoParty), int32(pubOf(kernel.ErrChatNoParty).Code)},
				{refusal(kernel.ErrChatRateLimited), int32(pubOf(kernel.ErrChatRateLimited).Code)},
				{errDown, int32(transport.Unavailable.Code)},
			} {
				fs.mu.Lock()
				fs.chatErr = tt.err
				fs.mu.Unlock()
				time.Sleep(time.Second) // under the chat limit
				req := "refused-" + strconv.Itoa(k)
				ayla.send(
					wsconn.Message{
						ReqID: req,
						Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "..."},
					},
				)
				r := ayla.expect("Response")
				if r.ReqID != req || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != tt.code {
					t.Fatalf("%v answered %+v, want code %d", tt.err, r, tt.code)
				}
			}
			fs.mu.Lock()
			fs.chatErr = nil
			fs.mu.Unlock()
		})
		part(t, "a line with no request ID is answered by nothing, refused or not", func() {
			ayla.send(
				wsconn.Message{Data: &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "..."}},
			)
			fs.mu.Lock()
			fs.chatErr = nil
			fs.mu.Unlock()
			ayla.send(
				wsconn.Message{Data: &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "ok"}},
			)
			ayla.send(
				wsconn.Message{
					ReqID: "chat-5",
					Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "last"},
				},
			)
			for {
				m, _ := ayla.read()
				if _, ok := m.Data.(*clientv1.Response); ok {
					if m.ReqID != "chat-5" {
						t.Fatalf("answered %+v to a message with no request ID", m)
					}
					return // the first answer is the last line's
				}
			}
		})
	})
}

// A message nothing routes is refused behind the commands queued before it, so the answers come in the order the messages did.
func TestAnUnroutedMessageIsRefusedBehindTheCommandsBeforeIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, func(d *deps) { d.WithoutPvpRoutes = true })
		c := h.joined(t)
		h.world.mu.Lock()
		h.world.block, h.world.blocked = make(chan struct{}), make(chan error, 2)
		h.world.mu.Unlock()
		c.send(wsconn.Message{ReqID: "loot", Data: &clientv1.TakeLoot{}})
		if err := <-h.world.blocked; err != nil { // the world holds the command
			t.Fatal(err)
		}
		c.send(wsconn.Message{ReqID: "pvp", Data: &clientv1.PvpQueue{}})
		c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 5}})
		c.expect("Pong") // the read loop has seen both
		close(h.world.block)
		var order []string
		for len(order) < 2 {
			m, _ := c.read()
			if r, ok := m.Data.(*clientv1.Response); ok {
				order = append(order, m.ReqID)
				if m.ReqID == "pvp" && (r.GetOk() || r.Code != int32(transport.NotImplemented.Code)) {
					t.Fatalf("response %+v; want not implemented", r)
				}
			}
		}
		if order[0] != "loot" || order[1] != "pvp" {
			t.Fatalf("answered %v; want the loot, then the pvp message behind it", order)
		}
	})
}

// A command queued behind a Hello that was refused is dropped: nothing answers it and no module hears it.
func TestACommandBehindARefusedHelloIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarnessOn(t, newFakeWorld())
		c := h.dial(t)
		c.send(
			wsconn.Message{
				Data: &clientv1.Hello{Token: "nope", ProtocolVersion: protocol.Version, CharacterId: aylaID.String()},
			},
		)
		c.send(
			wsconn.Message{
				ReqID: "chat-1",
				Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "too early"},
			},
		)
		c.expectKick(clientv1.KickReason_KICK_REASON_UNAUTHENTICATED)
		if says := h.world.sayList(); len(says) != 0 {
			t.Fatalf("the world heard %+v from a connection whose Hello was refused", says)
		}
	})
}

// A registration that fails at login is tried again in the background, so the player still gets their party.
func TestALoginsFailedRegistrationIsRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		fs.of[aylaID] = &social.Party{
			Leader:  aylaID,
			Members: []social.PartyMember{{ID: aylaID, Name: "Ayla", Online: true}},
		}
		h := socialHarness(t, fs)
		fs.set(func(f *fakeSocial) { f.downFor = 2 })
		ayla := h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Welcome")
		if p := ayla.expectEach("Snapshot", "PartyState")["PartyState"].Data.(*clientv1.PartyState).GetParty(); p.GetLeader() != aylaID.String() {
			t.Fatalf("party %+v; want hers, once a retry registered her", p)
		}
		if n := len(fs.onlineCalls()); n != 3 {
			t.Fatalf("%d registrations; want two failed and the one that landed", n)
		}
	})
}

func TestPartyCommandsAndState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fs := newFakeSocial()
		fs.of[aylaID] = &social.Party{Leader: aylaID, Members: []social.PartyMember{
			{ID: aylaID, Name: "Ayla", Level: 1, HP: 204, MaxHP: 204, MapID: "town", Online: true},
			{ID: brunoID, Name: "Bruno", Class: "magician", Level: 1, MapID: "forest"},
		}}
		fs.of[brunoID] = nil
		h := socialHarness(t, fs)
		ayla := h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expect("Welcome")
		// The party follows Welcome, from the registration, in order with the party's later changes.
		if p := ayla.expectEach("Snapshot", "PartyState")["PartyState"].Data.(*clientv1.PartyState).GetParty(); p.GetLeader() != aylaID.String() ||
			len(p.GetMembers()) != 2 ||
			p.GetMembers()[1].GetName() != "Bruno" ||
			p.GetMembers()[1].GetClass() != "magician" ||
			p.GetMembers()[1].GetMapId() != "forest" ||
			p.GetMembers()[1].GetOnline() {
			t.Fatalf("ayla's party after Welcome %+v", p)
		}
		bruno := h.dial(t)
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Welcome")
		if p := bruno.expectEach("Snapshot", "PartyState")["PartyState"].Data.(*clientv1.PartyState).GetParty(); p != nil {
			t.Fatalf("bruno has a party: %+v", p)
		}
		// Registrations land in either order, slightly after their Snapshots: wait for both, find Ayla's by ID.
		synctest.Wait()
		if len(fs.onlineCalls()) < 2 {
			t.Fatalf("online %+v", fs.onlineCalls())
		}
		var mine social.Presence
		for _, p := range fs.onlineCalls() {
			if p.ID == aylaID {
				mine = p
			}
		}
		if mine.Name != "Ayla" ||
			mine.Node == "" ||
			mine.Connection != connectionOf(h.world, aylaID) ||
			mine.JoinSeq != joinSeqOf(h.world, aylaID) {
			t.Fatalf("online %+v", fs.onlineCalls())
		}

		part(t, "each command carries the connection's identity and answers its request", func() {
			for k, tt := range []struct {
				msg  any
				want string
			}{
				{&clientv1.PartyInvite{CharacterId: brunoID.String()}, "invite " + aylaID.String() + " " + brunoID.String()},
				{&clientv1.PartyRespond{InviteId: invite9.String(), Accept: true}, "respond " + aylaID.String() + " " + invite9.String() + " yes"},
				{&clientv1.PartyKick{CharacterId: brunoID.String()}, "kick " + aylaID.String() + " " + brunoID.String()},
				{&clientv1.PartyPromote{CharacterId: brunoID.String()}, "promote " + aylaID.String() + " " + brunoID.String()},
				{&clientv1.PartyLeave{}, "leave " + aylaID.String()},
			} {
				req := "p-" + string(rune('a'+k))
				ayla.send(wsconn.Message{ReqID: req, Data: tt.msg})
				r := ayla.expect("Response")
				if r.ReqID != req || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("%T: response %+v", tt.msg, r)
				}
				if got := fs.lastCall(); got != tt.want {
					t.Fatalf("%T: call %q, want %q", tt.msg, got, tt.want)
				}
			}
		})
		part(t, "errors map to the Response code", func() {
			time.Sleep(3 * time.Second) // the five above spent the party budget's burst; two more refill a second
			for k, msg := range []any{
				&clientv1.PartyInvite{CharacterId: "nope"},
				&clientv1.PartyRespond{InviteId: "nope", Accept: true},
				&clientv1.PartyKick{CharacterId: "nope"},
				&clientv1.PartyPromote{CharacterId: "nope"},
			} {
				ayla.send(wsconn.Message{ReqID: "p-x" + string(rune('a'+k)), Data: msg})
				if r := ayla.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
					r.Code != int32(transport.BadID.Code) {
					t.Fatalf("%T with a malformed id: %+v", msg, r)
				}
			}
			fs.mu.Lock()
			fs.err = refusal(kernel.ErrNotPartyLeader)
			fs.mu.Unlock()
			ayla.send(wsconn.Message{ReqID: "p-y", Data: &clientv1.PartyKick{CharacterId: brunoID.String()}})
			if r := ayla.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
				r.Code != int32(pubOf(kernel.ErrNotPartyLeader).Code) {
				t.Fatalf("not leader: %+v", r)
			}
			fs.mu.Lock()
			fs.err = nil
			fs.mu.Unlock()
		})
		part(t, "PartyState and PartyInvited from the social module's stream reach the connections", func() {
			party := &social.Party{
				Leader: brunoID,
				Members: []social.PartyMember{
					{ID: brunoID, Name: "Bruno", Online: true},
					{ID: aylaID, Name: "Ayla", Online: true},
				},
			}
			for _, id := range []kernel.CharacterID{aylaID, brunoID, robinID} { // robin is not connected here: dropped
				fs.deliveries.send(
					social.Told{To: id, Delivery: social.PartyState{To: id, Party: party}},
				)
			}
			for _, c := range []*client{ayla, bruno} {
				ps := c.expect("PartyState").Data.(*clientv1.PartyState)
				if ps.Party == nil || ps.GetParty().GetLeader() != brunoID.String() ||
					len(ps.GetParty().GetMembers()) != 2 {
					t.Fatalf("party state %+v", ps)
				}
			}
			fs.deliveries.send(
				social.Told{
					To:       brunoID,
					Delivery: social.Invited{To: brunoID, Invite: invite2, From: aylaID, FromName: "Ayla"},
				},
			)
			if inv := bruno.expect("PartyInvited").Data.(*clientv1.PartyInvited); inv.GetInviteId() != invite2.String() ||
				inv.From != aylaID.String() ||
				inv.FromName != "Ayla" {
				t.Fatalf("invited %+v", inv)
			}
			fs.deliveries.send(
				social.Told{To: aylaID, Delivery: social.PartyState{To: aylaID}},
			)
			if ps := ayla.expect("PartyState").Data.(*clientv1.PartyState); ps.Party != nil {
				t.Fatalf("party state after leaving %+v", ps)
			}
		})
		part(t, "a stream that breaks registers everyone again, and sends no PartyState", func() {
			// The module answers each Online with the member's party; with none to send, any PartyState is the server's own.
			fs.mu.Lock()
			clear(fs.of)
			fs.mu.Unlock()
			before := len(fs.onlineCalls())
			fs.deliveries.cut(t)
			select {
			case <-fs.deliveries.subscribed:
			case <-time.After(5 * time.Second):
				t.Fatal("no new subscription")
			}
			synctest.Wait() // the registrations land, so a PartyState they caused would come before the Pong
			ayla.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 10}})
			if m, _ := ayla.read(); m.Type != "Pong" {
				t.Fatalf("got %+v; a PartyState was sent although the parties survived", m)
			}
			synctest.Wait()
			if len(fs.onlineCalls()) < before+2 {
				t.Fatalf(
					"online calls %d, want %d: the social module may have taken them offline",
					len(fs.onlineCalls()),
					before+2,
				)
			}
		})
		part(t, "closing the connection tells the social module", func() {
			_ = bruno.c.Close(websocket.StatusNormalClosure, "bye")
			synctest.Wait()
			fs.mu.Lock()
			defer fs.mu.Unlock()
			if len(fs.offline) != 1 || fs.offline[0].id != brunoID ||
				fs.offline[0].conn != connectionOf(h.world, brunoID) {
				t.Fatalf("Offline calls %v, want one naming Bruno's connection", fs.offline)
			}
		})
	})
}

func TestWelcomeCarriesTheRotatedToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		w := c.expect("Welcome").Data.(*clientv1.Welcome)
		if w.Token == "" || w.Token == tokenAlice || !strings.HasPrefix(w.Token, "rotated-") {
			t.Fatalf("welcome token %q", w.Token)
		}
	})
}

func TestSecondHelloOnTheSameSessionKicksTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		first := h.dial(t)
		first.hello(tokenAlice, aylaID)
		first.expect("Snapshot")
		second := h.dial(t)
		second.hello(tokenAlice, aylaID) // the same login session, as a retried Hello would be
		second.expect("Snapshot")
		first.expectKick(clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE)
	})
}

func TestExpiredSessionIsKicked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, func(d *deps) { d.SessionCheckInterval = 20 * time.Millisecond })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		time.Sleep(60 * time.Millisecond) // a few checks pass while the session is fine
		h.account.expire(sessAlice)
		c.expectKick(clientv1.KickReason_KICK_REASON_SESSION_EXPIRED)
	})
}

func TestTheServerFollowsTheAccountServicesSessionEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		ends := h.account.ends
		<-ends.subscribed // an end sent before the server subscribes is lost, as the module's would be

		part(
			t,
			"a new login elsewhere kicks as logged_in_elsewhere, and its leave is a drop, for that login to land on a match's body",
			func() {
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				c.expect("Snapshot")
				ends.send(account.Revoked{Account: alice, Reason: account.RevokeNewLogin})
				c.expectKick(clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE)
				waitFor(t, "the leave", h.world.leaves, 1)
				if drops := h.world.dropList(); len(drops) != 1 {
					t.Fatalf("drops %v, want the kick's leave a drop", drops)
				}
			},
		)
		part(t, "a session ended by reuse kicks as session_expired", func() {
			c := h.dial(t)
			c.hello(tokenBob, brunoID)
			c.expect("Snapshot")
			ends.send(account.SessionRevoked{Session: sessBob, Reason: account.RevokeTokenReuse})
			c.expectKick(clientv1.KickReason_KICK_REASON_SESSION_EXPIRED)
			waitFor(t, "the leave", h.world.leaves, 2)
			if drops := h.world.dropList(); len(drops) != 1 {
				t.Fatalf("drops %v, want the ended session's leave none", drops)
			}
		})
		part(
			t,
			"logging out everywhere kicks as session_expired, a leave that forfeits a match at once; an account with nobody connected changes nothing",
			func() {
				c := h.dial(t)
				c.hello(tokenAlice, robinID)
				c.expect("Snapshot")
				for _, acc := range []kernel.AccountID{kernel.NewAccountID(), alice} {
					ends.send(account.Revoked{Account: acc, Reason: account.RevokeLogout})
				}
				c.expectKick(clientv1.KickReason_KICK_REASON_SESSION_EXPIRED)
				waitFor(t, "the leave", h.world.leaves, 3)
				if drops := h.world.dropList(); len(drops) != 1 {
					t.Fatalf("drops %v, want the logout's leave none", drops)
				}
			},
		)
		part(t, "after the stream breaks the server subscribes again, under its ID", func() {
			ends.cut(t)
			select {
			case <-ends.subscribed:
			case <-time.After(5 * time.Second):
				t.Fatalf("subscriptions %v", ends.subscriptions())
			}
			if got := ends.subscriptions(); len(got) != 2 || got[0] != nodeID || got[1] != nodeID {
				t.Fatalf("subscriptions %v", got)
			}
		})
	})
}

func TestDeliveriesBeforeWelcomeWaitAndFollowIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		// Before Join answers: an older connection's Delta (not this session's), the Snapshot, a Delta; the rest follow Welcome.
		h.world.before = []world.Delivery{frameTo(kernel.CharacterID{}, "", 1, 99)}
		h.world.mu.Lock()
		h.world.tick = 40
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		var got []string
		for len(got) < 2 {
			m, status := c.read()
			if status != -1 {
				t.Fatalf("closed with %d after %v", status, got)
			}
			got = append(got, m.Type)
			if m.Type == "Snapshot" && m.Tick != 41 {
				t.Fatalf("snapshot tick %d", m.Tick)
			}
		}
		if got[0] != "Welcome" || got[1] != "Snapshot" {
			t.Fatalf("order %v, want Welcome then the Snapshot", got)
		}
		h.world.delta(aylaID, 42, 1, world.Part{})
		if d := c.expect("Delta"); d.Data.(*clientv1.Delta).AckSeq != 1 {
			t.Fatalf("delta %+v: the older presence's came through", d)
		}
	})
}

func TestAfterTheWorldsStreamBreaksEveryPlayerIsJoinedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &fakeItems{
			inventory: []item.Item{{ID: kernel.NewItemID(), TemplateID: "red_potion", Tab: "use", Quantity: 3}},
			revision:  7,
		}
		soc := newFakeSocial()
		soc.of = map[kernel.CharacterID]*social.Party{
			aylaID: {Leader: aylaID, Members: []social.PartyMember{{ID: aylaID, Name: "Ayla", Online: true}}},
		}
		h := socialHarness(t, soc, func(d *deps) { d.Items = items })
		ayla := h.dial(t)
		ayla.hello(tokenAlice, aylaID)
		ayla.expectEach("Snapshot", "PartyState") // the login's
		bruno := h.dial(t)
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")
		h.world.delta(aylaID, 500, 0, world.Part{})
		if d := ayla.expect("Delta"); d.Tick != 500 {
			t.Fatalf("delta tick %d", d.Tick)
		}
		// The world drops a closed stream's players, so each rejoin loads the checkpoint: Bruno's in the forest, Ayla's where she was, and the quest log saved.
		h.world.save(brunoID, "forest", 2, 1)
		h.world.mu.Lock()
		h.world.quests = map[string]world.Quest{"slime_cleanup": {Status: world.QuestActive, Progress: []int{4}}}
		h.world.mu.Unlock()
		items.mu.Lock()
		items.revision = 8 // a pickup's push lost in the break
		items.mu.Unlock()
		h.world.deliveries.cut(t)

		// Each gets the whole screen again, as the modules have it, with no token: pushes in the break may be lost.
		wantQuests := []*clientv1.QuestState{
			{QuestId: "slime_cleanup", Status: clientv1.QuestStatus_QUEST_STATUS_ACTIVE, Progress: []int32{4}},
		}
		rejoined := func(c *client, mapID string, after uint64, also ...string) map[string]wsconn.Message {
			t.Helper()
			m, status := c.read()
			w, ok := m.Data.(*clientv1.Welcome)
			if status != -1 || !ok || w.GetToken() != "" || w.GetMapId() != mapID || w.GetInventoryRevision() != 8 ||
				len(w.GetInventory()) != 1 ||
				!slices.EqualFunc(
					w.GetQuests(),
					wantQuests,
					func(a, b *clientv1.QuestState) bool { return proto.Equal(a, b) },
				) {
				t.Fatalf(
					"got %+v (status %d) first, want a Welcome on %s with no token, the inventory and the quests the rejoin found",
					m,
					status,
					mapID,
				)
			}
			got := c.expectEach(append([]string{"Snapshot"}, also...)...)
			if snap := got["Snapshot"]; snap.Tick <= after {
				t.Fatalf("snapshot tick %d after %d: the ticks went back on the connection", snap.Tick, after)
			}
			return got
		}
		aylas := rejoined(ayla, "town", 500, "PartyState")
		rejoined(bruno, "forest", 0) // its Welcome moves it: no MapChange
		if p := aylas["PartyState"].Data.(*clientv1.PartyState).GetParty(); p.GetLeader() != aylaID.String() {
			t.Fatalf("party %v; the Welcome emptied it, and Online sends it again", p)
		}
		if got := h.obs.welcomed(); !slices.Equal(got, []string{"login", "login", "rejoin", "rejoin"}) {
			t.Fatalf("welcomes measured %v", got)
		}
		joins := h.world.joins()
		if len(joins) != 4 || joins[2].p.Conn == "" {
			t.Fatalf("joins %+v", joins)
		}
		for _, c := range []*client{ayla, bruno} {
			c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 1}})
			c.expect("Pong") // the socket stayed open
		}
		bruno.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
		if in := waitFor(t, "Bruno's input", h.world.inputList, 1); len(in) != 1 || in[0].p.Conn != joins[1].p.Conn {
			t.Fatalf("inputs %+v: commands must carry the rejoined connection", in)
		}
		if online := h.obs.onlineAfter(t, 2); online != 2 {
			t.Fatalf("players online %d; a rejoin is not a new player", online)
		}
	})
}

func TestAHelloWhileTheWorldsStreamIsDownWaitsForIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		h.world.deliveries.cut(t) // the stream is down until the server subscribes again
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
	})
}

// joined dials and says Hello as Ayla, and waits for her Snapshot.
func (h *harness) joined(t *testing.T) *client {
	t.Helper()
	c := h.dial(t)
	c.hello(tokenAlice, aylaID)
	c.expect("Snapshot")
	return c
}

func TestABlockedCommandDoesNotStopTheReadLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.joined(t)
		h.world.mu.Lock()
		h.world.block, h.world.blocked = make(chan struct{}), make(chan error, 2)
		h.world.mu.Unlock()
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Attack{}})
		if err := <-h.world.blocked; err != nil { // the world holds the attack
			t.Fatal(err)
		}
		c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 5}})
		if p := c.expect("Pong").Data.(*clientv1.Pong); p.ClientTime != 5 {
			t.Fatalf("pong %+v", p)
		}
		close(h.world.block)
		if err := <-h.world.blocked; err != nil {
			t.Fatalf("the attack stopped with %v", err)
		}
	})
}

func TestCommandsReachTheServicesInTheOrderTheyArrived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.joined(t)
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
		c.send(wsconn.Message{Seq: 2, Data: &clientv1.Attack{}})
		c.send(wsconn.Message{Seq: 3, Data: &clientv1.Input{}})
		c.send(wsconn.Message{Seq: 4, Data: &clientv1.EnterPortal{}})
		c.send(wsconn.Message{Seq: 5, Data: &clientv1.Input{Left: true}})
		got := waitFor(t, "five commands", h.world.callList, 5)
		want := []string{"input 1", "attack", "input 3", "portal", "input 5"}
		if strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Fatalf("calls %v, want %v", got, want)
		}
	})
}

// Each queue answers rate_limited when full, apart from the other: actions fill theirs behind an attack the world holds while a command still goes, and commands fill theirs behind a take it holds while an input still goes.
func TestAFullQueueAnswersRateLimited(t *testing.T) {
	hold := func(t *testing.T, h *harness) func() {
		h.world.mu.Lock()
		h.world.block, h.world.blocked = make(chan struct{}), make(chan error, 2)
		h.world.mu.Unlock()
		release := sync.OnceFunc(func() { close(h.world.block) })
		t.Cleanup(release) // a failure still lets the held call end
		return release
	}
	t.Run("actions", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := newHarness(t, func(d *deps) { d.CommandQueue = 2 })
			c := h.joined(t)
			release := hold(t, h)
			c.send(wsconn.Message{Seq: 1, Data: &clientv1.Attack{}})
			if err := <-h.world.blocked; err != nil { // in flight; the queue behind it is empty
				t.Fatal(err)
			}
			c.send(wsconn.Message{Seq: 2, Data: &clientv1.Input{Right: true}})
			c.send(wsconn.Message{Seq: 3, Data: &clientv1.Input{}})
			c.send(wsconn.Message{Seq: 4, Data: &clientv1.Input{Left: true}}) // dropped: no request ID to answer
			c.send(wsconn.Message{ReqID: "s-1", Seq: 4, Data: &clientv1.UseSkill{Skill: "strike"}})
			if r := c.expect(
				"Response",
			); r.ReqID != "s-1" ||
				r.Data.(*clientv1.Response).Code != int32(transport.RateLimited.Code) {
				t.Fatalf("response %+v, want the skill refused", r)
			}
			c.send(wsconn.Message{ReqID: "p-1", Data: &clientv1.PartyLeave{}})
			if r := c.expect("Response"); r.ReqID != "p-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v, want the command through", r)
			}
			release()
			if err := <-h.world.blocked; err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the queued inputs", h.world.inputList, 2) // and nothing else is coming
			if got := h.world.inputList(); len(got) != 2 || got[0].seq != 2 || got[1].seq != 3 {
				t.Fatalf("inputs %+v, want the two that fit", got)
			}
		})
	})
	t.Run("commands", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := newHarness(t, func(d *deps) { d.CommandQueue = 2 })
			c := h.joined(t)
			release := hold(t, h)
			c.send(
				wsconn.Message{
					ReqID: "t-1",
					Data:  &clientv1.TakeLoot{Picks: []*clientv1.LootPick{{Pouch: 1, Item: 1}}},
				},
			)
			if err := <-h.world.blocked; err != nil {
				t.Fatal(err)
			}
			c.send(wsconn.Message{ReqID: "p-1", Data: &clientv1.PartyLeave{}})
			c.send(wsconn.Message{ReqID: "p-2", Data: &clientv1.PartyLeave{}})
			c.send(wsconn.Message{ReqID: "p-3", Data: &clientv1.PartyLeave{}})
			if r := c.expect(
				"Response",
			); r.ReqID != "p-3" ||
				r.Data.(*clientv1.Response).Code != int32(transport.RateLimited.Code) {
				t.Fatalf("response %+v, want the third command refused", r)
			}
			c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
			waitFor(t, "the input past the full command queue", h.world.inputList, 1)
			release()
			if err := <-h.world.blocked; err != nil {
				t.Fatal(err)
			}
		})
	})
}

// A command the world holds, as a take waiting on the item module, never holds the player's actions: their inputs, skills and portal go on, in order, and the take answers once the world does.
func TestASlowCommandNeverHoldsThePlayersActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		c := h.joined(t)
		h.world.mu.Lock()
		h.world.block, h.world.blocked = make(chan struct{}), make(chan error, 2)
		h.world.mu.Unlock()
		release := sync.OnceFunc(func() { close(h.world.block) })
		t.Cleanup(release) // a failure still lets the held take end
		c.send(wsconn.Message{ReqID: "t-1", Data: &clientv1.TakeLoot{Picks: []*clientv1.LootPick{{Pouch: 1, Item: 1}}}})
		if err := <-h.world.blocked; err != nil { // the world holds the take
			t.Fatal(err)
		}
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
		c.send(wsconn.Message{ReqID: "s-1", Seq: 1, Data: &clientv1.UseSkill{Skill: "strike"}})
		c.send(wsconn.Message{Seq: 2, Data: &clientv1.Input{}})
		c.send(wsconn.Message{ReqID: "p-1", Seq: 3, Data: &clientv1.EnterPortal{}})
		if r := c.expect("Response"); r.ReqID != "s-1" {
			t.Fatalf("response %+v, want the skill answered while the take waits", r)
		}
		if r := c.expect("Response"); r.ReqID != "p-1" {
			t.Fatalf("response %+v, want the portal press answered behind it", r)
		}
		got := waitFor(t, "the actions behind the take", h.world.callList, 4)
		if want := []string{
			"take",
			"input 1",
			"input 2",
			"portal",
		}; strings.Join(
			got,
			", ",
		) != strings.Join(
			want,
			", ",
		) {
			t.Fatalf("calls %v while the take waits, want %v", got, want)
		}
		release()
		if err := <-h.world.blocked; err != nil {
			t.Fatal(err)
		}
		if r := c.expect("Response"); r.ReqID != "t-1" {
			t.Fatalf("response %+v, want the take's once the world answered", r)
		}
	})
}

// Actions sent before Hello is answered wait for it, as they did behind it in one queue: none reaches the world before the join.
func TestActionsWaitForHello(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		gate, joining := make(chan struct{}), make(chan struct{}, 1)
		h.world.mu.Lock()
		h.world.joinGate, h.world.joining = gate, joining
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		<-joining
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Input{Right: true}})
		synctest.Wait()
		if got := h.world.inputList(); len(got) != 0 {
			t.Fatalf("inputs %+v before the join answered, want none", got)
		}
		close(gate)
		c.expect("Snapshot")
		waitFor(t, "the input after the join", h.world.inputList, 1)
	})
}

// Closing the connection cancels its command in flight, which is no failure to log.
func TestClosingTheConnectionCancelsItsCommandInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		h := newHarness(t, func(d *deps) { d.Logger = slog.New(slog.NewJSONHandler(logs, nil)) })
		c := h.joined(t)
		h.world.mu.Lock()
		h.world.block, h.world.blocked = make(chan struct{}), make(chan error, 2)
		h.world.mu.Unlock()
		c.send(wsconn.Message{Seq: 1, Data: &clientv1.Attack{}})
		if err := <-h.world.blocked; err != nil {
			t.Fatal(err)
		}
		_ = c.c.Close(websocket.StatusNormalClosure, "bye")
		select {
		case err := <-h.world.blocked:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("the attack stopped with %v, want canceled", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the attack in flight was never cancelled")
		}
		waitFor(t, "the leave", h.world.leaves, 1)
		if strings.Contains(logs.String(), "command failed") {
			t.Fatalf("the cancelled attack was logged as a failure: %s", logs.String())
		}
	})
}

func TestDrainKicksEveryConnectionAsServerRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		ayla := h.joined(t)
		bruno := h.dial(t)
		bruno.hello(tokenBob, brunoID)
		bruno.expect("Snapshot")
		silent := h.dial(t) // connected, no Hello yet
		drained := make(chan struct{})
		go func() { defer close(drained); h.streams.Drain(context.Background()) }()
		for _, c := range []*client{ayla, bruno, silent} {
			c.expectKick(clientv1.KickReason_KICK_REASON_SERVER_RESTART)
		}
		select {
		case <-drained:
		case <-time.After(5 * time.Second):
			t.Fatal("Drain did not return once every connection closed")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, res, err := websocket.Dial(ctx, serverURL, &websocket.DialOptions{HTTPClient: h.http})
		if err == nil || res == nil || res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("a new connection while draining: err %v, response %v", err, res)
		}
		if left := waitFor(t, "the leaves", h.world.leaves, 2); len(left) != 2 {
			t.Fatalf("left %+v", left)
		}
	})
}

// Drain returns once each connection's close has taken its player off the map, so no Leave is cut by the exit.
func TestDrainWaitsForEachClosesLeave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		ayla := h.joined(t)
		gate := make(chan struct{})
		h.world.mu.Lock()
		h.world.leaveGate = gate
		h.world.mu.Unlock()
		drained := make(chan struct{})
		go func() { defer close(drained); h.streams.Drain(context.Background()) }()
		ayla.expectKick(clientv1.KickReason_KICK_REASON_SERVER_RESTART)
		time.Sleep(time.Second) // Drain polls while the Leave waits in the world
		select {
		case <-drained:
			t.Fatal("Drain returned while the close's Leave was still on its way")
		default:
		}
		close(gate)
		select {
		case <-drained:
		case <-time.After(5 * time.Second):
			t.Fatal("Drain did not return once the Leave was in")
		}
	})
}

// Drain waits too for a ghost's Leave still on its way, so the exit cuts no background job short.
func TestDrainWaitsForAGhostsLeave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		gate := make(chan struct{})
		h.world.mu.Lock()
		h.world.leaveGate = gate
		h.world.mu.Unlock()
		h.world.deliveries.send(frameTo(brunoID, "c-ghost", 9, 0))
		synctest.Wait()
		drained := make(chan struct{})
		go func() { defer close(drained); h.streams.Drain(context.Background()) }()
		time.Sleep(time.Second)
		select {
		case <-drained:
			t.Fatal("Drain returned while a ghost's Leave was still on its way")
		default:
		}
		close(gate)
		select {
		case <-drained:
		case <-time.After(5 * time.Second):
			t.Fatal("Drain did not return once the ghost's Leave was in")
		}
		if left := waitFor(t, "the ghost's leave", h.world.leaves, 1); len(left) != 1 {
			t.Fatalf("leaves %v, want the ghost's", left)
		}
	})
}

func TestTheFirstSubscriptionIsNotABreak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Subscribed arrives while the first join is in flight: one join, one Snapshot.
		fw := newFakeWorld()
		fw.hold = make(chan struct{})
		h := newHarnessOn(t, fw)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		c.send(wsconn.Message{Data: &clientv1.Ping{ClientTime: 1}})
		c.expect("Pong")
		time.Sleep(time.Second) // a rejoin, at once or after a backoff, would be in by now
		synctest.Wait()
		if n := len(h.world.joins()); n != 1 {
			t.Fatalf("%d joins: the first subscription was taken for a break", n)
		}
	})
}

// fakeConn is a connection the test drives the handler's callbacks with.
type fakeConn struct{ id string }

func (c fakeConn) ID() string                  { return c.id }
func (fakeConn) Send(wsconn.Message) error     { return nil }
func (fakeConn) Close(code int, reason string) {}

// A push the codec cannot encode is a programming error: its close is logged as one, with the type.
func TestAnEncodeFailureIsLoggedAsAnError(t *testing.T) {
	logs := &lockedBuffer{}
	d := deps{
		ID:           "gw-test",
		Logger:       slog.New(slog.NewJSONHandler(logs, nil)),
		HelloTimeout: time.Minute,
		CommandQueue: 4,
		Limits:       shippedLimits(),
		Traces:       traces,
	}
	_, handler := d.build()
	h := handler.(*transport.Server)
	c := fakeConn{id: "conn-1"}
	state := h.OnOpen(c)
	h.OnClose(
		c,
		state,
		&wsconn.CloseError{
			Code:   wsconn.CloseInternal,
			Reason: "internal error",
			Err:    fmt.Errorf("%w: Snapshot: invalid UTF-8", wsconn.ErrEncode),
		},
	)
	got := logs.String()
	for _, want := range []string{`"level":"ERROR"`, `"conn":"conn-1"`, `Snapshot: invalid UTF-8`} {
		if !strings.Contains(got, want) {
			t.Fatalf("log lacks %s: %s", want, got)
		}
	}
}

func TestPointsCommandsAnswerOnceTheWorldApplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		h.world.mu.Lock()
		h.world.chars[aylaID].view.Sheet = world.Sheet{
			Primary: gamedata.Stats{STR: 12},
			Derived: progression.Derived{
				PhysicalAttack: 20.5,
				MagicAttack:    8.5,
				MagicDefense:   10,
				HPRegen:        0.5,
				MoveSpeed:      0.007,
			},
			DerivedSkills:     progression.Derived{HPRegen: 0.6},
			Points:            world.Points{Unspent: 5},
			AttackLengthTicks: 12,
			Skills:            world.Skills{Unspent: 4, Points: map[string]int{"second_wind": 1}},
		}
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		s := c.expect("Welcome").Data.(*clientv1.Welcome).GetCharacter().GetSheet()
		if sk := s.GetSkills(); sk.GetUnspent() != 4 || sk.GetInvested()["second_wind"] != 1 ||
			s.GetDerivedSkills().GetHpRegen() != 0.6 {
			t.Fatalf("welcome sheet %+v; want the skill points and the skills' share", s)
		}
		if p := s.GetPoints(); p.GetUnspent() != 5 || !p.GetFreeResetLeft() || s.GetAttackLengthTicks() != 12 ||
			s.GetDerived().
				GetMagicAttack() !=
				8.5 || s.GetDerived().GetMagicDefense() != 10 || s.GetDerived().GetHpRegen() != 0.5 || s.GetDerived().GetMoveSpeed() != 0.007 {
			t.Fatalf("welcome sheet %+v; want the points, the cooldown and the new derived stats", s)
		}
		c.expect("Snapshot")

		part(t, "SpendPoints and ResetPoints go to the world as the sender, answering once they applied", func() {
			c.send(
				wsconn.Message{
					ReqID: "p-1",
					Data:  &clientv1.SpendPoints{ExpectedUnspent: 5, Points: &clientv1.Stats{Str: 3, Vit: 2}},
				},
			)
			c.send(wsconn.Message{ReqID: "p-2", Data: &clientv1.ResetPoints{ExpectedUnspent: 0}})
			for _, req := range []string{"p-1", "p-2"} {
				if r := c.expect("Response"); r.ReqID != req || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to %s", r, req)
				}
			}
			spends, resets := h.world.pointsCalls()
			if len(spends) != 1 || spends[0].p.Character != aylaID ||
				spends[0].p.Conn != connectionOf(h.world, aylaID) ||
				spends[0].expected != 5 ||
				spends[0].points.STR != 3 ||
				spends[0].points.VIT != 2 {
				t.Fatalf("spends %+v", spends)
			}
			if len(resets) != 1 || resets[0].expected != 0 || resets[0].p.Character != aylaID {
				t.Fatalf("resets %+v", resets)
			}
		})
		part(t, "SpendSkillPoints goes to the world as the sender, answering once it applied", func() {
			time.Sleep(time.Second) // under the points limit of 2 a second
			c.send(
				wsconn.Message{
					ReqID: "s-1",
					Data: &clientv1.SpendSkillPoints{
						ExpectedUnspent: 4,
						Points:          map[string]int32{"strike": 3, "spark": 1},
					},
				},
			)
			if r := c.expect("Response"); r.ReqID != "s-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v, want ok to s-1", r)
			}
			invests := h.world.skillPointsCalls()
			if len(invests) != 1 || invests[0].p.Character != aylaID || invests[0].expected != 4 ||
				invests[0].points["strike"] != 3 || invests[0].points["spark"] != 1 {
				t.Fatalf("skill point spends %+v", invests)
			}
		})
		part(t, "ChooseTrait goes to the world as the sender, answering once it applied", func() {
			time.Sleep(time.Second) // under the points limit of 2 a second
			c.send(wsconn.Message{ReqID: "t-1", Data: &clientv1.ChooseTrait{Skill: "strike", Trait: "concussion"}})
			if r := c.expect("Response"); r.ReqID != "t-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v, want ok to t-1", r)
			}
			if traits := h.world.traitCalls(); len(traits) != 1 || traits[0].p.Character != aylaID ||
				traits[0].skill != "strike" ||
				traits[0].trait != "concussion" {
				t.Fatalf("trait choices %+v", traits)
			}
		})
		part(t, "a refusal answers the world's rule", func() {
			for _, tt := range []struct {
				rule error
				msg  proto.Message
				want transport.Public
			}{
				{kernel.ErrPointsChanged, &clientv1.SpendPoints{ExpectedUnspent: 5, Points: &clientv1.Stats{Str: 1}}, pubOf(kernel.ErrPointsChanged)},
				{kernel.ErrNotEnoughPoints, &clientv1.SpendPoints{ExpectedUnspent: 5, Points: &clientv1.Stats{Str: 9}}, pubOf(kernel.ErrNotEnoughPoints)},
				{kernel.ErrBadPoints, &clientv1.SpendPoints{ExpectedUnspent: 5, Points: &clientv1.Stats{Str: -1}}, pubOf(kernel.ErrBadPoints)},
				{kernel.ErrNoFreeReset, &clientv1.ResetPoints{ExpectedUnspent: 5}, pubOf(kernel.ErrNoFreeReset)},
				{kernel.ErrSkillPointsChanged, &clientv1.SpendSkillPoints{ExpectedUnspent: 4, Points: map[string]int32{"strike": 1}}, pubOf(kernel.ErrSkillPointsChanged)},
				{kernel.ErrNotEnoughSkillPoints, &clientv1.SpendSkillPoints{ExpectedUnspent: 4, Points: map[string]int32{"strike": 9}}, pubOf(kernel.ErrNotEnoughSkillPoints)},
				{kernel.ErrSkillNotLearnable, &clientv1.SpendSkillPoints{ExpectedUnspent: 4, Points: map[string]int32{"fireball": 1}}, pubOf(kernel.ErrSkillNotLearnable)},
				{kernel.ErrSkillLocked, &clientv1.SpendSkillPoints{ExpectedUnspent: 4, Points: map[string]int32{"charge": 1}}, pubOf(kernel.ErrSkillLocked)},
				{kernel.ErrBadSkillPoints, &clientv1.SpendSkillPoints{ExpectedUnspent: 4, Points: map[string]int32{"strike": -1}}, pubOf(kernel.ErrBadSkillPoints)},
				{kernel.ErrInCombat, &clientv1.ChooseTrait{Skill: "strike", Trait: "concussion"}, pubOf(kernel.ErrInCombat)},
			} {
				time.Sleep(time.Second) // under the points limit of 2 a second
				h.world.failPoints(refusal(tt.rule))
				c.send(wsconn.Message{ReqID: "r-" + tt.want.Name, Data: tt.msg})
				if r := c.expect(
					"Response",
				); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
					t.Fatalf("response %+v, want %s", r, tt.want.Name)
				}
			}
			h.world.failPoints(nil)
		})
		part(
			t,
			"UseSkill goes to the world as the sender with its aim, lock, way and input seq, answering once the tick resolved it, or with its refusal",
			func() {
				c.send(
					wsconn.Message{
						Seq:   7,
						ReqID: "u-1",
						Data: &clientv1.UseSkill{
							Skill:     "strike",
							ChainRoot: "strike",
							Aim:       -1.5,
							Target:    "m:9",
							Way:       &clientv1.SkillWay{X: 0.6, Z: -0.8, Length: 4.25},
						},
					},
				)
				if r := c.expect("Response"); r.ReqID != "u-1" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to u-1", r)
				}
				if casts := h.world.castCalls(); len(casts) != 1 || casts[0].p.Character != aylaID ||
					casts[0].use != (world.SkillUse{Skill: "strike", Root: "strike", Aim: -1.5, Target: world.EntityRef{Mob: 9}, Way: sim.Way{X: 0.6, Z: -0.8, Length: 4.25}}) ||
					casts[0].seq != 7 {
					t.Fatalf("skill uses %+v", casts)
				}
				time.Sleep(time.Second) // under the skill limit of 5 a second
				c.send(
					wsconn.Message{ReqID: "u-nan", Data: &clientv1.UseSkill{Skill: "strike", Aim: float32(math.NaN())}},
				)
				if r := c.expect(
					"Response",
				); r.ReqID != "u-nan" || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(transport.MalformedBody.Code) {
					t.Fatalf("response %+v, want MALFORMED_BODY to an aim that is not a number", r)
				}
				if casts := h.world.castCalls(); len(casts) != 1 {
					t.Fatalf("skill uses %+v, want the NaN aim kept from the world", casts)
				}
				for _, tt := range []struct {
					rule error
					want transport.Public
				}{
					{kernel.ErrSkillNotLearned, pubOf(kernel.ErrSkillNotLearned)},
					{kernel.ErrSkillPassive, pubOf(kernel.ErrSkillPassive)},
					{kernel.ErrSkillCoolingDown, pubOf(kernel.ErrSkillCoolingDown)},
					{kernel.ErrNotEnoughEnergy, pubOf(kernel.ErrNotEnoughEnergy)},
					{kernel.ErrSkillWaiting, pubOf(kernel.ErrSkillWaiting)},
					{kernel.ErrCantAct, pubOf(kernel.ErrCantAct)},
					{kernel.ErrSilenced, pubOf(kernel.ErrSilenced)},
				} {
					time.Sleep(time.Second) // under the skill limit of 5 a second
					h.world.failCasts(refusal(tt.rule))
					c.send(wsconn.Message{ReqID: "r-" + tt.want.Name, Data: &clientv1.UseSkill{Skill: "strike"}})
					if r := c.expect(
						"Response",
					); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
						r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
						t.Fatalf("response %+v, want %s", r, tt.want.Name)
					}
				}
				h.world.failCasts(nil)
			},
		)
		part(
			t,
			"Teleport goes to the world as the sender with its waypoint and input seq, answering once its channel started, or with its refusal",
			func() {
				c.send(wsconn.Message{Seq: 11, ReqID: "t-1", Data: &clientv1.Teleport{Waypoint: "west"}})
				if r := c.expect("Response"); r.ReqID != "t-1" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to t-1", r)
				}
				if got := h.world.teleportCalls(); len(got) != 1 || got[0].p.Character != aylaID ||
					got[0].waypoint != "west" ||
					got[0].seq != 11 {
					t.Fatalf("teleports %+v", got)
				}
				for _, tt := range []struct {
					rule error
					want transport.Public
				}{
					{kernel.ErrTeleportDead, pubOf(kernel.ErrTeleportDead)},
					{kernel.ErrTeleportBusy, pubOf(kernel.ErrTeleportBusy)},
					{kernel.ErrTeleportUnknownWaypoint, pubOf(kernel.ErrTeleportUnknownWaypoint)},
					{kernel.ErrTeleportNotFound, pubOf(kernel.ErrTeleportNotFound)},
				} {
					time.Sleep(time.Second) // under the teleport limit of 2 a second
					h.world.failTeleports(refusal(tt.rule))
					c.send(wsconn.Message{ReqID: "r-" + tt.want.Name, Data: &clientv1.Teleport{Waypoint: "west"}})
					if r := c.expect(
						"Response",
					); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
						r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
						t.Fatalf("response %+v, want %s", r, tt.want.Name)
					}
				}
				h.world.failTeleports(nil)
			},
		)
		part(
			t,
			"SwitchChannel goes to the world as the sender with its channel and input seq, answering once its channel started, or with its refusal",
			func() {
				time.Sleep(time.Second) // under the teleport limit, which switches share
				c.send(wsconn.Message{Seq: 12, ReqID: "s-1", Data: &clientv1.SwitchChannel{Channel: 3}})
				if r := c.expect("Response"); r.ReqID != "s-1" || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to s-1", r)
				}
				if got := h.world.switchCalls(); len(got) != 1 || got[0].p.Character != aylaID || got[0].channel != 3 ||
					got[0].seq != 12 {
					t.Fatalf("switches %+v", got)
				}
				for _, tt := range []struct {
					rule error
					want transport.Public
				}{
					{kernel.ErrNotARegion, pubOf(kernel.ErrNotARegion)},
					{kernel.ErrSameChannel, pubOf(kernel.ErrSameChannel)},
					{kernel.ErrNoSuchChannel, pubOf(kernel.ErrNoSuchChannel)},
					{kernel.ErrChannelFull, pubOf(kernel.ErrChannelFull)},
				} {
					time.Sleep(time.Second)
					h.world.failTeleports(refusal(tt.rule))
					c.send(wsconn.Message{ReqID: "r-" + tt.want.Name, Data: &clientv1.SwitchChannel{Channel: 2}})
					if r := c.expect(
						"Response",
					); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
						r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
						t.Fatalf("response %+v, want %s", r, tt.want.Name)
					}
				}
				h.world.failTeleports(nil)
			},
		)
		part(t, "Channels answers with the region's open channels and the cap", func() {
			h.world.mu.Lock()
			h.world.channels = world.Channels{
				Open: []world.ChannelLoad{{Channel: 1, Players: 150}, {Channel: 2, Players: 7}},
				Cap:  150,
			}
			h.world.mu.Unlock()
			c.send(wsconn.Message{ReqID: "c-1", Data: &clientv1.Channels{}})
			r := c.expect("Response")
			got := r.Data.(*clientv1.Response)
			want := []*clientv1.ChannelLoad{{Channel: 1, Players: 150}, {Channel: 2, Players: 7}}
			if r.ReqID != "c-1" || !got.GetOk() || got.GetChannels().GetCap() != 150 ||
				len(got.GetChannels().GetChannels()) != 2 ||
				!proto.Equal(got.GetChannels().GetChannels()[0], want[0]) ||
				!proto.Equal(got.GetChannels().GetChannels()[1], want[1]) {
				t.Fatalf("response %+v, want the two channels of 150", r)
			}
		})
		part(t, "Bosses answers with each of the region's area bosses, up or its time back", func() {
			h.world.mu.Lock()
			h.world.bosses = []world.AreaBoss{{Area: "west", BackIn: 90 * time.Second}, {Area: "east", Up: true}}
			h.world.mu.Unlock()
			c.send(wsconn.Message{ReqID: "b-1", Data: &clientv1.Bosses{}})
			r := c.expect("Response")
			got := r.Data.(*clientv1.Response).GetBosses().GetBosses()
			want := []*clientv1.AreaBoss{{Area: "west", BackInMs: 90000}, {Area: "east", Up: true}}
			if r.ReqID != "b-1" || !r.Data.(*clientv1.Response).GetOk() || len(got) != 2 ||
				!proto.Equal(got[0], want[0]) ||
				!proto.Equal(got[1], want[1]) {
				t.Fatalf("response %+v, want the west's back in 90 s and the east's up", r)
			}
		})
		part(t, "Promote goes to the world as the sender, answering once applied, or with its refusal", func() {
			c.send(wsconn.Message{ReqID: "p-1", Data: &clientv1.Promote{NpcId: "warrior_trainer", Class: "warrior"}})
			if r := c.expect("Response"); r.ReqID != "p-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v, want ok to p-1", r)
			}
			if got := h.world.promoteCalls(); len(got) != 1 || got[0].p.Character != aylaID ||
				got[0].npc != "warrior_trainer" ||
				got[0].class != "warrior" {
				t.Fatalf("promotes %+v", got)
			}
			for _, tt := range []struct {
				rule error
				want transport.Public
			}{
				{kernel.ErrPromotionConditionsUnmet, pubOf(kernel.ErrPromotionConditionsUnmet)},
				{kernel.ErrNotYourNextClass, pubOf(kernel.ErrNotYourNextClass)},
				{kernel.ErrNpcOutOfReach, pubOf(kernel.ErrNpcOutOfReach)},
				{kernel.ErrNotAtAGate, pubOf(kernel.ErrNotAtAGate)},
			} {
				time.Sleep(time.Second) // under the dialog limit
				h.world.failPromotes(refusal(tt.rule))
				c.send(
					wsconn.Message{
						ReqID: "r-" + tt.want.Name,
						Data:  &clientv1.Promote{NpcId: "warrior_trainer", Class: "warrior"},
					},
				)
				if r := c.expect(
					"Response",
				); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
					t.Fatalf("response %+v, want %s", r, tt.want.Name)
				}
			}
			h.world.failPromotes(nil)
		})
	})
}

// The Welcome carries the skills' timers the world joined the character with, as left on its last checkpoint; one that ran out is left out.
func TestAWelcomeCarriesTheSkillTimersTheWorldJoinedWith(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		h.world.mu.Lock()
		h.world.timers = []skillTimer{
			{skill: "iron_body", left: 40 * time.Second},
			{skill: "iron_body", buff: true, left: 20 * time.Second, points: 2, trait: "iron_wall"},
			{skill: "odd", left: -time.Millisecond},
		}
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		want := []*clientv1.SkillTimer{
			{Skill: "iron_body", Kind: clientv1.SkillTimerKind_SKILL_TIMER_KIND_COOLDOWN, LeftMs: 40_000},
			{
				Skill:  "iron_body",
				Kind:   clientv1.SkillTimerKind_SKILL_TIMER_KIND_BUFF,
				LeftMs: 20_000,
				Points: 2,
				Trait:  "iron_wall",
			},
		}
		if got := c.expect("Welcome").Data.(*clientv1.Welcome).GetSkillTimers(); !slices.EqualFunc(
			got,
			want,
			func(a, b *clientv1.SkillTimer) bool { return proto.Equal(a, b) },
		) {
			t.Fatalf("welcome skill timers %v, want %v", got, want)
		}
	})
}

func TestQuestCommandsAndEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		h.world.mu.Lock()
		h.world.quests = map[string]world.Quest{
			"slime_cleanup":  {Status: world.QuestFinished, TimesFinished: 1},
			"sticky_samples": {Status: world.QuestActive, Progress: []int{0}},
		}
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		want := []*clientv1.QuestState{
			{QuestId: "slime_cleanup", Status: clientv1.QuestStatus_QUEST_STATUS_FINISHED, TimesFinished: 1},
			{QuestId: "sticky_samples", Status: clientv1.QuestStatus_QUEST_STATUS_ACTIVE, Progress: []int32{0}},
		}
		if got := c.expect("Welcome").Data.(*clientv1.Welcome).GetQuests(); !slices.EqualFunc(
			got,
			want,
			func(a, b *clientv1.QuestState) bool { return proto.Equal(a, b) },
		) {
			t.Fatalf("welcome quests %v, want %v", got, want)
		}
		c.expect("Snapshot")

		part(t, "the four commands go to the world as the sender, answering once it applied them", func() {
			c.send(wsconn.Message{ReqID: "q-1", Data: &clientv1.Talk{NpcId: "town_guide"}})
			c.send(
				wsconn.Message{
					ReqID: "q-2",
					Data:  &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "slime_cleanup"},
				},
			)
			c.send(wsconn.Message{ReqID: "q-3", Data: &clientv1.AbandonQuest{QuestId: "slime_cleanup"}})
			c.send(
				wsconn.Message{
					ReqID: "q-4",
					Data:  &clientv1.HandInQuest{NpcId: "town_guide", QuestId: "sticky_samples"},
				},
			)
			for _, req := range []string{"q-1", "q-2", "q-3", "q-4"} {
				if r := c.expect("Response"); r.ReqID != req || !r.Data.(*clientv1.Response).GetOk() {
					t.Fatalf("response %+v, want ok to %s", r, req)
				}
			}
			calls := h.world.questList()
			wantCalls := []questCall{
				{method: "Talk", npc: "town_guide"},
				{method: "AcceptQuest", npc: "town_guide", quest: "slime_cleanup"},
				{method: "AbandonQuest", quest: "slime_cleanup"},
				{method: "HandInQuest", npc: "town_guide", quest: "sticky_samples"},
			}
			if len(calls) != len(wantCalls) {
				t.Fatalf("world calls %+v, want %+v", calls, wantCalls)
			}
			for i, call := range calls {
				if call.p.Character != aylaID || call.p.Conn != connectionOf(h.world, aylaID) {
					t.Fatalf("call %d %+v isn't Ayla's through her connection", i, call)
				}
				call.p = world.Presence{}
				if call != wantCalls[i] {
					t.Fatalf("call %d %+v, want %+v", i, call, wantCalls[i])
				}
			}
		})
		part(t, "the dialog and a changed quest reach the client", func() {
			wantDialog := &clientv1.NpcDialog{
				NpcId: "town_guide",
				Gives: []*clientv1.QuestOffer{
					{QuestId: "slime_cleanup", State: clientv1.QuestOfferState_QUEST_OFFER_STATE_FINISHED},
					{
						QuestId: "sticky_samples",
						State:   clientv1.QuestOfferState_QUEST_OFFER_STATE_CONDITIONS_UNMET,
						Unmet: &clientv1.QuestConditions{
							Level:  2,
							Class:  "warrior",
							Quests: []string{"slime_cleanup"},
						},
					},
				},
				Takes: []*clientv1.QuestTurnIn{{QuestId: "sticky_samples", Ready: true}},
			}
			h.world.push(
				aylaID,
				20,
				world.NpcDialog{
					NPC: "town_guide",
					Gives: []world.QuestOffer{
						{Quest: "slime_cleanup", State: world.OfferFinished},
						{
							Quest: "sticky_samples",
							State: world.OfferUnmet,
							Unmet: world.Unmet{Level: 2, Class: "warrior", Quests: []string{"slime_cleanup"}},
						},
					},
					Takes: []world.QuestTurnIn{{Quest: "sticky_samples", Ready: true}},
				},
			)
			if d := c.expect("NpcDialog"); !proto.Equal(d.Data.(*clientv1.NpcDialog), wantDialog) {
				t.Fatalf("dialog %v, want %v", d.Data, wantDialog)
			}
			for _, tt := range []struct {
				change world.QuestChange
				status world.QuestStatus
				want   *clientv1.QuestChanged
			}{
				{world.QuestProgressed, world.QuestActive, &clientv1.QuestChanged{Change: clientv1.QuestChange_QUEST_CHANGE_PROGRESSED, Quest: &clientv1.QuestState{QuestId: "q", Status: clientv1.QuestStatus_QUEST_STATUS_ACTIVE, Progress: []int32{3, 1}}}},
				{world.QuestAccepted, world.QuestActive, &clientv1.QuestChanged{Change: clientv1.QuestChange_QUEST_CHANGE_ACCEPTED, Quest: &clientv1.QuestState{QuestId: "q", Status: clientv1.QuestStatus_QUEST_STATUS_ACTIVE, Progress: []int32{3, 1}}}},
				{world.QuestHandedIn, world.QuestFinished, &clientv1.QuestChanged{Change: clientv1.QuestChange_QUEST_CHANGE_HANDED_IN, Quest: &clientv1.QuestState{QuestId: "q", Status: clientv1.QuestStatus_QUEST_STATUS_FINISHED, Progress: []int32{3, 1}}}},
				{world.QuestAbandoned, 0, &clientv1.QuestChanged{Change: clientv1.QuestChange_QUEST_CHANGE_ABANDONED, Quest: &clientv1.QuestState{QuestId: "q", Progress: []int32{3, 1}}}},
			} {
				h.world.push(
					aylaID,
					21,
					world.QuestChanged{
						ID:     "q",
						Change: tt.change,
						Quest:  world.Quest{Status: tt.status, Progress: []int{3, 1}},
					},
				)
				if m := c.expect(
					"QuestChanged",
				); m.Tick != 21 ||
					!proto.Equal(m.Data.(*clientv1.QuestChanged), tt.want) {
					t.Fatalf("quest changed %v at %d, want %v", m.Data, m.Tick, tt.want)
				}
			}
		})
		part(t, "a refusal answers the world's rule, and the item module's for a hand-in", func() {
			for _, tt := range []struct {
				err  error
				msg  proto.Message
				want transport.Public
			}{
				{refusal(kernel.ErrNpcOutOfReach), &clientv1.Talk{NpcId: "town_guide"}, pubOf(kernel.ErrNpcOutOfReach)},
				{refusal(kernel.ErrQuestUnavailable), &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "nope"}, pubOf(kernel.ErrQuestUnavailable)},
				{refusal(kernel.ErrQuestConditionsUnmet), &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrQuestConditionsUnmet)},
				{refusal(kernel.ErrQuestAlreadyActive), &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrQuestAlreadyActive)},
				{refusal(kernel.ErrQuestAlreadyFinished), &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "slime_cleanup"}, pubOf(kernel.ErrQuestAlreadyFinished)},
				{refusal(kernel.ErrTooManyQuests), &clientv1.AcceptQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrTooManyQuests)},
				{refusal(kernel.ErrQuestNotReady), &clientv1.HandInQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrQuestNotReady)},
				{refusal(kernel.ErrNotEnoughItems), &clientv1.HandInQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrNotEnoughItems)},
				{refusal(kernel.ErrUseTabFull), &clientv1.HandInQuest{NpcId: "town_guide", QuestId: "sticky_samples"}, pubOf(kernel.ErrUseTabFull)},
			} {
				time.Sleep(time.Second) // under the dialog limit of 5 a second
				h.world.failQuests(tt.err)
				c.send(wsconn.Message{ReqID: "r-" + tt.want.Name, Data: tt.msg})
				if r := c.expect(
					"Response",
				); r.ReqID != "r-"+tt.want.Name || r.Data.(*clientv1.Response).GetOk() ||
					r.Data.(*clientv1.Response).Code != int32(tt.want.Code) {
					t.Fatalf("response %+v, want %s", r, tt.want.Name)
				}
			}
			h.world.failQuests(nil)
		})
		part(t, "the dialog limit allows five at once and refuses the sixth", func() {
			time.Sleep(time.Second)
			for i := range 6 {
				c.send(wsconn.Message{ReqID: fmt.Sprintf("t-%d", i), Data: &clientv1.Talk{NpcId: "town_guide"}})
			}
			// The refused one is answered at once on the read loop, ahead of the queue: match by request ID.
			answers := map[string]int32{} // 0 is ok
			for range 6 {
				m := c.expect("Response")
				answers[m.ReqID] = m.Data.(*clientv1.Response).GetCode()
			}
			if answers["t-5"] != int32(transport.RateLimited.Code) || answers["t-0"] != 0 || answers["t-4"] != 0 ||
				len(answers) != 6 {
				t.Fatalf("answers %v", answers)
			}
		})
	})
}

// A leave or an offline its module refuses for good is logged with the character, tried once, and the character is free for its next connection.
func TestAFailedLeaveOrOfflineIsLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := &lockedBuffer{}
		soc := newFakeSocial()
		soc.offlineErr = errors.New("pq: connection reset")
		h := newHarness(t, func(d *deps) {
			d.Social = soc
			d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
		})
		h.world.mu.Lock()
		h.world.leaveErr = refusal(kernel.ErrNoMap)
		h.world.mu.Unlock()
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		_ = c.c.Close(websocket.StatusNormalClosure, "bye")
		time.Sleep(time.Second)
		synctest.Wait()
		for _, msg := range []string{"world leave failed", "social offline failed"} {
			found := 0
			for line := range strings.Lines(logs.String()) {
				if !strings.Contains(line, `"msg":"`+msg+`"`) {
					continue
				}
				found++
				if !strings.Contains(line, aylaID.String()) {
					t.Errorf("%q without Ayla's ID: %s", msg, line)
				}
			}
			if found == 0 {
				t.Errorf("no %q in the log %s", msg, logs.String())
			}
		}
		if got := h.world.leaves(); len(got) != 1 || got[0].Character != aylaID {
			t.Fatalf("leaves %+v; want Ayla's one, refused for good and not tried again", got)
		}
		again := h.dial(t)
		again.hello(tokenAlice, aylaID)
		again.expect("Snapshot")
	})
}

// The wardrobe's commands: AddToWardrobe goes to the item module as the sender and answers with the slot it took from; SetLook goes to the world with every pick and answers once applied, or with the world's refusal.
func TestTheWardrobesCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		plate := item.Item{ID: kernel.NewItemID(), TemplateID: "piece.knight_plate", Tab: "etc", Slot: 4, Quantity: 2}
		items := &fakeItems{
			inventory: []item.Item{plate},
			revision:  4,
			piece:     "knight_plate",
			changed: []item.Slot{
				{
					Tab:  "etc",
					Slot: 4,
					Item: &item.Item{ID: plate.ID, TemplateID: plate.TemplateID, Tab: "etc", Slot: 4, Quantity: 1},
				},
			},
		}
		h := newHarness(t, func(d *deps) { d.Items = items })
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		part(t, "AddToWardrobe answers with the slot it took one from, and tells of the piece it made", func() {
			c.send(
				wsconn.Message{
					ReqID: "w-1",
					Data:  &clientv1.AddToWardrobe{IdempotencyKey: "k-1", ItemId: plate.ID.String()},
				},
			)
			got := c.expectEach(
				"PiecesAdded",
				"Response",
				"InventoryChanged",
			) // the push comes on the session's stream, the answer on the request's
			added := got["PiecesAdded"].Data.(*clientv1.PiecesAdded)
			if p := added.GetPieces(); len(p) != 1 || p[0].GetId() != "knight_plate" || p[0].GetCause() != "item" {
				t.Fatalf("pieces added %+v", added)
			}
			if r := got["Response"]; r.ReqID != "w-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v", r)
			}
			ic := got["InventoryChanged"].Data.(*clientv1.InventoryChanged)
			if len(ic.Slots) != 1 || ic.Slots[0].GetItem().GetQuantity() != 1 || ic.Revision != 4 {
				t.Fatalf("inventory changed %+v", ic)
			}
			items.mu.Lock()
			defer items.mu.Unlock()
			if w := items.wardrobe; len(w) != 1 || w[0].req.Key != "k-1" || w[0].req.ItemID != plate.ID ||
				w[0].actor.Character != aylaID ||
				w[0].actor.Account != alice {
				t.Fatalf("wardrobe calls %+v", w)
			}
		})
		part(t, "a piece the wardrobe has answers PIECE_COLLECTED, and tells of none", func() {
			time.Sleep(time.Second) // under the inventory limit
			items.err = refusal(kernel.ErrPieceCollected)
			c.send(
				wsconn.Message{
					ReqID: "w-2",
					Data:  &clientv1.AddToWardrobe{IdempotencyKey: "k-2", ItemId: plate.ID.String()},
				},
			)
			time.Sleep(time.Second) // past the session's flush: a push the refusal made is on the wire before the Pong
			c.send(wsconn.Message{ReqID: "p-1", Data: &clientv1.Ping{}})
			var answer *clientv1.Response
			for m, status := c.read(); m.Type != "Pong"; m, status = c.read() { // every message from the add to the Pong
				if status != -1 || m.Type == "PiecesAdded" {
					t.Fatalf("a refused add: %s, closed %d", m.Type, status)
				}
				if r, ok := m.Data.(*clientv1.Response); ok && m.ReqID == "w-2" {
					answer = r
				}
			}
			if answer == nil || answer.GetOk() || answer.Code != int32(pubOf(kernel.ErrPieceCollected).Code) {
				t.Fatalf("response %+v", answer)
			}
			items.err = nil
		})
		part(t, "SetLook carries every pick to the world as the sender", func() {
			look := &clientv1.Look{
				Outfit:       "knight_plate",
				Headwear:     "knight_helm",
				Face:         "round_glasses",
				Weapon:       "greatsword",
				Wings:        "bat_wings",
				HideHeadwear: true,
			}
			c.send(wsconn.Message{ReqID: "l-1", Data: &clientv1.SetLook{IdempotencyKey: "k-3", Look: look}})
			if r := c.expect("Response"); r.ReqID != "l-1" || !r.Data.(*clientv1.Response).GetOk() {
				t.Fatalf("response %+v", r)
			}
			want := world.Look{
				Outfit:       "knight_plate",
				Headwear:     "knight_helm",
				Face:         "round_glasses",
				Weapon:       "greatsword",
				Wings:        "bat_wings",
				HideHeadwear: true,
			}
			if got := h.world.lookCalls(); len(got) != 1 || got[0].key != "k-3" || got[0].look != want ||
				got[0].p.Character != aylaID ||
				got[0].p.Conn != connectionOf(h.world, aylaID) {
				t.Fatalf("looks %+v", got)
			}
		})
		part(t, "a look in combat answers IN_COMBAT", func() {
			time.Sleep(time.Second)
			h.world.failEquips(refusal(kernel.ErrInCombat))
			c.send(wsconn.Message{ReqID: "l-2", Data: &clientv1.SetLook{IdempotencyKey: "k-4", Look: &clientv1.Look{}}})
			if r := c.expect("Response").Data.(*clientv1.Response); r.GetOk() ||
				r.Code != int32(pubOf(kernel.ErrInCombat).Code) {
				t.Fatalf("response %+v", r)
			}
			h.world.failEquips(nil)
		})
	})
}

// The shop's commands go to the world, which checks the shopkeeper and answers once the player has the slots and the gold: ShopOpen answers with the stock and the buy-back list, and a refusal reaches the player as its code.
func TestTheShopsCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sale := world.ShopSale{
			ID:       uuidv7.New(),
			Template: "wooden_sword",
			Quantity: 1,
			Price:    56,
			Stats:    &progression.ItemStats{PhysicalAttack: 11},
		}
		h := newHarness(t)
		h.world.opened = world.ShopOpened{
			Shop:  world.Shop{Items: []world.ShopItem{{Template: "red_potion", Price: 30}}},
			Sales: []world.ShopSale{sale},
		}
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		part(t, "ShopOpen answers with the stock at its prices and the buy-back list with its rolls", func() {
			c.send(wsconn.Message{ReqID: "s-1", Data: &clientv1.ShopOpen{NpcId: "willowbrook_shopkeeper"}})
			r := c.expect("Response").Data.(*clientv1.Response)
			stock := r.GetShop()
			if !r.GetOk() || len(stock.GetItems()) != 1 || stock.GetItems()[0].GetTemplate() != "red_potion" ||
				stock.GetItems()[0].GetPrice() != 30 {
				t.Fatalf("the open: %+v", r)
			}
			if b := stock.GetBuyBack(); len(b) != 1 || b[0].GetSaleId() != sale.ID.String() || b[0].GetPrice() != 56 ||
				b[0].GetStats().GetPhysicalAttack() != 11 {
				t.Fatalf("the buy-back list %+v", b)
			}
		})
		part(t, "a buy, a sale and a buy-back go to the world as sent, under their keys", func() {
			item2 := kernel.NewItemID()
			for i, m := range []proto.Message{
				&clientv1.ShopBuy{IdempotencyKey: "k-1", NpcId: "willowbrook_shopkeeper", Template: "red_potion", Quantity: 3},
				&clientv1.ShopSell{IdempotencyKey: "k-2", NpcId: "willowbrook_shopkeeper", ItemIds: []string{item2.String()}},
				&clientv1.ShopBuyBack{IdempotencyKey: "k-3", NpcId: "willowbrook_shopkeeper", SaleId: sale.ID.String()},
			} {
				time.Sleep(time.Second) // under the inventory limit
				c.send(wsconn.Message{ReqID: "b-" + strconv.Itoa(i), Data: m})
				if r := c.expect("Response").Data.(*clientv1.Response); !r.GetOk() {
					t.Fatalf("%T: %+v", m, r)
				}
			}
			calls := h.world.shopCalls[1:]
			if len(calls) != 3 || calls[0].method != "ShopBuy" || calls[0].template != "red_potion" ||
				calls[0].quantity != 3 ||
				calls[0].key != "k-1" ||
				calls[1].method != "ShopSell" ||
				len(calls[1].items) != 1 ||
				calls[1].items[0] != item2 ||
				calls[2].method != "ShopBuyBack" ||
				calls[2].sale != sale.ID {
				t.Fatalf("the world got %+v", calls)
			}
		})
		part(t, "the world's refusal reaches the player as its code, for each command", func() {
			h.world.mu.Lock()
			h.world.shopErr = kernel.ErrNpcOutOfReach
			h.world.mu.Unlock()
			for i, m := range []proto.Message{
				&clientv1.ShopOpen{NpcId: "willowbrook_shopkeeper"},
				&clientv1.ShopBuy{IdempotencyKey: "k-4", NpcId: "willowbrook_shopkeeper", Template: "red_potion", Quantity: 1},
				&clientv1.ShopSell{IdempotencyKey: "k-5", NpcId: "willowbrook_shopkeeper", ItemIds: []string{kernel.NewItemID().String()}},
				&clientv1.ShopBuyBack{IdempotencyKey: "k-6", NpcId: "willowbrook_shopkeeper", SaleId: sale.ID.String()},
			} {
				time.Sleep(time.Second)
				c.send(wsconn.Message{ReqID: "o-" + strconv.Itoa(i), Data: m})
				r := c.expect("Response").Data.(*clientv1.Response)
				if r.GetOk() || r.GetCode() != int32(pubOf(kernel.ErrNpcOutOfReach).Code) {
					t.Fatalf("%T out of reach: %+v", m, r)
				}
			}
		})
	})
}

// The marketplace's commands go to the world, which checks the broker and answers once the player has the slots and the gold: a browse and the seller's own list answer with every listing's fields, and a refusal reaches the player as its code.
func TestTheMarketsCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		listing := world.Listing{
			ID:       uuidv7.New(),
			Seller:   kernel.NewCharacterID(),
			Template: "iron_sword",
			Quantity: 1,
			Price:    400,
			Stats:    &progression.ItemStats{PhysicalAttack: 11},
			State:    "open",
			ListedAt: now,
			Expires:  now.Add(time.Hour),
			Fee:      0,
		}
		h := newHarness(t)
		h.world.listings = []world.Listing{listing}
		h.world.mine = world.MarketMine{
			Listings: []world.Listing{listing},
			Waiting:  []world.WaitingItem{{Item: kernel.NewItemID(), Template: "slime_gel", Quantity: 3}},
		}
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Welcome")
		c.expect("Snapshot")
		part(t, "MarketSearch answers with the listings and their rolls, and passes every filter", func() {
			c.send(
				wsconn.Message{
					ReqID: "m-1",
					Data: &clientv1.MarketSearch{
						NpcId:    "willowbrook_broker",
						Kinds:    []string{"weapon"},
						Name:     "sword",
						MinLevel: 3,
						MaxPrice: 500,
						Stat:     "physical_attack",
						MinStat:  5,
						Sort:     "price",
						Page:     2,
					},
				},
			)
			r := c.expect("Response").Data.(*clientv1.Response)
			l := r.GetMarket().GetListings()
			if !r.GetOk() || len(l) != 1 || l[0].GetListingId() != listing.ID.String() || l[0].GetPrice() != 400 ||
				l[0].GetStats().GetPhysicalAttack() != 11 ||
				l[0].GetExpiresAtMs() != listing.Expires.UnixMilli() ||
				l[0].GetSellerId() != listing.Seller.String() {
				t.Fatalf("the browse: %+v", r)
			}
			got := h.world.shopCalls[0].search
			if got.Name != "sword" || got.MinLevel != 3 || got.MaxPrice != 500 || got.Stat != "physical_attack" ||
				got.MinStat != 5 ||
				got.Sort != "price" ||
				got.Page != 2 ||
				len(got.Kinds) != 1 ||
				got.Kinds[0] != "weapon" {
				t.Fatalf("the world was asked %+v", got)
			}
		})
		part(t, "MarketMine answers with the player's listings and what waits at Collect", func() {
			time.Sleep(time.Second)
			c.send(wsconn.Message{ReqID: "m-2", Data: &clientv1.MarketMine{NpcId: "willowbrook_broker"}})
			r := c.expect("Response").Data.(*clientv1.Response)
			if m := r.GetMine(); !r.GetOk() || len(m.GetListings()) != 1 || len(m.GetWaiting()) != 1 ||
				m.GetWaiting()[0].GetTemplate() != "slime_gel" ||
				m.GetWaiting()[0].GetQuantity() != 3 {
				t.Fatalf("the seller's own: %+v", r)
			}
		})
		part(t, "a listing, an unlisting, a buy and a collect go to the world as sent, under their keys", func() {
			item := kernel.NewItemID()
			for i, m := range []proto.Message{
				&clientv1.MarketList{IdempotencyKey: "k-1", NpcId: "willowbrook_broker", ItemId: item.String(), Quantity: 2, Price: 90},
				&clientv1.MarketUnlist{IdempotencyKey: "k-2", NpcId: "willowbrook_broker", ListingId: listing.ID.String()},
				&clientv1.MarketBuy{IdempotencyKey: "k-3", NpcId: "willowbrook_broker", ListingId: listing.ID.String()},
				&clientv1.MarketCollect{IdempotencyKey: "k-4", NpcId: "willowbrook_broker"},
			} {
				time.Sleep(time.Second) // under the inventory limit
				c.send(wsconn.Message{ReqID: "c-" + strconv.Itoa(i), Data: m})
				if r := c.expect("Response").Data.(*clientv1.Response); !r.GetOk() {
					t.Fatalf("%T: %+v", m, r)
				}
			}
			calls := h.world.shopCalls[2:]
			if len(calls) != 4 || calls[0].method != "MarketList" || calls[0].item != item || calls[0].quantity != 2 ||
				calls[0].price != 90 ||
				calls[0].key != "k-1" ||
				calls[1].method != "MarketUnlist" ||
				calls[1].listing != listing.ID ||
				calls[2].method != "MarketBuy" ||
				calls[2].listing != listing.ID ||
				calls[3].method != "MarketCollect" ||
				calls[3].key != "k-4" {
				t.Fatalf("the world got %+v", calls)
			}
		})
		part(t, "a refusal reaches the player as its code, a bad listing ID as LISTING_GONE", func() {
			h.world.mu.Lock()
			h.world.shopErr = kernel.ErrListingGone
			h.world.mu.Unlock()
			time.Sleep(time.Second)
			c.send(
				wsconn.Message{
					ReqID: "r-1",
					Data: &clientv1.MarketBuy{
						IdempotencyKey: "k-5",
						NpcId:          "willowbrook_broker",
						ListingId:      listing.ID.String(),
					},
				},
			)
			r := c.expect("Response").Data.(*clientv1.Response)
			if r.GetOk() || r.GetCode() != int32(pubOf(kernel.ErrListingGone).Code) {
				t.Fatalf("a refused buy: %+v", r)
			}
			time.Sleep(time.Second)
			c.send(
				wsconn.Message{
					ReqID: "r-2",
					Data: &clientv1.MarketUnlist{
						IdempotencyKey: "k-6",
						NpcId:          "willowbrook_broker",
						ListingId:      "not-a-uuid",
					},
				},
			)
			r = c.expect("Response").Data.(*clientv1.Response)
			if r.GetOk() || r.GetCode() != int32(pubOf(kernel.ErrListingGone).Code) {
				t.Fatalf("a bad listing ID: %+v", r)
			}
		})
	})
}

// shippedLimits are config.yaml's ws.limits, the numbers production runs with, which the tests run under too.
var shippedLimits = sync.OnceValue(func() map[string]transport.Rates {
	cfg, err := configload.Load[config.Config](configload.Options{Path: "../../../config/config.yaml", Strict: true})
	if err != nil {
		panic(fmt.Sprintf("the shipped configuration: %v", err))
	}
	limits := make(map[string]transport.Rates, len(cfg.WS.Limits))
	for group, l := range cfg.WS.Limits {
		limits[group] = transport.Rates{PerSecond: l.PerSecond, Burst: l.Burst, PerTick: l.PerTick}
	}
	return limits
})
