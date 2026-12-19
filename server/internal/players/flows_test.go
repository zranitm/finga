package players_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	clientv1 "finga/api/gen/client/v1"
	accountmodel "finga/internal/model/account"
	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"
	model "finga/internal/model/players"
	"finga/internal/outbox"
	"finga/internal/players"
	"finga/internal/wire"
	"finga/pkg/panics"
	"finga/pkg/wsconn"
)

var (
	acct      = kernel.NewAccountID()
	sessionID = kernel.NewSessionID()
	ayla      = kernel.NewCharacterID()
)

const token = "tok"

// node is both flows over one registry, as the composition root builds them.
type node struct {
	*players.Commands
	pushes *players.Streams
}

const joinTimeout = 5 * time.Second

func newServer(w *flowWorld) node { return newServerWith(w, &guard{}, time.Hour) }

func newServerWith(w *flowWorld, g *guard, checkEvery time.Duration) node {
	return newServerOver(w, g, checkEvery, idle{})
}

// newServerOver is newServerWith over items, which every Welcome reads the inventory from.
func newServerOver(w *flowWorld, g *guard, checkEvery time.Duration, items players.ConnectionsItems) node {
	log := slog.New(slog.DiscardHandler)
	logins := players.CommandsItems(idle{})
	if c, ok := items.(players.CommandsItems); ok {
		logins = c
	}
	sessions := players.NewConnections(
		players.ConnectionsDeps{
			World:    w,
			Social:   idle{},
			Pvp:      flowPvp{},
			Items:    items,
			Logger:   log,
			Panics:   panics.NewRecorder(log, nil),
			Traces:   noop.NewTracerProvider(),
			Observer: idle{},
		},
		players.ConnectionsOptions{Node: "gw-1", JoinTimeout: joinTimeout},
	)
	return node{
		Commands: players.NewCommands(
			players.CommandsDeps{
				Sessions: g,
				Registry: sessions,
				World:    w,
				Social:   idle{},
				Items:    logins,
				Logger:   log,
				Observer: idle{},
			},
			players.CommandsOptions{JoinTimeout: joinTimeout},
		),
		pushes: players.NewStreams(
			players.StreamsDeps{
				Sessions: g,
				Registry: sessions,
				World:    w,
				Social:   idle{},
				Pvp:      flowPvp{},
				Account:  idle{},
				Logger:   log,
				Panics:   panics.NewRecorder(log, nil),
				Traces:   noop.NewTracerProvider(),
			},
			players.StreamsOptions{SessionCheckInterval: checkEvery},
		),
	}
}

// flowPvp is the pvp module, which these tests don't exercise: no queue, and a stream that waits for its end.
type flowPvp struct{}

func (flowPvp) Queue(context.Context, model.Player, string) error { return nil }

func (flowPvp) LeaveQueue(context.Context, kernel.CharacterID) error { return nil }

func (flowPvp) Answer(context.Context, kernel.CharacterID, string, bool) error { return nil }

func (flowPvp) Offline(context.Context, kernel.CharacterID) error { return nil }

func (flowPvp) Missed(context.Context, kernel.CharacterID) (model.MissedMatches, error) {
	return model.MissedMatches{}, nil
}

func (flowPvp) Told(context.Context, kernel.CharacterID, []kernel.MatchID) error { return nil }

func (flowPvp) FollowDeliveries(ctx context.Context, _ string, _ func(model.PvpDelivery)) {
	<-ctx.Done()
}

// idle is every module these tests do not exercise: it answers nothing went wrong, and its streams wait for their end.
type idle struct{}

func (idle) ClearBuyBack(context.Context, kernel.CharacterID) error { return nil }

func (idle) Inventory(context.Context, kernel.CharacterID) (any, error) {
	return nil, nil
}

func (idle) Chat(_ context.Context, _ model.Player, channel model.ChatChannel, text string) (model.ChatLine, error) {
	return model.ChatLine{Channel: channel, Text: text}, nil
}

