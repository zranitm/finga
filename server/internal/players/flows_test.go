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

	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	appsocial "finga/internal/application/social"
	appworld "finga/internal/application/world"
	accountmodel "finga/internal/model/account"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/players"
	"finga/internal/push"
	"finga/internal/push/pushtest"
	"finga/pkg/panics"
	"finga/pkg/transient"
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
	pushes   *players.Keeper
	router   *push.Router // where pushes find the connections: the registry is its only writer
	registry *players.Connections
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
	router := push.NewRouter(log, panics.NewRecorder(log, nil))
	w.mu.Lock()
	w.router = router
	w.mu.Unlock()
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
			Router:   router,
		},
		players.ConnectionsOptions{JoinTimeout: joinTimeout},
	)
	return node{
		router:   router,
		registry: sessions,
		Commands: players.NewCommands(
			players.CommandsDeps{
				Sessions: g,
				Registry: sessions,
				Items:    logins,
				Logger:   log,
				Observer: idle{},
			},
			players.CommandsOptions{JoinTimeout: joinTimeout},
		),
		pushes: players.NewKeeper(
			players.KeeperDeps{
				Sessions: g,
				Registry: sessions,
				Logger:   log,
				Panics:   panics.NewRecorder(log, nil),
			},
			players.KeeperOptions{SessionCheckInterval: checkEvery},
		),
	}
}

// flowPvp is the pvp module, which these tests don't exercise: no queue.
type flowPvp struct{}

func (flowPvp) Queue(context.Context, model.Player, string) error { return nil }

func (flowPvp) LeaveQueue(context.Context, kernel.CharacterID) error { return nil }

func (flowPvp) Answer(context.Context, kernel.CharacterID, string, bool) error { return nil }

func (flowPvp) Offline(kernel.CharacterID) {}

func (flowPvp) Missed(context.Context, kernel.CharacterID) (pvp.Missed, error) {
	return pvp.Missed{}, nil
}

func (flowPvp) Told(context.Context, kernel.CharacterID, []kernel.MatchID) error { return nil }

// idle is every module these tests do not exercise: it answers nothing went wrong.
type idle struct{}

func (idle) ClearBuyBack(context.Context, kernel.CharacterID) error { return nil }

func (idle) Inventory(context.Context, kernel.CharacterID) (item.Inventory, error) {
	return item.Inventory{}, nil
}

