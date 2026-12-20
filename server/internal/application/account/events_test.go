package account_test

import (
	"context"
	"testing"

	application "finga/internal/application/account"
)

// The subscription hears each session the module ends, with why, in order: a login ends the older ones, a logout one, and logging out everywhere all.
func TestTheSubscriptionHearsOfEachEndedSession(t *testing.T) {
	ctx := context.Background()
	m := newModule(t, newFakeStore())
	acc := register(t, m, "alice", "correct horse")
	sub := m.Subscribe()
	token, err := m.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Validate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Revoke(ctx, p.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := m.RevokeAll(ctx, acc.ID); err != nil {
		t.Fatal(err)
	}
	want := []application.Event{
		application.Revoked{Account: acc.ID, Reason: application.RevokeNewLogin},
		application.SessionRevoked{Session: p.SessionID, Reason: application.RevokeLogout},
		application.Revoked{Account: acc.ID, Reason: application.RevokeLogout},
	}
	for _, w := range want {
		select { // each call queues its event before it returns
		case got := <-sub.C():
			if got != w {
				t.Fatalf("got %+v, want %+v", got, w)
			}
		default:
			t.Fatalf("no %+v was told", w)
		}
	}
}

// A newer subscription replaces the older, which ends.
func TestANewerSubscriptionReplacesTheOlder(t *testing.T) {
	m := newModule(t, newFakeStore())
	older := m.Subscribe()
	if m.Subscribe() == older {
		t.Fatal("a second subscription is the first")
	}
	select {
	case <-older.Done():
	default:
		t.Fatal("subscribing again left the older subscription open")
	}
}
