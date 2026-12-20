package account_test

import (
	"context"
	"reflect"
	"testing"

	"time"

	application "finga/internal/application/account"
	"finga/internal/application/account/password"
	"finga/internal/model/kernel"
)

// The module pushes each session it ends, with why and to whom, in order: a login ends the account's older ones, a logout one session, and logging out everywhere all.
func TestTheModulePushesEachEndedSession(t *testing.T) {
	ctx := context.Background()
	got := &pushes{}
	m := build(t, newFakeStore(), password.NewHasher(cheapHash, 4, time.Second), got)
	acc := register(t, m, "alice", "correct horse")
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
	want := []pushed{
		{kernel.ToAccount(acc.ID), application.Revoked{Account: acc.ID, Reason: application.RevokeNewLogin}},
		{
			kernel.ToSession(p.SessionID),
			application.SessionRevoked{Session: p.SessionID, Reason: application.RevokeLogout},
		},
		{kernel.ToAccount(acc.ID), application.Revoked{Account: acc.ID, Reason: application.RevokeLogout}},
	}
	if !reflect.DeepEqual(got.all(), want) {
		t.Fatalf("pushed %+v, want %+v", got.all(), want)
	}
}
