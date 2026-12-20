package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

type noAccounts struct{ Store }

func (noAccounts) FindByUsername(context.Context, string) (model.Credentials, error) {
	return model.Credentials{}, kernel.ErrAccountNotFound
}

func (noAccounts) Settings(context.Context, kernel.AccountID) (model.Settings, error) {
	return model.Settings{}, kernel.ErrAccountNotFound
}

func TestUnknownUsernameVerifiesADummyHash(t *testing.T) {
	svc, err := NewModuleOver(
		noAccounts{},
		password.NewHasher(
			password.Params{Time: 1, Memory: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32},
			4,
			time.Second,
		),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if svc.dummy == "" {
		t.Fatal("no dummy hash")
	}
	if _, err := svc.verify(context.Background(), "nobody", "whatever"); !errors.Is(err, kernel.ErrUnauthenticated) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestAHasherThatCannotHashFailsTheBuild(t *testing.T) {
	stuck := password.NewHasher(
		password.Params{Time: 1, Memory: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32},
		0,
		time.Millisecond,
	) // no slot ever frees
	if _, err := NewModuleOver(noAccounts{}, stuck, nil); !errors.Is(err, password.ErrBusy) {
		t.Fatalf("a module with a hasher that cannot hash: %v", err)
	}
}
