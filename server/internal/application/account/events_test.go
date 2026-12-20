package account

import (
	"testing"

	"finga/internal/model/kernel"
)

// The subscription hears each ended session the module tells of, with why, in order.
func TestTheSubscriptionHearsOfEachEndedSession(t *testing.T) {
	m, n := SessionsOnly()
	sessionID, accountID := kernel.NewSessionID(), kernel.NewAccountID()
	sub := m.Subscribe()
	n.SessionRevoked(t.Context(), sessionID, ReasonTokenReuse)
	n.AccountRevoked(t.Context(), accountID, ReasonNewLogin)
	n.AccountRevoked(t.Context(), accountID, ReasonLogout)
	want := []Event{
		SessionRevoked{Session: sessionID, Reason: RevokeTokenReuse},
		Revoked{Account: accountID, Reason: RevokeNewLogin},
		Revoked{Account: accountID, Reason: RevokeLogout},
	}
	for _, w := range want {
		if got := <-sub.C(); got != w {
			t.Fatalf("got %+v, want %+v", got, w)
		}
	}
}

// A newer subscription replaces the older, which ends.
func TestANewerSubscriptionReplacesTheOlder(t *testing.T) {
	m, _ := SessionsOnly()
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
