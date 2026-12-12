package e2e_test

import (
	"math"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/shared/adminapi"
	"finga/internal/shared/gamedata/load"
	"finga/internal/shared/protocol"
	"finga/internal/shared/sim"
	"finga/pkg/wsconn"
	"finga/test/e2etest"
)

// viewSpeedGrain is what another player's speed on the wire is good to: half a millimetre a second, the wire's whole units (large-regions.md section 5).
const viewSpeedGrain = 0.0005

func TestWalkTogether(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	data, err := load.Dir(s.Data)
	if err != nil {
		t.Fatal(err)
	}
	walk := data.Movement().WalkSpeed
	// A region isn't a town map, so each walks at the walk speed a move speed raises.
	enter := func(username, name, class string) (*e2etest.Player, float64) {
		token, id := s.CreateCharacter(t, username, name, class)
		p := s.Connect(t, id)
		w, _ := p.Hello(token)
		return p, float64(walk * sim.SpeedFactor(w.GetCharacter().GetSheet().GetDerived().GetMoveSpeed()))
	}
	ayla, aylaWalk := enter("alice", "Ayla", "warrior")
	robin, robinWalk := enter("bob", "Robin", "bowman")

	t.Run("M1/both-join-the-town-and-see-each-other", func(t *testing.T) {
		// Robin's snapshot already carried Ayla; Ayla learns of Robin from a delta.
		if _, ok := ayla.Position(robin.ID, 3*time.Second); !ok {
			t.Fatal("Ayla never saw Robin join")
		}
	})

	t.Run("each-sees-the-other-move", func(t *testing.T) {
		ayla.Drain(300 * time.Millisecond) // land and settle
		robin.Drain(300 * time.Millisecond)
		ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{Right: true}})
		v1, ok := robin.Moving(ayla.ID, 3*time.Second)
		if !ok {
			t.Fatal("Robin never saw Ayla move")
		}
		v2, ok := robin.Position(ayla.ID, 3*time.Second)
		if !ok || v2.X <= v1.X || math.Abs(v2.GetVx()-aylaWalk) > viewSpeedGrain || v2.GetHx() != 1 || v2.GetHz() != 0 {
			t.Fatalf("Ayla as Robin sees her: %+v then %+v", v1, v2)
		}
		ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{}})
		robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: &clientv1.Input{Left: true}})
		r1, ok := ayla.Moving(robin.ID, 3*time.Second)
		if !ok || math.Abs(r1.GetVx()+robinWalk) > viewSpeedGrain || r1.GetHx() != -1 || r1.GetHz() != 0 {
			t.Fatalf("Robin as Ayla sees him: %+v", r1)
		}
		robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: &clientv1.Input{}})
	})

	t.Run("faster-inputs-do-not-move-faster", func(t *testing.T) {
		ayla.Drain(400 * time.Millisecond)
		robin.Drain(400 * time.Millisecond)
		// For 20 ticks Ayla sends one input a tick and Robin ten; neither moves more than a sprint's step a tick it ran, the fastest a 2 s walk legally goes.
		type seen struct {
			x    float64
			tick uint64
		}
		at := func(p *e2etest.Player, of string, d time.Duration) (seen, bool) {
			v, tick, ok := p.PositionAt(of, d)
			return seen{v.GetX(), tick}, ok
		}
		var startA, startR seen
		for i := range 20 {
			ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{Right: true}})
			for range 10 {
				robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: &clientv1.Input{Right: true}})
			}
			if i == 0 {
				var ok bool
				if startA, ok = at(robin, ayla.ID, 3*time.Second); !ok {
					t.Fatal("no start position for Ayla")
				}
				if startR, ok = at(ayla, robin.ID, 3*time.Second); !ok {
					t.Fatal("no start position for Robin")
				}
			}
			ayla.Reach(ayla.Tick() + 1) // a tick
		}
		ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{}})
		robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: &clientv1.Input{}})
		// The stop is each state's last change, so the last delta carrying a character is its end position.
		endA, endR := startA, startR
		for v, ok := at(robin, ayla.ID, 500*time.Millisecond); ok; v, ok = at(robin, ayla.ID, 500*time.Millisecond) {
			endA = v
		}
		for v, ok := at(ayla, robin.ID, 500*time.Millisecond); ok; v, ok = at(ayla, robin.ID, 500*time.Millisecond) {
			endR = v
		}
		step := float64(walk*data.Movement().Sprint.Speed) / float64(s.Cfg.World.TickRateHz)
		for _, w := range []struct {
			name     string
			from, to seen
		}{{"Ayla", startA, endA}, {"Robin", startR, endR}} {
			d, ticks := w.to.x-w.from.x, w.to.tick-w.from.tick
			if d <= 3.125 {
				t.Fatalf("%s walked too little: %.2f m", w.name, d)
			}
			if d > float64(ticks+1)*step { // a step's margin
				t.Fatalf("%s moved %.2f m in %d ticks, more than a sprint's %.2f m a tick", w.name, d, ticks, step)
			}
		}
	})
}

