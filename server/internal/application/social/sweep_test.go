package social

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/panics"
)

// faulty runs fault inside the module before each Online and Offline the party use cases takes, to hold or panic there.
type faulty struct {
	parties
	fault func(call string, id kernel.CharacterID)
}

func (f faulty) Online(ctx context.Context, m model.Member) error {
	f.fault("online", m.ID)
	return f.parties.Online(ctx, m)
}

func (f faulty) Offline(ctx context.Context, id kernel.CharacterID, conn string) error {
	f.fault("offline", id)
	return f.parties.Offline(ctx, id, conn)
}

// newLive is the module over the real party and chat use casess, with fault run inside them and rec recording its panics.
func newLive(t *testing.T, fault func(call string, id kernel.CharacterID), rec *panics.Recorder) *Module {
	t.Helper()
	notes := newNotifier()
	ps := newPartyCases(partyCasesDeps{Store: memory(), Notifier: notes})
	return build(
		t,
		faulty{parties: ps, fault: fault},
		newChatCases(chatCasesDeps{Parties: ps, LineMax: 120}),
		notes,
		rec,
	)
}

func discarding() *panics.Recorder { return panics.NewRecorder(slog.New(slog.DiscardHandler), nil) }

// at is id online, behind the world's join of sequence seq.
func at(id kernel.CharacterID, seq uint64) Presence {
	return Presence{ID: id, Name: "X", Connection: "conn-" + id.String(), JoinSeq: seq}
}

// register is p online, then the world's report of its member on the forest map, as its join makes it.
func register(t *testing.T, m *Module, p Presence) {
	t.Helper()
	if err := m.Online(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdateMember(
		t.Context(),
		MemberUpdate{ID: p.ID, MapID: "forest", Level: 3, HP: 90, MaxHP: 100},
	); err != nil {
		t.Fatal(err)
	}
}

func formParty(t *testing.T, m *Module, leader, member kernel.CharacterID) {
	t.Helper()
	inv, err := m.Invite(t.Context(), leader, member)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Respond(t.Context(), member, inv, true); err != nil {
		t.Fatal(err)
	}
}

// online is whether each member of id's party is online, as the party shows them.
func online(t *testing.T, m *Module, id kernel.CharacterID) map[kernel.CharacterID]bool {
	t.Helper()
	p, err := m.PartyOf(t.Context(), id)
	if err != nil || p == nil {
		t.Fatalf("party of %v: %v, %v", id, p, err)
	}
	out := map[kernel.CharacterID]bool{}
	for _, member := range p.Members {
		out[member.ID] = member.Online
	}
	return out
}

// A sweep cut short, here by its timeout while an Online holds the registration, tries again, as a server gone for good never resubscribes to finish it.
func TestASweepCutShortTriesAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ann, bo, cy := kernel.NewCharacterID(), kernel.NewCharacterID(), kernel.NewCharacterID()
		release := make(chan struct{})
		m := newLive(t, func(call string, id kernel.CharacterID) {
			if call == "online" && id == cy {
				<-release
			}
		}, discarding())
		gone := m.Subscribe()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		formParty(t, m, ann, bo)
		held := make(chan error, 1)
		go func() { held <- m.Online(t.Context(), at(cy, 4)) }()
		synctest.Wait()
		gone.Close()
		m.ServerLeft()
		time.Sleep(45 * time.Second) // the sweep starts after the grace and times out waiting on Cy's registration
		close(release)
		if err := <-held; err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if got := online(t, m, ann); got[ann] || got[bo] {
			t.Fatalf("the party %v, after the server went and the sweep's first try timed out", got)
		}
	})
}

// countedPanics counts recorded panics by flow.
type countedPanics struct {
	mu     sync.Mutex
	byFlow map[string]int
}

func (c *countedPanics) Inc(flow string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byFlow[flow]++
}