func (idle) Invite(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Respond(context.Context, kernel.CharacterID, string, bool) error { return nil }

func (idle) Leave(context.Context, kernel.CharacterID) error { return nil }

func (idle) Kick(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Promote(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Online(context.Context, string, string, uint64, kernel.CharacterID, string) error {
	return nil
}

func (idle) Offline(context.Context, kernel.CharacterID, string) error { return nil }

func (idle) RegistrationsWaiting(int) {}

func (idle) OnlineChanged(int) {}

func (idle) FollowDeliveries(ctx context.Context, _ string, _ func(model.SocialEvent)) {
	<-ctx.Done()
}

func (idle) FollowSessionEnds(ctx context.Context, _ string, _ func(model.SessionEnd)) {
	<-ctx.Done()
}

func TestHello(t *testing.T) {
	t.Run("a Hello that joins welcomes the player through the Outbox with the rotated token", func(t *testing.T) {
		g := newServer(&flowWorld{})
		c := newFlowOutbox(false)
		s := g.Open("c-1", c.out)
		before := time.Now()
		if err := g.Hello(t.Context(), s, token, ayla); err != nil {
			t.Fatal(err)
		}
		welcome := c.welcomed()
		if welcome == nil || welcome.Token != "rotated" || welcome.Player.ID != ayla || welcome.MapID != "town" ||
			welcome.ServerTime.Before(before) || welcome.ServerTime.After(time.Now()) {
			t.Fatalf("welcome %+v", welcome)
		}
		if s.Character() != ayla {
			t.Fatalf("session plays %s", s.Character())
		}
	})
	for _, tt := range []struct {
		name  string
		token string
		join  error
	}{
		{"a token that is not valid", "nope", nil},
		{"a character that is not the account's", token, &failure.ServiceError{Err: fmt.Errorf("%w: not found", kernel.ErrCharacterNotFound)}},
	} {
		t.Run(tt.name+" is rejected, and nobody is welcomed", func(t *testing.T) {
			g := newServer(&flowWorld{joinErr: tt.join})
			c := newFlowOutbox(false)
			if err := g.Hello(t.Context(), g.Open("c-1", c.out), tt.token, ayla); !errors.Is(err, kernel.ErrHelloRejected) {
				t.Fatalf("err = %v, want ErrHelloRejected", err)
			}
			if c.welcomed() != nil {
				t.Fatal("welcomed")
			}
		})
	}
	t.Run("a flowWorld that cannot join is a failure the client retries, not a rejection", func(t *testing.T) {
		g := newServer(&flowWorld{joinErr: errors.New("boom")})
		err := g.Hello(t.Context(), g.Open("c-1", newFlowOutbox(false).out), token, ayla)
		if err == nil || errors.Is(err, kernel.ErrHelloRejected) {
			t.Fatalf("err = %v", err)
		}
	})
}

// The account module's answers as the guard's client gives them.
var (
	unauthenticated = &failure.ServiceError{Err: fmt.Errorf("%w: session ended", kernel.ErrUnauthenticated)}
	unavailable     = &failure.ServiceError{Kind: failure.ErrUnavailable, Err: errors.New("connection refused")}
)

// Only the account module saying unauthenticated rejects a Hello; anything else is a failure the client retries.
func TestHelloAndTheAccountService(t *testing.T) {
	t.Run("an account module that is down fails the Hello without rejecting it", func(t *testing.T) {
		g := newServerWith(&flowWorld{}, &guard{validate: unavailable}, time.Hour)
		c := newFlowOutbox(false)
		err := g.Hello(t.Context(), g.Open("c-1", c.out), token, ayla)
		if err == nil || errors.Is(err, kernel.ErrHelloRejected) || c.welcomed() != nil {
			t.Fatalf("err = %v, welcomed %v", err, c.welcomed() != nil)
		}
	})
	t.Run("a join that fails rotates no token, so the client's still works", func(t *testing.T) {
		auth := &guard{}
		g := newServerWith(&flowWorld{joinErr: errors.New("boom")}, auth, time.Hour)
		if err := g.Hello(t.Context(), g.Open("c-1", newFlowOutbox(false).out), token, ayla); err == nil {
			t.Fatal("the Hello joined")
		}
		if auth.rotated() != 0 {
			t.Fatalf("%d rotations before any join succeeded", auth.rotated())
		}
	})
	for _, tt := range []struct {
		name     string
		err      error
		rejected bool
	}{
		{"a rotation the account module cannot make", unavailable, false},
		{"a rotation of a session that ended", unauthenticated, true},
	} {
		t.Run(tt.name+" welcomes nobody and takes the player off the map", func(t *testing.T) {
			w := &flowWorld{}
			g := newServerWith(w, &guard{rotate: tt.err}, time.Hour)
			c := newFlowOutbox(false)
			s := g.Open("c-1", c.out)
			err := g.Hello(t.Context(), s, token, ayla)
			if err == nil || errors.Is(err, kernel.ErrHelloRejected) != tt.rejected || c.welcomed() != nil {
				t.Fatalf("err = %v, welcomed %v", err, c.welcomed() != nil)
			}
			g.Closed(s)
			if w.left() != 1 {
				t.Fatalf("%d leaves after the Hello failed past its join", w.left())
			}
		})
	}
}

// A connection that closes while its login stands is a drop, which a match holds a while, as is one ended by a login elsewhere, which then lands on the body held; one whose login ended first, by a logout or its expiry, is a leave, which forfeits a match at once.
func TestAClosedConnectionDropsAndALogoutLeaves(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ends  []model.EndReason // the session's, before its connection closes
		drops int
	}{
		{"a connection closing", nil, 1},
		{"a login elsewhere", []model.EndReason{model.EndLoggedInElsewhere}, 1},
		{"a logout", []model.EndReason{model.EndSessionExpired}, 0},
		{"a logout after another end", []model.EndReason{model.EndDeliveryBacklog, model.EndSessionExpired}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &flowWorld{}
			g := newServerWith(w, &guard{}, time.Hour)
			s := g.Open("c-1", newFlowOutbox(false).out)
			if err := g.Hello(t.Context(), s, token, ayla); err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.ends {
				s.End(r)
			}
			g.Closed(s)
			if w.left() != 1 || w.dropped() != tc.drops {
				t.Fatalf("%d leaves, %d of them drops; want 1, %d", w.left(), w.dropped(), tc.drops)
			}
		})
	}
}

// The minute check ends a session only when the account module says it ended; an outage or a hung call ends nobody.
func TestTheSessionCheckKicksOnlyEndedSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		auth := &guard{check: unavailable}
		w := &flowWorld{following: make(chan struct{})}
		g := newServerWith(w, auth, time.Minute)
		go func() { _ = g.pushes.Run(t.Context()) }()
		<-w.following
		o := newFlowOutbox(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.out), token, ayla); err != nil {
			t.Fatal(err)
		}
		still := func(when string) {
			t.Helper()
			select {
			case r := <-o.ends:
				t.Fatalf("ended as %s %s", r, when)
			default:
			}
		}
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		still("while the account module was down")
		auth.set(func(g *guard) { g.check, g.hang = nil, true })
		time.Sleep(time.Minute + 10*time.Second)
		synctest.Wait()
		still("while its check hung")
		auth.set(func(g *guard) { g.check, g.hang = unauthenticated, false })
		time.Sleep(time.Minute)
		synctest.Wait()
		select {
		case r := <-o.ends:
			if r != model.EndSessionExpired {
				t.Fatalf("ended as %s", r)
			}
		default:
			t.Fatal("a session the account module ended is still open")
		}
	})
}

