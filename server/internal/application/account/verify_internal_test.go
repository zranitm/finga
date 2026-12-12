package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/shared/kernel"
)

type noAccounts struct{ Store }

func (noAccounts) FindByUsername(context.Context, string) (model.Credentials, error) {
	return model.Credentials{}, kernel.ErrAccountNotFound
}

func (noAccounts) Settings(context.Context, kernel.AccountID) (model.Settings, error) {
	return model.Settings{}, kernel.ErrAccountNotFound
}

func (noAccounts) SessionRevoked(context.Context, kernel.SessionID, string) {}
func (noAccounts) AccountRevoked(context.Context, kernel.AccountID, string) {}

func TestUnknownUsernameVerifiesADummyHash(t *testing.T) {
	svc, err := newCases(
		casesDeps{
			Store:    noAccounts{},
			Notifier: noAccounts{},
			Hasher: password.NewHasher(
				password.Params{Time: 1, Memory: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32},
				4,
				time.Second,
			),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if svc.dummy == "" {
		t.Fatal("no dummy hash")
	}
	if _, err := svc.Verify(context.Background(), "nobody", "whatever"); !errors.Is(err, kernel.ErrUnauthenticated) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestAHasherThatCannotHashFailsTheBuild(t *testing.T) {
	stuck := password.NewHasher(
		password.Params{Time: 1, Memory: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32},
		0,
		time.Millisecond,
	) // no slot ever frees
	if _, err := newCases(
		casesDeps{Store: noAccounts{}, Notifier: noAccounts{}, Hasher: stuck},
	); !errors.Is(
		err,
		password.ErrBusy,
	) {
		t.Fatalf("newCases with a hasher that cannot hash: %v", err)
	}
}