// A player who leaves is gone from the sight of those who see him: his removal reaches Ayla, who sees him join, and the world lets him go. The two stand on the spawn, in one cell, so she sees him whatever the runner's speed: a body that has walked out of a player's sight was already taken from it by the Unseen that told her so, and no removal is sent to a player who doesn't see him (TestWalkTogether's players walk apart, and this was once its last subtest: a loaded runner left them out of each other's sight, and the missing removal read as a ghost).
func TestALeavingPlayerIsSeenToGo(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	enter := func(username, name, class string) *e2etest.Player {
		token, id := s.CreateCharacter(t, username, name, class)
		p := s.Connect(t, id)
		p.Hello(token)
		return p
	}
	ayla := enter("alice", "Ayla", "warrior")
	robin := enter("bob", "Robin", "bowman")
	if _, ok := ayla.Position(robin.ID, 3*time.Second); !ok {
		t.Fatal("Ayla never saw Robin join")
	}
	// The world's own view of Robin is the admin API's: it refuses a write to a character the world holds (409), and accepts one to a character it has let go. An empty waypoint write is the probe, and writes nothing.
	admin := adminapi.Client{URL: s.Admin, HTTP: &http.Client{Timeout: 10 * time.Second}}
	held := func() bool {
		status, _ := e2etest.Status(admin.FindWaypoints(t.Context(), robin.Token, robin.ID, nil))
		return status == http.StatusConflict
	}
	// Robin's stream is read dry before he goes, so a writer backed up behind a reader that stopped can't be what keeps him.
	robin.Drain(300 * time.Millisecond)
	if !held() {
		t.Fatal("the world doesn't hold Robin before his close: the probe is no use")
	}
	before := ayla.Tick()
	_ = robin.Conn.Close(websocket.StatusNormalClosure, "bye")
	game := ayla.Game(3 * time.Second)
	// What Ayla's stream did while she waited, so a miss says which of its causes it was: her frames stopped, he went on being seen, or he was dropped from her view without a removal; and whether the world still holds him.
	var deltas int
	var first, last, lastSeen uint64
	var seenAfter, unseen bool
	for {
		m, ok := game.Next()
		if !ok {
			break
		}
		if m.Type == "Delta" {
			d := m.Data.(*clientv1.Delta)
			if slices.Contains(d.RemovedPlayers, robin.ID) {
				return
			}
			if deltas == 0 {
				first = m.Tick
			}
			deltas, last = deltas+1, m.Tick
			for _, v := range d.Players {
				if v.GetId() == robin.ID {
					seenAfter, lastSeen = true, m.Tick
				}
			}
			unseen = unseen || slices.Contains(d.GetUnseen().GetPlayers(), robin.ID)
		}
	}
	// Whether the world let go of him, and how long after the budget it took, tells a close that was never handled from a removal that was lost.
	heldAtBudget := held()
	stillHeld, waited := heldAtBudget, time.Duration(0)
	for start := time.Now(); stillHeld && time.Since(start) < 10*time.Second; {
		time.Sleep(100 * time.Millisecond)
		stillHeld, waited = held(), time.Since(start)
	}
	// A player who joins now (at the spawn Ayla and Robin started from and walked a few metres off, well inside one block of the map's interest cells) is shown everyone the map still holds near the spawn: Robin in that Snapshot is still in the instance, a ghost the registry let go of, and his absence means it removed him and the removal never reached Ayla.
	token, cassID := s.CreateCharacter(t, "cass", "Cass", "warrior")
	cass := s.Connect(t, cassID)
	_, snapshot := cass.Hello(token)
	listed := false
	for _, v := range snapshot.GetPlayers() {
		listed = listed || v.GetId() == robin.ID
	}
	t.Fatalf(
		"Ayla never saw Robin leave: %d deltas came, ticks %d to %d, her last before his close at tick %d; Robin was in her views after his close: %v (last at tick %d); dropped from her view as unseen: %v; the world still held him when the budget ran out: %v, and let him go %s later (10 s or more: never); a player joining after is shown Robin on the map: %v (yes: the instance still holds him, a ghost; no: it removed him and the removal never reached Ayla)",
		deltas,
		first,
		last,
		before,
		seenAfter,
		lastSeen,
		unseen,
		heldAtBudget,
		waited,
		listed,
	)

}

func TestSecondLoginKicksTheFirstEndToEnd(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	first := s.Enter(t, "carol", "Cass", "warrior")
	token := s.Call("POST", "/api/sessions", "", map[string]string{"username": "carol", "password": "correct horse"}).Body["token"].(string)
	second := s.Connect(t, first.ID)
	second.Send(
		wsconn.Message{Data: &clientv1.Hello{Token: token, ProtocolVersion: protocol.Version, CharacterId: first.ID}},
	)
	second.Expect("Snapshot")
	m := first.Expect("Kicked")
	if m.Data.(*clientv1.Kicked).Reason != clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE {
		t.Fatalf("kicked %+v", m.Data)
	}
	if !first.Closed(3 * time.Second) {
		t.Fatal("first connection still open after Kicked")
	}
	// The old token is revoked too (one active session per account).
	s.MustStatus(s.Call("GET", "/api/characters", first.ID, nil), http.StatusUnauthorized)
}
