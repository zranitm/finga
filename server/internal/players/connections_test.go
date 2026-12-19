package players_test

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/outbox"
	"finga/internal/players"
	"finga/internal/wire"
	"finga/pkg/wsconn"
)

type world struct{}

func (world) Join(_ context.Context, _, _ string, _ kernel.AccountID, c kernel.CharacterID) (model.Joined, error) {
	return model.Joined{Player: model.Player{ID: c}, MapID: "town"}, nil
}

func (world) Leave(context.Context, model.Presence) error { return nil }
func (world) Drop(context.Context, model.Presence) error  { return nil }

// filled is d with the modules it leaves out answering that nothing went wrong.
func filled(d players.ConnectionsDeps) players.ConnectionsDeps {
	if d.Social == nil {
		d.Social = &social{}
	}
	if d.Items == nil {
		d.Items = items{}
	}
	if d.Observer == nil {
		d.Observer = observer{}
	}
	if d.Pvp == nil {
		d.Pvp = noPvp{}
	}
	return d
}

// noPvp is the pvp module, which these tests don't exercise.
type noPvp struct{}

func (noPvp) Offline(context.Context, kernel.CharacterID) error { return nil }
func (noPvp) Missed(context.Context, kernel.CharacterID) (model.MissedMatches, error) {
	return model.MissedMatches{}, nil
}
func (noPvp) Told(context.Context, kernel.CharacterID, []kernel.MatchID) error { return nil }

type items struct{}

func (items) Inventory(context.Context, kernel.CharacterID) (any, error) {
	return nil, nil
}

type observer struct{}

func (observer) RegistrationsWaiting(int) {}

// socket is a connection's socket and what counts its messages: it keeps how the connection was closed first, which is the reason it ended with.
type socket struct {
	mu   sync.Mutex
	sent []wsconn.Message
	code int
	why  string
}

func (s *socket) ID() string              { return "c-1" }
func (s *socket) MessageOut(string)       {}
func (s *socket) WelcomeSent(string, int) {}

func (s *socket) Send(m wsconn.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	return nil
}

func (s *socket) Close(code int, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == 0 {
		s.code, s.why = code, why
	}
}

// closedWith is the reason the connection was first closed with, or "".
func (s *socket) closedWith() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.why
}

// quiet is an outbox over a socket nobody reads, with no sections in its Welcome.
func quiet() *outbox.Outbox {
	return outbox.New(&socket{}, &socket{}, slog.New(slog.DiscardHandler), wire.NewWelcomes())
}

// Pushes and logs read who a session plays while its join sets it, so the identity is replaced whole, never in place.
func TestTheIdentityCanBeReadWhileAJoinSetsIt(t *testing.T) {
	r := players.NewConnections(
		filled(
			players.ConnectionsDeps{
				World:  world{},
				Logger: slog.New(slog.DiscardHandler),
				Traces: noop.NewTracerProvider(),
			},
		),
		players.ConnectionsOptions{JoinTimeout: time.Second},
	)
	s := r.Open("conn-1", quiet())
	account, login, character := kernel.NewAccountID(), kernel.NewSessionID(), kernel.NewCharacterID()
	stop, reading := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for first := true; ; first = false {
			_, _, _, _ = s.Character(), s.Player(), s.LoginSession(), s.Presence()
			if first {
				close(reading)
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	})
	<-reading
	j, err := r.Join(context.Background(), s, account, login, character)
	if err != nil {
		t.Fatal(err)
	}
	j.Finish(model.Player{ID: character, Name: "Ayla"}, model.Welcome{})
	close(stop)
	wg.Wait()
	if s.Character() != character || s.Player().Name != "Ayla" || s.LoginSession() != login ||
		s.Presence().Connection != "conn-1" {
		t.Fatalf("after the join: %v %+v %v %+v", s.Character(), s.Player(), s.LoginSession(), s.Presence())
	}
}

// recordingWorld joins after a pause, recording each join's connection and how many ran at once; held ones wait.
type recordingWorld struct {
	mu            sync.Mutex
	held          map[string]chan struct{}
	conns         []string
	running, most int
}

