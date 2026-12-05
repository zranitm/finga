package e2e_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
)

// TestGhostHunt joins and drops a character beside Ayla many times, each time reading whether his removal reached her: the diagnostics of the failing run are printed when one doesn't. Temporary.
func TestGhostHunt(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	token, aylaID := s.CreateCharacter(t, "ghostwatch", "Watcher", "warrior")
	ayla := s.Connect(t, aylaID)
	ayla.Hello(token)
	misses := 0
	for k := range 40 {
		name := fmt.Sprintf("Ghost%02d", k)
		tok, id := s.CreateCharacter(t, fmt.Sprintf("ghost%02d", k), name, "bowman")
		robin := s.Connect(t, id)
		robin.Hello(tok)
		if _, ok := ayla.Position(robin.ID, 3*time.Second); !ok {
			t.Fatalf("round %d: Ayla never saw %s join", k, name)
		}
		robin.Drain(100 * time.Millisecond)
		ayla.Drain(100 * time.Millisecond)
		// As TestWalkTogether leaves them: both walk a second, Robin sending ten inputs a tick, then stop and settle.
		dir := func(right bool) *clientv1.Input { return &clientv1.Input{Right: right, Left: !right} }
		toward := k%2 == 0
		for range 20 {
			ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: dir(toward)})
			for range 10 {
				robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: dir(k%3 != 0)})
			}
			ayla.Reach(ayla.Tick() + 1)
		}
		ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{}})
		robin.Send(wsconn.Message{Seq: robin.NextSeq(), Data: &clientv1.Input{}})
		robin.Drain(300 * time.Millisecond)
		before := ayla.Tick()
		_ = robin.Conn.Close(websocket.StatusNormalClosure, "bye")
		game := ayla.Game(2 * time.Second)
		saw := false
		for {
			m, ok := game.Next()
			if !ok {
				break
			}
			if d, isDelta := m.Data.(*clientv1.Delta); isDelta && slices.Contains(d.RemovedPlayers, robin.ID) {
				saw = true
			}
		}
		ayla.Send(wsconn.Message{Seq: ayla.NextSeq(), Data: &clientv1.Input{}})
		if !saw {
			misses++
			t.Errorf("round %d (%s): Ayla never saw him leave (her last tick before the close: %d)", k, name, before)
		}
	}
	if misses > 0 {
		t.Fatalf("%d of 40 removals never reached Ayla", misses)
	}
}

// TestGhostBacklog is M1's reading with her socket left unread for 4 s first, as the earlier subtests leave it on a slow runner: the 3 s read from her last read tick ends before the removal, which then comes. Temporary.
func TestGhostBacklog(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	token, aylaID := s.CreateCharacter(t, "backwatch", "Watcher", "warrior")
	ayla := s.Connect(t, aylaID)
	ayla.Hello(token)
	tok, id := s.CreateCharacter(t, "backghost", "Ghost", "bowman")
	robin := s.Connect(t, id)
	robin.Hello(tok)
	if _, ok := ayla.Position(robin.ID, 3*time.Second); !ok {
		t.Fatal("Ayla never saw him join")
	}
	robin.Drain(300 * time.Millisecond)
	time.Sleep(4 * time.Second) // her socket unread: 80 ticks pile up
	before := ayla.Tick()
	_ = robin.Conn.Close(websocket.StatusNormalClosure, "bye")
	find := func(budget time.Duration) uint64 {
		for g := ayla.Game(budget); ; {
			m, ok := g.Next()
			if !ok {
				return 0
			}
			if d, is := m.Data.(*clientv1.Delta); is && slices.Contains(d.RemovedPlayers, robin.ID) {
				return m.Tick
			}
		}
	}
	first := find(3 * time.Second)
	later := find(10 * time.Second)
	t.Logf("DIAG backlog: read from tick %d; the removal within the 3 s budget: tick %d; later: tick %d", before, first, later)
	if first != 0 || later == 0 {
		t.Fatalf("budget read found it at %d, the longer one at %d; want the 3 s read to miss it and the removal to come later (the backlog)", first, later)
	}
}