// flowOutbox is a connection's outbox over a socket that keeps the Welcome as its sections were given it, and how the connection first ended.
type flowOutbox struct {
	out     *outbox.Outbox
	mu      sync.Mutex
	welcome *model.Welcome
	ends    chan model.EndReason // nil: ends are not kept
}

// newFlowOutbox is a flowOutbox; keepEnds keeps how the connection first ended, for ended.
func newFlowOutbox(keepEnds bool) *flowOutbox {
	o := &flowOutbox{}
	if keepEnds {
		o.ends = make(chan model.EndReason, 1)
	}
	welcomes := wire.NewWelcomes()
	welcomes.Fields(func(w model.Welcome, _ *clientv1.Welcome) {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.welcome = &w
	})
	o.out = outbox.New(o, o, slog.New(slog.DiscardHandler), welcomes)
	return o
}

func (o *flowOutbox) ID() string                { return "c-1" }
func (o *flowOutbox) MessageOut(string)         {}
func (o *flowOutbox) WelcomeSent(string, int)   {}
func (o *flowOutbox) Send(wsconn.Message) error { return nil }

// Close keeps how the connection ended: the reason's name is what the session ended with.
func (o *flowOutbox) Close(_ int, why string) {
	select {
	case o.ends <- model.EndReason(why):
	default:
	}
}