// A bug the sweep meets in the module would fail every retry, so the sweep records it once, as its job's, and stops.
func TestASweepThatPanicsInTheModuleStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		count := &countedPanics{byFlow: map[string]int{}}
		m := newLive(t, func(call string, _ kernel.CharacterID) {
			if call == "offline" {
				panic("store corrupt")
			}
		}, panics.NewRecorder(slog.New(slog.DiscardHandler), count))
		sub := m.Subscribe()
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		formParty(t, m, ann, bo)
		sub.Close()
		m.ServerLeft()
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		count.mu.Lock()
		defer count.mu.Unlock()
		if len(count.byFlow) != 1 || count.byFlow[panics.FlowJob] != 1 {
			t.Fatalf("panics recorded in ten minutes, by flow: %v; want one, the sweep's job", count.byFlow)
		}
	})
}

// A server that comes back while its players are being taken offline keeps each one it registers again.
func TestAServerBackMidSweepKeepsThePlayersItRegistersAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate, reached := make(chan struct{}), make(chan struct{}, 1)
		m := newLive(t, func(call string, _ kernel.CharacterID) {
			if call != "offline" {
				return
			}
			select {
			case reached <- struct{}{}:
			default:
			}
			<-gate
		}, discarding())
		gone := m.Subscribe()
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		formParty(t, m, ann, bo)
		gone.Close()
		m.ServerLeft()
		<-reached // the sweep is taking its first player offline
		m.Subscribe()
		again := make(chan error, 2)
		for i, id := range []kernel.CharacterID{ann, bo} {
			go func() { again <- m.Online(t.Context(), at(id, uint64(4+i))) }()
		}
		synctest.Wait()
		close(gate)
		for range 2 {
			if err := <-again; err != nil {
				t.Fatal(err)
			}
		}
		synctest.Wait()
		if got := online(t, m, ann); !got[ann] || !got[bo] {
			t.Fatalf("the party %v, after the server registered Ann and Bo again", got)
		}
	})
}

// A server whose subscription stays gone past the grace takes its players offline.
func TestAServerGoneForGoodTakesItsPlayersOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newLive(t, func(string, kernel.CharacterID) {}, discarding())
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		gone := m.Subscribe()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		formParty(t, m, ann, bo)
		gone.Close()
		m.ServerLeft()
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := online(t, m, ann); got[ann] || got[bo] {
			t.Fatalf("the party %v: its players are online through a server gone for a minute", got)
		}
	})
}

// A server back within the grace keeps its players online.
func TestAServerBackWithinTheGraceKeepsItsPlayers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newLive(t, func(string, kernel.CharacterID) {}, discarding())
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		gone := m.Subscribe()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		formParty(t, m, ann, bo)
		gone.Close()
		m.ServerLeft()
		time.Sleep(time.Second)
		m.Subscribe() // back within the grace
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := online(t, m, ann); !got[ann] || !got[bo] {
			t.Fatalf("the party %v: a server back within the grace lost its players", got)
		}
	})
}

// A server back after the sweep took its players offline registers them again, and each row shows what the world reported, not the registration's.
func TestAServerBackAfterTheSweepKeepsTheWorldsValues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newLive(t, func(string, kernel.CharacterID) {}, discarding())
		gone := m.Subscribe()
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		register(t, m, at(ann, 1))
		register(t, m, at(bo, 2))
		if err := m.UpdateMember(t.Context(), MemberUpdate{
			ID: ann, MapID: "forest", Channel: 2, Class: "mage", Level: 9, HP: 40, MaxHP: 300,
		}); err != nil {
			t.Fatal(err)
		}
		formParty(t, m, ann, bo)
		gone.Close()
		m.ServerLeft()
		time.Sleep(time.Minute) // past the grace: the sweep takes Ann and Bo offline
		synctest.Wait()
		if err := m.Online(t.Context(), at(ann, 3)); err != nil { // the server's players, registered again
			t.Fatal(err)
		}
		synctest.Wait()
		p, err := m.PartyOf(t.Context(), ann)
		if err != nil || p == nil {
			t.Fatalf("party: %v, %v", p, err)
		}
		var shown PartyMember
		for _, member := range p.Members {
			if member.ID == ann {
				shown = member
			}
		}
		if !shown.Online || shown.MapID != "forest" || shown.Channel != 2 || shown.Class != "mage" ||
			shown.Level != 9 ||
			shown.HP != 40 ||
			shown.MaxHP != 300 {
			t.Fatalf(
				"Ann as the party sees her after her server came back: %+v; want online with the world's values",
				shown,
			)
		}
	})
}