func (w *recordingWorld) Join(
	ctx context.Context,
	_, conn string,
	_ kernel.AccountID,
	c kernel.CharacterID,
) (model.Joined, error) {
	w.mu.Lock()
	gate := w.held[conn]
	w.running++
	w.most = max(w.most, w.running)
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.running--
		w.conns = append(w.conns, conn)
		w.mu.Unlock()
	}()
	time.Sleep(10 * time.Millisecond)
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return model.Joined{}, ctx.Err()
		}
	}
	return model.Joined{Player: model.Player{ID: c}, MapID: "town"}, nil
}

func (*recordingWorld) Leave(context.Context, model.Presence) error { return nil }
func (*recordingWorld) Drop(context.Context, model.Presence) error  { return nil }

func (w *recordingWorld) hold(conn string) chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.held == nil {
		w.held = map[string]chan struct{}{}
	}
	w.held[conn] = make(chan struct{})
	return w.held[conn]
}

func (w *recordingWorld) joined() (conns []string, most int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.conns...), w.most
}

func play(t *testing.T, r *players.Connections, conn string, character kernel.CharacterID) *players.Connection {
	t.Helper()
	s := r.Open(conn, quiet())
	j, err := r.Join(t.Context(), s, kernel.NewAccountID(), kernel.NewSessionID(), character)
	if err != nil {
		t.Fatal(err)
	}
	j.Finish(model.Player{ID: character}, model.Welcome{})
	return s
}

// social records the registrations that reach the social module.
type social struct {
	mu    sync.Mutex
	calls []string
}

func (s *social) Online(_ context.Context, _, conn string, seq uint64, _ kernel.CharacterID, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, fmt.Sprintf("online %s #%d", conn, seq))
	return nil
}

func (s *social) Offline(_ context.Context, _ kernel.CharacterID, conn string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, "offline "+conn)
	return nil
}

func (s *social) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// offlinePvp records whom the pvp module was told went offline.
type offlinePvp struct {
	noPvp
	mu   sync.Mutex
	told []kernel.CharacterID
}

func (p *offlinePvp) Offline(_ context.Context, id kernel.CharacterID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.told = append(p.told, id)
	return nil
}

// A close of a connection a newer one replaced leaves the pvp queue and offer to the newer one; the character's own close takes them.
func TestAReplacedConnectionsCloseLeavesThePvpQueueAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pvp := &offlinePvp{}
		r := players.NewConnections(
			filled(
				players.ConnectionsDeps{
					World:  world{},
					Pvp:    pvp,
					Logger: slog.New(slog.DiscardHandler),
					Traces: noop.NewTracerProvider(),
				},
			),
			players.ConnectionsOptions{JoinTimeout: time.Second},
		)
		ayla := kernel.NewCharacterID()
		older := play(t, r, "c-1", ayla)
		newer := play(t, r, "c-2", ayla)
		r.Close(older)
		if len(pvp.told) != 0 {
			t.Fatalf("pvp told %v offline by a replaced connection's close, want nobody", pvp.told)
		}
		r.Close(newer)
		if len(pvp.told) != 1 || pvp.told[0] != ayla {
			t.Fatalf("pvp told %v after the playing connection closed, want Ayla", pvp.told)
		}
	})
}

// A session that ended because the character logged in elsewhere is no logout, whatever the login's expiry adds after; the expiry first, or alone, is the logout.
func TestOnlyTheEndThatTakesEffectIsALogout(t *testing.T) {
	for name, tt := range map[string]struct {
		ends      []model.EndReason
		wantOut   bool
		wantFirst model.EndReason // the first end wins: the connection closes with it
	}{
		"expired alone":           {[]model.EndReason{model.EndSessionExpired}, true, model.EndSessionExpired},
		"elsewhere, then expired": {[]model.EndReason{model.EndLoggedInElsewhere, model.EndSessionExpired}, false, model.EndLoggedInElsewhere},
		"expired, then elsewhere": {[]model.EndReason{model.EndSessionExpired, model.EndLoggedInElsewhere}, true, model.EndSessionExpired},
	} {
		t.Run(name, func(t *testing.T) {
			r := players.NewConnections(
				filled(
					players.ConnectionsDeps{
						World:  world{},
						Logger: slog.New(slog.DiscardHandler),
						Traces: noop.NewTracerProvider(),
					},
				),
				players.ConnectionsOptions{JoinTimeout: time.Second},
			)
			sock := &socket{}
			s := r.Open("c-1", outbox.New(sock, sock, slog.New(slog.DiscardHandler), wire.NewWelcomes()))
			for _, e := range tt.ends {
				s.End(e)
			}
			if s.LoggedOut() != tt.wantOut || sock.closedWith() != string(tt.wantFirst) {
				t.Fatalf("logged out %v, closed with %q; want %v and %q", s.LoggedOut(), sock.closedWith(), tt.wantOut, tt.wantFirst)
			}
		})
	}
}