// forget drops the Welcome kept, so the next one shows.
func (o *flowOutbox) forget() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.welcome = nil
}

func (o *flowOutbox) welcomed() *model.Welcome {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.welcome
}

func (o *flowOutbox) ended(t *testing.T) model.EndReason {
	t.Helper()
	select {
	case r := <-o.ends:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the session never ended")
		return ""
	}
}

// guard knows one token, and rotates it to "rotated"; each set error is what that call fails with.
type guard struct {
	mu        sync.Mutex
	validate  error
	rotate    error
	check     error
	hang      bool // Check waits until its context ends
	rotations int
}

func (g *guard) set(change func(g *guard)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	change(g)
}

func (g *guard) rotated() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.rotations
}

func (g *guard) Validate(_ context.Context, tok string) (accountmodel.Principal, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.validate != nil {
		return accountmodel.Principal{}, g.validate
	}
	if tok != token {
		return accountmodel.Principal{}, unauthenticated
	}
	return accountmodel.Principal{AccountID: acct, SessionID: sessionID}, nil
}

func (g *guard) Rotate(context.Context, kernel.SessionID) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.rotate != nil {
		return "", g.rotate
	}
	g.rotations++
	return "rotated", nil
}

func (g *guard) Check(ctx context.Context, _ kernel.SessionID) error {
	g.mu.Lock()
	err, hang := g.check, g.hang
	g.mu.Unlock()
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

// flowWorld joins every character on the town, or fails with joinErr; a join delivers flood deliveries, Snapshot first.
type flowWorld struct {
	mu          sync.Mutex
	joinErr     error
	flood       int
	followPanic string
	deliver     func(model.WorldEvent)
	following   chan struct{} // closed once the server follows the stream
	leaves      int
	drops       int // the leaves that were drops
	tickRate    int // what Join reports
}

func (w *flowWorld) left() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.leaves
}

func (w *flowWorld) dropped() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.drops
}

func (w *flowWorld) Join(
	_ context.Context,
	_, conn string,
	_ kernel.AccountID,
	c kernel.CharacterID,
) (model.Joined, error) {
	w.mu.Lock()
	err, flood, deliver, hz := w.joinErr, w.flood, w.deliver, w.tickRate
	w.mu.Unlock()
	if err != nil {
		return model.Joined{}, err
	}
	for i := range flood {
		d := model.Delivery{Event: struct{}{}}
		d.Starts = i == 0
		deliver(model.WorldDelivery{Connection: conn, Delivery: d})
	}
	return model.Joined{Player: model.Player{ID: c, Name: "Ayla", Level: 1}, MapID: "town", TickRateHz: hz}, nil
}