func (idle) Invite(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Respond(context.Context, kernel.CharacterID, string, bool) error { return nil }

func (idle) Leave(context.Context, kernel.CharacterID) error { return nil }

func (idle) Kick(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Promote(context.Context, kernel.CharacterID, kernel.CharacterID) error { return nil }

func (idle) Online(context.Context, appsocial.Presence) error {
	return nil
}

func (idle) Offline(context.Context, kernel.CharacterID, string) error { return nil }

func (idle) RegistrationsWaiting(int) {}

func (idle) OnlineChanged(int) {}

func TestHello(t *testing.T) {
	t.Run("a Hello that joins welcomes the player through the Outbox with the rotated token", func(t *testing.T) {
		g := newServer(&flowWorld{})
		c := pushtest.New(false)
		s := g.Open("c-1", c.Out)
		before := time.Now()
		if err := g.Hello(t.Context(), s, token, ayla); err != nil {
			t.Fatal(err)
		}
		welcome := c.Welcomed()
		if welcome == nil || welcome.Token != "rotated" || welcome.GetCharacter().GetId() != ayla.String() ||
			welcome.MapId != "town" || welcome.ServerTime < before.UnixMilli() || welcome.ServerTime > time.Now().UnixMilli() {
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
		{"a character that is not the account's", token, fmt.Errorf("%w: not found", kernel.ErrCharacterNotFound)},
	} {
		t.Run(tt.name+" is rejected, and nobody is welcomed", func(t *testing.T) {
			g := newServer(&flowWorld{joinErr: tt.join})
			c := pushtest.New(false)
			if err := g.Hello(
				t.Context(),
				g.Open("c-1", c.Out),
				tt.token,
				ayla,
			); !errors.Is(
				err,
				kernel.ErrHelloRejected,
			) {
				t.Fatalf("err = %v, want ErrHelloRejected", err)
			}
			if c.Welcomed() != nil {
				t.Fatal("welcomed")
			}
		})
	}
	t.Run("a flowWorld that cannot join is a failure the client retries, not a rejection", func(t *testing.T) {
		g := newServer(&flowWorld{joinErr: errors.New("boom")})
		err := g.Hello(t.Context(), g.Open("c-1", pushtest.Quiet()), token, ayla)
		if err == nil || errors.Is(err, kernel.ErrHelloRejected) {
			t.Fatalf("err = %v", err)
		}
	})
}

// The account module's answers as the guard's client gives them.
var (
	errUnauthenticated = fmt.Errorf("%w: session ended", kernel.ErrUnauthenticated)
	errUnavailable     = fmt.Errorf("connection refused: %w", transient.ErrUnavailable)
)

// Only the account module saying errUnauthenticated rejects a Hello; anything else is a failure the client retries.
func TestHelloAndTheAccountService(t *testing.T) {
	t.Run("an account module that is down fails the Hello without rejecting it", func(t *testing.T) {
		g := newServerWith(&flowWorld{}, &guard{validate: errUnavailable}, time.Hour)
		c := pushtest.New(false)
		err := g.Hello(t.Context(), g.Open("c-1", c.Out), token, ayla)
		if err == nil || errors.Is(err, kernel.ErrHelloRejected) || c.Welcomed() != nil {
			t.Fatalf("err = %v, welcomed %v", err, c.Welcomed() != nil)
		}
	})
	t.Run("a join that fails rotates no token, so the client's still works", func(t *testing.T) {
		auth := &guard{}
		g := newServerWith(&flowWorld{joinErr: errors.New("boom")}, auth, time.Hour)
		if err := g.Hello(t.Context(), g.Open("c-1", pushtest.Quiet()), token, ayla); err == nil {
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
		{"a rotation the account module cannot make", errUnavailable, false},
		{"a rotation of a session that ended", errUnauthenticated, true},
	} {
		t.Run(tt.name+" welcomes nobody and takes the player off the map", func(t *testing.T) {
			w := &flowWorld{}
			g := newServerWith(w, &guard{rotate: tt.err}, time.Hour)
			c := pushtest.New(false)
			s := g.Open("c-1", c.Out)
			err := g.Hello(t.Context(), s, token, ayla)
			if err == nil || errors.Is(err, kernel.ErrHelloRejected) != tt.rejected || c.Welcomed() != nil {
				t.Fatalf("err = %v, welcomed %v", err, c.Welcomed() != nil)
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
			s := g.Open("c-1", pushtest.Quiet())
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
		auth := &guard{check: errUnavailable}
		w := &flowWorld{}
		g := newServerWith(w, auth, time.Minute)
		go func() { _ = g.pushes.Run(t.Context()) }()
		o := pushtest.New(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.Out), token, ayla); err != nil {
			t.Fatal(err)
		}
		still := func(when string) {
			t.Helper()
			if r, ended := o.EndedAlready(); ended {
				t.Fatalf("ended as %s %s", r, when)
			}
		}
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		still("while the account module was down")
		auth.set(func(g *guard) { g.check, g.hang = nil, true })
		time.Sleep(time.Minute + 10*time.Second)
		synctest.Wait()
		still("while its check hung")
		auth.set(func(g *guard) { g.check, g.hang = errUnauthenticated, false })
		time.Sleep(time.Minute)
		synctest.Wait()
		r, ended := o.EndedAlready()
		if !ended {
			t.Fatal("a session the account module ended is still open")
		}
		if r != model.EndSessionExpired {
			t.Fatalf("ended as %s", r)
		}
	})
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
		return accountmodel.Principal{}, errUnauthenticated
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
	mu        sync.Mutex
	joinErr   error
	busyJoins int // the next joins that fail as the world being too busy to take them
	tried     int // the joins refused as busy
	flood     int
	router    *push.Router // where the maps push, as the server wires it
	leaves    int
	drops     int           // the leaves that were drops
	dropGate  chan struct{} // set: a Drop waits for it to close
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

func (w *flowWorld) Join(_ context.Context, _ kernel.AccountID, p appworld.Presence) (appworld.View, error) {
	conn, c := p.Conn, p.Character
	w.mu.Lock()
	err, flood, router := w.joinErr, w.flood, w.router
	if w.busyJoins > 0 {
		w.busyJoins--
		w.tried++
		err = fmt.Errorf("busy: %w", transient.ErrUnavailable)
	}
	w.mu.Unlock()
	if err != nil {
		return appworld.View{}, err
	}
	for i := range flood {
		router.World().Push(
			kernel.ToConnection(conn),
			appworld.Delivery{Conn: conn, Character: c, Starts: i == 0, Event: appworld.Damage{}},
		)
	}
	return appworld.View{ID: c, Name: "Ayla", Level: 1, MapID: "town"}, nil
}

func (w *flowWorld) failJoins(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.joinErr = err
}

// reconnect is the world detaching the player on c-1 from its map: the server joins it again.
func (w *flowWorld) reconnect() {
	w.mu.Lock()
	router := w.router
	w.mu.Unlock()
	router.World().Push(kernel.ToConnection("c-1"), appworld.Delivery{Conn: "c-1", Event: appworld.Detached{}})
}

func (w *flowWorld) Leave(context.Context, appworld.Presence) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.leaves++
	return nil
}

// Drop is a leave off a match, as the flowWorld takes it; drops counts it.
func (w *flowWorld) Drop(ctx context.Context, p appworld.Presence) error {
	w.mu.Lock()
	w.drops++
	gate := w.dropGate
	w.mu.Unlock()
	if gate != nil {
		<-gate
	}
	return w.Leave(ctx, p)
}

// running runs a node's push flow on w until the test ends.
func running(t *testing.T, w *flowWorld) node {
	t.Helper()
	return runningOver(t, w, idle{})
}

// runningOver is running over items.
func runningOver(t *testing.T, w *flowWorld, items players.ConnectionsItems) node {
	t.Helper()
	g := newServerOver(w, &guard{}, time.Hour, items)
	go func() { _ = g.pushes.Run(t.Context()) }()
	return g
}

func TestSessionsTheServerEnds(t *testing.T) {
	t.Run("a join holding more deliveries than it may ends as delivery_backlog", func(t *testing.T) {
		g := running(t, &flowWorld{flood: 200})
		o := pushtest.New(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.Out), token, ayla); err != nil {
			t.Fatal(err)
		}
		if got := o.Ended(t); got != model.EndDeliveryBacklog {
			t.Fatalf("ended as %s", got)
		}
	})
	t.Run("a rejoin the flowWorld refuses after its stream broke ends as rejoin_failed", func(t *testing.T) {
		w := &flowWorld{}
		g := running(t, w)
		o := pushtest.New(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.Out), token, ayla); err != nil {
			t.Fatal(err)
		}
		w.failJoins(errors.New("boom"))
		w.reconnect()
		if got := o.Ended(t); got != model.EndRejoinFailed {
			t.Fatalf("ended as %s", got)
		}
	})
	t.Run(
		"a rejoin whose inventory read fails ends as rejoin_failed, so the client logs in again for a whole Welcome",
		func(t *testing.T) {
			w, items := &flowWorld{}, &inventories{}
			g := runningOver(t, w, items)
			o := pushtest.New(true)
			if err := g.Hello(t.Context(), g.Open("c-1", o.Out), token, ayla); err != nil {
				t.Fatal(err)
			}
			items.fail(errors.New("item module down"))
			w.reconnect()
			if got := o.Ended(t); got != model.EndRejoinFailed {
				t.Fatalf("ended as %s", got)
			}
		},
	)
}

// A rejoin the player didn't ask for sends the whole screen again, as a login does but with no token: pushes in the break may be lost.
func TestARejoinWelcomesThePlayerAgainWithNoToken(t *testing.T) {
	w, items := &flowWorld{}, &inventories{}
	g := runningOver(t, w, items)
	o := pushtest.New(false)
	s := g.Open("c-1", o.Out)
	if err := g.Hello(t.Context(), s, token, ayla); err != nil {
		t.Fatal(err)
	}
	if welcome := o.Welcomed(); welcome == nil || welcome.Token != "rotated" || welcome.InventoryRevision != 0 {
		t.Fatalf("login's welcome %+v", welcome)
	}
	items.hold(item.Inventory{Revision: 9})
	o.Forget()
	w.reconnect()
	deadline := time.Now().Add(5 * time.Second)
	for o.Welcomed() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	welcome := o.Welcomed()
	if welcome == nil || welcome.Token != "" || welcome.InventoryRevision != 9 ||
		welcome.GetCharacter().GetId() != ayla.String() ||
		welcome.MapId != "town" {
		t.Fatalf("rejoin's welcome %+v; want no token and the inventory read at the rejoin", welcome)
	}
}

// inventories answers the inventory it holds, or fails once told to.
type inventories struct {
	mu       sync.Mutex
	inv      item.Inventory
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

func (i *inventories) Inventory(context.Context, kernel.CharacterID) (item.Inventory, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.inv, i.err
}

func (i *inventories) hold(inv item.Inventory) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.inv = inv
}

func (i *inventories) fail(err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.err = err
}

// What a character sold to a shop may be bought back until it logs in again: a login ends the list, a rejoin of a player still logged in keeps it, and a list that can't be cleared fails no login.
func TestALoginEndsTheBuyBackListAndARejoinKeepsIt(t *testing.T) {
	w, items := &flowWorld{}, &inventories{}
	g := runningOver(t, w, items)
	o := pushtest.New(false)
	s := g.Open("c-1", o.Out)
	if err := g.Hello(t.Context(), s, token, ayla); err != nil {
		t.Fatal(err)
	}
	if items.clears() != 1 || items.cleared[0] != ayla {
		t.Fatalf("a login cleared %v, want the character once", items.cleared)
	}
	o.Forget()
	w.reconnect()
	deadline := time.Now().Add(5 * time.Second)
	for o.Welcomed() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if o.Welcomed() == nil || items.clears() != 1 {
		t.Fatalf(
			"the rejoin's welcome %v, and the list cleared %d times; a rejoin keeps what was sold",
			o.Welcomed(),
			items.clears(),
		)
	}
	items.clearErr = errors.New("the item module is down")
	g2 := runningOver(t, &flowWorld{}, items)
	if err := g2.Hello(t.Context(), g2.Open("c-2", pushtest.Quiet()), token, ayla); err != nil {
		t.Fatalf("a login whose clear failed: %v", err)
	}
}

// The registry and the router's address book never disagree: after a join, a replacement by a newer connection and a leave, a push reaches the connection the registry names for the character, the account and the login, and none once they left.
func TestTheRegistryAndTheRouterAgree(t *testing.T) {
	g := running(t, &flowWorld{})
	ctx := t.Context()
	// reached is whether the router holds the character, and the connection it ended is the one the account port found.
	reached := func() bool { return g.router.Item().Push(kernel.ToCharacter(ayla), item.InventoryChanged{}) }
	endAccount := func() bool {
		return g.router.Account().
			Push(kernel.ToAccount(acct), account.Revoked{Account: acct, Reason: account.RevokeLogout})
	}

	first := pushtest.New(true)
	one := g.Open("c-1", first.Out)
	if err := g.Hello(ctx, one, token, ayla); err != nil {
		t.Fatal(err)
	}
	if g.registry.ByCharacter(ayla) != one || g.registry.ByAccount(acct) != one || !reached() {
		t.Fatal("after a join, the registry and the router do not both hold the connection")
	}
	if !endAccount() {
		t.Fatal("the router holds no connection of the account after a join")
	}
	if got := first.Ended(t); got != model.EndSessionExpired {
		t.Fatalf("the account's end reached a connection that ended as %s, want the joined one", got)
	}

	second := pushtest.New(true)
	two := g.Open("c-2", second.Out)
	if err := g.Hello(ctx, two, token, ayla); err != nil {
		t.Fatal(err)
	}
	if g.registry.ByCharacter(ayla) != two || g.registry.ByAccount(acct) != two || !reached() {
		t.Fatal("after a newer connection joined, the registry and the router do not both hold it")
	}
	if !endAccount() {
		t.Fatal("the router holds no connection of the account after a replacement")
	}
	if got := second.Ended(t); got != model.EndSessionExpired {
		t.Fatalf("the account's end after a replacement ended the newer connection as %s", got)
	}

	g.Closed(one) // the replaced connection's late close takes nothing from the newer one
	if !reached() || g.registry.ByCharacter(ayla) != two {
		t.Fatal("the older connection's close took the character from the newer one")
	}
	g.Closed(two)
	if g.registry.ByCharacter(ayla) != nil || g.registry.ByAccount(acct) != nil || reached() || endAccount() {
		t.Fatal("after the leave, the registry or the router still holds the connection")
	}
}

// A closed connection stays in the router until its drop has reached the world, so a map's push in between is heard, not refused: a refusal would take the player off the map as a leave, and a match would forfeit.
func TestADropIsNeverBeatenByARefusedPush(t *testing.T) {
	gate := make(chan struct{})
	w := &flowWorld{dropGate: gate}
	g := newServer(w)
	o := pushtest.New(true)
	one := g.Open("c-1", o.Out)
	if err := g.Hello(t.Context(), one, token, ayla); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { defer close(closed); g.Closed(one) }()
	deadline := time.Now().Add(5 * time.Second)
	for w.dropped() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !g.router.World().Push(kernel.ToConnection("c-1"), appworld.Delivery{Conn: "c-1", Event: appworld.Damage{}}) {
		t.Fatal("a push while the drop was on its way to the world was refused")
	}
	close(gate)
	<-closed
	if w.dropped() != 1 || g.router.World().Push(kernel.ToConnection("c-1"), appworld.Delivery{Conn: "c-1"}) {
		t.Fatalf("%d drops, or the connection is still held after its close", w.dropped())
	}
}

// A join the world is too busy to take is tried again until it lands, so a login during a restart of the maps waits for them instead of failing; any other refusal is the login's.
func TestAJoinTheWorldIsTooBusyForIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &flowWorld{busyJoins: 3}
		g := newServer(w)
		o := pushtest.New(true)
		if err := g.Hello(t.Context(), g.Open("c-1", o.Out), token, ayla); err != nil {
			t.Fatalf("a login the world could take after three busy tries: %v", err)
		}
		if w.tried != 3 {
			t.Fatalf("%d busy tries, want 3", w.tried)
		}
		w.failJoins(errors.New("boom"))
		if err := g.Hello(t.Context(), g.Open("c-2", pushtest.Quiet()), token, ayla); err == nil || w.tried != 3 {
			t.Fatalf(
				"a refusal that is not busy: %v after %d busy tries; want it the login's, not tried again",
				err,
				w.tried,
			)
		}
	})
}