// A registration again that comes after the connection closed sends nothing: the close's Offline has the last word.
func TestAClosedConnectionIsNotRegisteredAgain(t *testing.T) {
	soc := &social{}
	r := players.NewConnections(
		filled(
			players.ConnectionsDeps{
				World:  world{},
				Social: soc,
				Logger: slog.New(slog.DiscardHandler),
				Traces: noop.NewTracerProvider(),
			},
		),
		players.ConnectionsOptions{JoinTimeout: time.Second},
	)
	s := play(t, r, "c-1", kernel.NewCharacterID())
	r.Close(s)
	r.Online(t.Context(), s)
	if calls := soc.list(); !slices.Equal(calls, []string{"offline c-1"}) {
		t.Fatalf("calls %v, want only the close's Offline", calls)
	}
}

// A registration again of a tab whose character a newer login took sends nothing, so it can't pull the player back to the old tab.
func TestATabThatLostItsCharacterIsNotRegisteredAgain(t *testing.T) {
	soc := &social{}
	r := players.NewConnections(
		filled(
			players.ConnectionsDeps{
				World:  world{},
				Social: soc,
				Logger: slog.New(slog.DiscardHandler),
				Traces: noop.NewTracerProvider(),
			},
		),
		players.ConnectionsOptions{JoinTimeout: time.Second},
	)
	character := kernel.NewCharacterID()
	older := play(t, r, "c-1", character)
	play(t, r, "c-2", character)
	r.Online(t.Context(), older)
	if calls := soc.list(); len(calls) != 0 {
		t.Fatalf("calls %v; want none for the tab that lost its character", calls)
	}
}

// seqWorld gives each join the next sequence, as the world does.
type seqWorld struct{ joins atomic.Uint64 }

func (w *seqWorld) Join(
	_ context.Context,
	_, _ string,
	_ kernel.AccountID,
	c kernel.CharacterID,
) (model.Joined, error) {
	return model.Joined{Player: model.Player{ID: c}, MapID: "town", JoinSeq: w.joins.Add(1)}, nil
}

func (*seqWorld) Leave(context.Context, model.Presence) error { return nil }
func (*seqWorld) Drop(context.Context, model.Presence) error  { return nil }

// A registration carries the world's sequence of the session's join, its rejoin's once it rejoined, as social orders logins by it; a rejoin registers again by itself.
func TestARegistrationCarriesItsJoinsSequence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		soc := &social{}
		r := players.NewConnections(
			filled(
				players.ConnectionsDeps{
					World:  &seqWorld{},
					Social: soc,
					Logger: slog.New(slog.DiscardHandler),
					Traces: noop.NewTracerProvider(),
				},
			),
			players.ConnectionsOptions{JoinTimeout: time.Minute},
		)
		r.WorldSubscribed()
		s := play(t, r, "c-1", kernel.NewCharacterID())
		r.Online(t.Context(), s)
		_, active := r.WorldSubscribed()
		for _, a := range active {
			r.Rejoin(a)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if calls := soc.list(); !slices.Equal(calls, []string{"online c-1 #1", "online c-1 #2"}) {
			t.Fatalf(
				"calls %v; want the join's sequence, then the rejoin's, which registers again so the party follows its Welcome",
				calls,
			)
		}
	})
}

