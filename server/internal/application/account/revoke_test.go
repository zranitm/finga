package account_test

import (
	"testing"

	"finga/internal/application/account"
	"finga/internal/shared/kernel"
)

// Each reason the module ends sessions for reaches a subscribed node by name, and one it has no name for as RevokeUnspecified.
func TestEachRevokeReasonReachesTheServer(t *testing.T) {
	m, notes := account.SessionsOnly()
	sub := m.Subscribe("gw")
	for _, tt := range []struct {
		reason string
		want   account.RevokeReason
	}{
		{"token reuse", account.RevokeTokenReuse},
		{"logged out", account.RevokeLogout},
		{"logged in elsewhere", account.RevokeNewLogin},
		{"a reason the module has no name for", account.RevokeUnspecified},
	} {
		session, acc := kernel.NewSessionID(), kernel.NewAccountID()
		notes.SessionRevoked(t.Context(), session, tt.reason)
		notes.AccountRevoked(t.Context(), acc, tt.reason)
		if got := <-sub.C(); got != (account.SessionRevoked{Session: session, Reason: tt.want}) {
			t.Fatalf("%q: a session's end went out as %+v; want %v", tt.reason, got, tt.want)
		}
		if got := <-sub.C(); got != (account.Revoked{Account: acc, Reason: tt.want}) {
			t.Fatalf("%q: an account's went out as %+v; want %v", tt.reason, got, tt.want)
		}
	}
}