// runAt has the flowWorld run at hz from now on, as after a restart with another rate.
func (w *flowWorld) runAt(hz int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tickRate = hz
}

func (w *flowWorld) failJoins(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.joinErr = err
}

// reconnect is the stream breaking and opening again.
func (w *flowWorld) reconnect() {
	w.mu.Lock()
	deliver := w.deliver
	w.mu.Unlock()
	deliver(model.WorldSubscribed{})
}

func (w *flowWorld) Leave(context.Context, model.Presence) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.leaves++
	return nil
}

// Drop is a leave off a match, as the flowWorld takes it; drops counts it.
func (w *flowWorld) Drop(ctx context.Context, p model.Presence) error {
	w.mu.Lock()
	w.drops++
	w.mu.Unlock()
	return w.Leave(ctx, p)
}

func (w *flowWorld) Say(context.Context, model.Presence, string, string) error { return nil }

func (w *flowWorld) FollowDeliveries(ctx context.Context, _ string, deliver func(model.WorldEvent)) {
	if w.followPanic != "" {
		panic(w.followPanic)
	}
	w.mu.Lock()
	w.deliver = deliver
	w.mu.Unlock()
	deliver(model.WorldSubscribed{})
	close(w.following)
	<-ctx.Done()
}

// running runs a node's push flow on w until the test ends.
func running(t *testing.T, w *flowWorld) node {
	t.Helper()
	return runningOver(t, w, idle{})
}

// runningOver is running over items.
func runningOver(t *testing.T, w *flowWorld, items players.ConnectionsItems) node {
	t.Helper()
	w.following = make(chan struct{})
	g := newServerOver(w, &guard{}, time.Hour, items)
	go func() { _ = g.pushes.Run(t.Context()) }()
	select {
	case <-w.following:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never followed the flowWorld")
	}
	return g
}

func TestSessionsTheServerEnds(t *testing.T) {
	t.Run("a join holding more deliveries than it may ends as delivery_backlog", func(t *testing.T) {
		g := running(t, &flowWorld{flood: 200})
		o := newFlowOutbox(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.out), token, ayla); err != nil {
			t.Fatal(err)
		}
		if got := o.ended(t); got != model.EndDeliveryBacklog {
			t.Fatalf("ended as %s", got)
		}
	})
	t.Run("a rejoin the flowWorld refuses after its stream broke ends as rejoin_failed", func(t *testing.T) {
		w := &flowWorld{}
		g := running(t, w)
		o := newFlowOutbox(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.out), token, ayla); err != nil {
			t.Fatal(err)
		}
		w.failJoins(errors.New("boom"))
		w.reconnect()
		if got := o.ended(t); got != model.EndRejoinFailed {
			t.Fatalf("ended as %s", got)
		}
	})
	t.Run(
		"a rejoin whose inventory read fails ends as rejoin_failed, so the client logs in again for a whole Welcome",
		func(t *testing.T) {
			w, items := &flowWorld{}, &inventories{}
			g := runningOver(t, w, items)
			o := newFlowOutbox(true)
			if err := g.Hello(t.Context(), g.Open("c-1", o.out), token, ayla); err != nil {
				t.Fatal(err)
			}
			items.fail(errors.New("item module down"))
			w.reconnect()
			if got := o.ended(t); got != model.EndRejoinFailed {
				t.Fatalf("ended as %s", got)
			}
		},
	)
	t.Run(
		"a rejoin onto a flowWorld at another tick rate ends as tick_rate_changed, so the client reconnects to learn it",
		func(t *testing.T) {
			w := &flowWorld{tickRate: 20}
			g := running(t, w)
			o := newFlowOutbox(true)
			if err := g.Hello(t.Context(), g.Open("c-1", o.out), token, ayla); err != nil {
				t.Fatal(err)
			}
			w.runAt(30)
			w.reconnect()
			if got := o.ended(t); got != model.EndTickRateChanged {
				t.Fatalf("ended as %s", got)
			}
		},
	)
}