// After the world's stream breaks every player rejoins, a few at a time, so a restarted world is not hit all at once.
func TestRejoinsRunAFewAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &recordingWorld{}
		r := players.NewConnections(
			filled(
				players.ConnectionsDeps{
					World:  w,
					Logger: slog.New(slog.DiscardHandler),
					Traces: noop.NewTracerProvider(),
				},
			),
			players.ConnectionsOptions{JoinTimeout: time.Minute},
		)
		r.WorldSubscribed()
		for i := range 100 {
			play(t, r, fmt.Sprint("c-", i), kernel.NewCharacterID())
		}
		_, active := r.WorldSubscribed()
		for _, s := range active {
			r.Rejoin(s)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if conns, most := w.joined(); len(conns) != 200 || most > 32 {
			t.Fatalf("%d joins, %d at once; want 100 rejoins, at most 32 at once", len(conns)-100, most)
		}
	})
}

// A rejoin in flight when the player reconnects cannot undo the newer join, and one that starts after it does not join.
func TestANewerJoinOutlastsAStaleRejoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &recordingWorld{}
		r := players.NewConnections(
			filled(
				players.ConnectionsDeps{
					World:  w,
					Logger: slog.New(slog.DiscardHandler),
					Traces: noop.NewTracerProvider(),
				},
			),
			players.ConnectionsOptions{JoinTimeout: time.Minute},
		)
		r.WorldSubscribed()
		ayla := kernel.NewCharacterID()
		old := play(t, r, "c-old", ayla)
		release := w.hold("c-old")
		_, active := r.WorldSubscribed()
		r.Rejoin(active[0])
		time.Sleep(time.Second) // the rejoin is in the world, held there
		joined := make(chan struct{})
		go func() { defer close(joined); play(t, r, "c-new", ayla) }()
		synctest.Wait()
		close(release)
		<-joined
		r.Rejoin(old) // a rejoin the old connection's last break asked for
		time.Sleep(time.Second)
		synctest.Wait()
		if conns, _ := w.joined(); !slices.Equal(conns, []string{"c-old", "c-old", "c-new"}) {
			t.Fatalf("joins %v; the newer connection's must be the last", conns)
		}
	})
}

// A login that fails after its join gives the character back to the older tab, but not to one that closed meanwhile.
func TestAFailedLoginGivesTheCharacterBackOnlyToAnOpenTab(t *testing.T) {
	for _, closed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			r := players.NewConnections(
				filled(
					players.ConnectionsDeps{
						World:  world{},
						Social: &social{},
						Logger: slog.New(slog.DiscardHandler),
						Traces: noop.NewTracerProvider(),
					},
				),
				players.ConnectionsOptions{JoinTimeout: time.Second},
			)
			character := kernel.NewCharacterID()
			older := play(t, r, "c-1", character)
			j, err := r.Join(
				t.Context(),
				r.Open("c-2", quiet()),
				kernel.NewAccountID(),
				kernel.NewSessionID(),
				character,
			)
			if err != nil {
				t.Fatal(err)
			}
			if closed {
				r.Close(older)
			}
			j.Release()
			want := older
			if closed {
				want = nil
			}
			if got := r.ByCharacter(character); got != want {
				t.Fatalf("older closed %v: the character's session is %v, want %v", closed, got, want)
			}
			time.Sleep(time.Second) // the open tab's rejoin
		})
	}
}

// Rejoins asked for together, as a timed-out Hello's and the world's Detached are, join once.
func TestRejoinsAskedForTogetherJoinOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &recordingWorld{}
		r := players.NewConnections(
			filled(
				players.ConnectionsDeps{
					World:  w,
					Logger: slog.New(slog.DiscardHandler),
					Traces: noop.NewTracerProvider(),
				},
			),
			players.ConnectionsOptions{JoinTimeout: time.Minute},
		)
		r.WorldSubscribed()
		s := play(t, r, "c-1", kernel.NewCharacterID())
		r.Rejoin(s)
		r.Rejoin(s)
		time.Sleep(time.Second)
		synctest.Wait()
		r.Rejoin(s) // a later break
		time.Sleep(time.Second)
		synctest.Wait()
		if conns, _ := w.joined(); len(conns) != 3 {
			t.Fatalf("joins %v; want the login's, one for the two rejoins asked together, and one for the later", conns)
		}
	})
}
