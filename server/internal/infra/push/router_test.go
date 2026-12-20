package push_test

import (
	"log/slog"
	"testing"
	"time"

	"finga/internal/application/online"

	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/infra/push"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/panics"
)

// endpoint is a connection as the router holds it, over a socket that keeps what it is sent.
type endpoint struct {
	out   *push.Outbox
	sock  *socket
	ended chan model.EndReason
	hold  chan struct{} // when set, End waits for it to close
}

// Detached has nothing to join again.
func (*endpoint) Detached() {}

func newEndpoint(hold chan struct{}) *endpoint {
	s := &socket{}
	return &endpoint{
		out:   push.NewOutbox(s, s, slog.New(slog.DiscardHandler)),
		sock:  s,
		ended: make(chan model.EndReason, 4),
		hold:  hold,
	}
}

func (e *endpoint) Queue() online.Queue { return e.out }

func (e *endpoint) End(reason model.EndReason) {
	if e.hold != nil {
		<-e.hold
	}
	e.ended <- reason
}

// sent is how many messages the connection was written.
func (e *endpoint) sent() int {
	e.sock.mu.Lock()
	defer e.sock.mu.Unlock()
	return len(e.sock.sent)
}

func newRouter() *push.Router {
	log := slog.New(slog.DiscardHandler)
	return push.NewRouter(log, panics.NewRecorder(log, nil))
}

var changed = item.InventoryChanged{Revision: 3}

// A push goes to the connection its address names, and is not reached when the book holds none.
func TestAPushGoesToTheConnectionItsAddressNames(t *testing.T) {
	r := newRouter()
	first, second := newEndpoint(nil), newEndpoint(nil)
	r.Open("c-1", first)
	r.Open("c-2", second)
	ayla, bruno := kernel.NewCharacterID(), kernel.NewCharacterID()
	r.Play(ayla, "c-1")
	r.Play(bruno, "c-2")
	items := r.Item()
	if !items.Push(kernel.ToCharacter(ayla), changed) || first.sent() != 1 || second.sent() != 0 {
		t.Fatalf("a push to Ayla: sent %d and %d, want her connection's only", first.sent(), second.sent())
	}
	if !items.Push(kernel.ToConnection("c-2"), changed) || second.sent() != 1 {
		t.Fatalf("a push to c-2 sent %d to it, want 1", second.sent())
	}
	if items.Push(kernel.ToCharacter(kernel.NewCharacterID()), changed) ||
		items.Push(kernel.ToConnection("c-9"), changed) {
		t.Fatal("a push to a character or a connection the book does not hold was reached")
	}
	if first.sent()+second.sent() != 2 {
		t.Fatalf("a push nobody holds was written: %d and %d sent", first.sent(), second.sent())
	}
}

// A newer connection takes the character, an older one's leaving leaves them with it, and a closed connection leaves no name behind.
func TestACharacterFollowsTheNewestConnectionAndLeavesWithIt(t *testing.T) {
	r := newRouter()
	older, newer := newEndpoint(nil), newEndpoint(nil)
	r.Open("c-1", older)
	r.Open("c-2", newer)
	ayla := kernel.NewCharacterID()
	r.Play(ayla, "c-1")
	r.Play(ayla, "c-2")
	items := r.Item()
	items.Push(kernel.ToCharacter(ayla), changed)
	if older.sent() != 0 || newer.sent() != 1 {
		t.Fatalf("after a newer join: sent %d and %d, want the newer's only", older.sent(), newer.sent())
	}
	r.Unplay(ayla, "c-1") // the older connection's late leave
	r.Close("c-1")
	if !items.Push(kernel.ToCharacter(ayla), changed) || newer.sent() != 2 {
		t.Fatalf("the older connection's end took Ayla off the newer one: sent %d", newer.sent())
	}
	r.Close("c-2")
	if items.Push(kernel.ToCharacter(ayla), changed) || items.Push(kernel.ToConnection("c-2"), changed) {
		t.Fatal("a push reached a connection that was closed")
	}
}

// An end of sessions reaches the connection of the account, or of one login session, with the reason; the account's revoke never waits for the connection to end.
func TestASessionEndIsHandedOffAndNeverWaits(t *testing.T) {
	r := newRouter()
	hold := make(chan struct{})
	e := newEndpoint(hold)
	r.Open("c-1", e)
	acc, session := kernel.NewAccountID(), kernel.NewSessionID()
	r.Login(acc, session, "c-1")
	accounts := r.Account()
	done := make(chan bool)
	go func() {
		done <- accounts.Push(kernel.ToAccount(acc), account.Revoked{Account: acc, Reason: account.RevokeNewLogin})
	}()
	select {
	case reached := <-done:
		if !reached {
			t.Fatal("the account's connection was not reached")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Push waited for a connection that was slow to end")
	}
	close(hold)
	if got := <-e.ended; got != model.EndLoggedInElsewhere {
		t.Fatalf("a new login ended it as %s, want logged_in_elsewhere", got)
	}
	for name, tt := range map[string]struct {
		to    kernel.Address
		event account.Event
	}{
		"a logout":       {kernel.ToAccount(acc), account.Revoked{Account: acc, Reason: account.RevokeLogout}},
		"a reused token": {kernel.ToSession(session), account.SessionRevoked{Session: session, Reason: account.RevokeTokenReuse}},
	} {
		if !accounts.Push(tt.to, tt.event) {
			t.Fatalf("%s: the connection was not reached", name)
		}
		if got := <-e.ended; got != model.EndSessionExpired {
			t.Fatalf("%s ended it as %s, want session_expired", name, got)
		}
	}
	if accounts.Push(kernel.ToAccount(kernel.NewAccountID()), account.Revoked{Reason: account.RevokeLogout}) ||
		accounts.Push(kernel.ToSession(kernel.NewSessionID()), account.SessionRevoked{}) {
		t.Fatal("an end of an account or a session nobody holds was reached")
	}
	r.Close("c-1")
	if accounts.Push(kernel.ToAccount(acc), account.Revoked{Account: acc, Reason: account.RevokeLogout}) {
		t.Fatal("a closed connection still held its login")
	}
}

// A close takes only the names its connection still holds: after a replacement, the older one's close leaves the newer one's character, account and login in place.
func TestACloseAfterAReplacementLeavesTheNewerConnectionsNames(t *testing.T) {
	r := newRouter()
	older, newer := newEndpoint(nil), newEndpoint(nil)
	r.Open("c-1", older)
	r.Open("c-2", newer)
	ayla, acct, login := kernel.NewCharacterID(), kernel.NewAccountID(), kernel.NewSessionID()
	r.Play(ayla, "c-1")
	r.Login(acct, login, "c-1")
	r.Play(ayla, "c-2")
	r.Login(acct, login, "c-2")
	r.Close("c-1")
	if !r.Item().Push(kernel.ToCharacter(ayla), changed) || newer.sent() != 1 {
		t.Fatal("the older connection's close took the character from the newer one")
	}
	if !r.Account().Push(kernel.ToAccount(acct), account.Revoked{Account: acct}) ||
		!r.Account().Push(kernel.ToSession(login), account.Revoked{Account: acct}) {
		t.Fatal("the older connection's close took the account or the login from the newer one")
	}
}