// A rejoin the player didn't ask for sends the whole screen again, as a login does but with no token: pushes in the break may be lost.
func TestARejoinWelcomesThePlayerAgainWithNoToken(t *testing.T) {
	w, items := &flowWorld{}, &inventories{}
	g := runningOver(t, w, items)
	o := newFlowOutbox(false)
	s := g.Open("c-1", o.out)
	if err := g.Hello(t.Context(), s, token, ayla); err != nil {
		t.Fatal(err)
	}
	if welcome := o.welcomed(); welcome == nil || welcome.Token != "rotated" || len(welcome.Parts) != 0 {
		t.Fatalf("login's welcome %+v", welcome)
	}
	items.hold("the inventory read at the rejoin")
	o.forget()
	w.reconnect()
	deadline := time.Now().Add(5 * time.Second)
	for o.welcomed() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	welcome := o.welcomed()
	if welcome == nil || welcome.Token != "" || inventoryOf(welcome) != "the inventory read at the rejoin" ||
		welcome.Player.ID != ayla ||
		welcome.MapID != "town" {
		t.Fatalf("rejoin's welcome %+v; want no token and the inventory read at the rejoin", welcome)
	}
}

// inventories answers the inventory it holds, or fails once told to.
type inventories struct {
	mu       sync.Mutex
	inv      any
	err      error
	cleared  []kernel.CharacterID // each login's end of the buy-back list
	clearErr error
}

func (i *inventories) ClearBuyBack(_ context.Context, character kernel.CharacterID) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.cleared = append(i.cleared, character)
	return i.clearErr
}

func (i *inventories) clears() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.cleared)
}

func (i *inventories) Inventory(context.Context, kernel.CharacterID) (any, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.inv, i.err
}

func (i *inventories) hold(inv any) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.inv = inv
}

func (i *inventories) fail(err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.err = err
}

func TestAPanickingFollowerStopsRun(t *testing.T) {
	g := newServer(&flowWorld{followPanic: "bad stream"})
	done := make(chan error, 1)
	go func() { done <- g.pushes.Run(context.Background()) }()
	select {
	case err := <-done:
		if e, ok := errors.AsType[*panics.Error](err); !ok || e.Value != "bad stream" {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run kept going after a follower panicked")
	}
}

// What a character sold to a shop may be bought back until it logs in again: a login ends the list, a rejoin of a player still logged in keeps it, and a list that can't be cleared fails no login.
func TestALoginEndsTheBuyBackListAndARejoinKeepsIt(t *testing.T) {
	w, items := &flowWorld{}, &inventories{}
	g := runningOver(t, w, items)
	o := newFlowOutbox(false)
	s := g.Open("c-1", o.out)
	if err := g.Hello(t.Context(), s, token, ayla); err != nil {
		t.Fatal(err)
	}
	if items.clears() != 1 || items.cleared[0] != ayla {
		t.Fatalf("a login cleared %v, want the character once", items.cleared)
	}
	o.forget()
	w.reconnect()
	deadline := time.Now().Add(5 * time.Second)
	for o.welcomed() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if o.welcomed() == nil || items.clears() != 1 {
		t.Fatalf(
			"the rejoin's welcome %v, and the list cleared %d times; a rejoin keeps what was sold",
			o.welcomed(),
			items.clears(),
		)
	}
	items.clearErr = errors.New("the item module is down")
	g2 := runningOver(t, &flowWorld{}, items)
	if err := g2.Hello(t.Context(), g2.Open("c-2", newFlowOutbox(false).out), token, ayla); err != nil {
		t.Fatalf("a login whose clear failed: %v", err)
	}
}

// inventoryOf is the inventory part a Welcome carries, which the test's item module reads as a string.
func inventoryOf(w *model.Welcome) string {
	inv, _ := w.Parts.Of[string]()
	return inv
}
