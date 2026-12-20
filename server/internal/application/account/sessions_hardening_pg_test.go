package account_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/account"
	"finga/internal/application/account/password"
	repository "finga/internal/infra/repository/account"
	"finga/internal/infra/repository/dbtest"
	"finga/internal/model/kernel"
)

// heard is the session ends a module pushed, as they come.
type heard struct {
	mu  sync.Mutex
	all []application.Event
}

func (h *heard) Push(_ kernel.Address, e application.Event) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.all = append(h.all, e)
	return true
}

// sessions are the single sessions ended so far, and accounts the whole accounts' ones.
func (h *heard) sessions() (out []application.SessionRevoked) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.all {
		if s, ok := e.(application.SessionRevoked); ok {
			out = append(out, s)
		}
	}
	return out
}

func (h *heard) accounts() (out []application.Revoked) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.all {
		if r, ok := e.(application.Revoked); ok {
			out = append(out, r)
		}
	}
	return out
}

// underSynctest runs f on fake time against a fresh database, opening the pool inside the bubble as synctest requires.
func underSynctest(
	t *testing.T,
	f func(t *testing.T, svc *application.Module, store *repository.Store, hooks *heard),
) {
	t.Helper()
	url := dbtest.URL(t)
	synctest.Test(t, func(t *testing.T) {
		pool, err := pgxpool.New(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		store := repository.New(pool, nil)
		hooks := &heard{}
		svc, err := application.NewModuleOver(store, password.NewHasher(cheapHash, 4, time.Second), hooks)
		if err != nil {
			t.Fatal(err)
		}
		f(t, svc, store, hooks)
	})
}

func loginAs(t *testing.T, svc *application.Module, username string) (token string, accountID kernel.AccountID) {
	t.Helper()
	ctx := context.Background()
	acc, err := svc.Register(ctx, application.Credentials{Username: username, Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	token, err = svc.Login(ctx, application.Credentials{Username: username, Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	return token, acc.ID
}

func TestRotationGraceAndReuse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run(
		"the retired token works any number of times inside the grace; a use after it is reuse and ends the session",
		func(t *testing.T) {
			underSynctest(t, func(t *testing.T, svc *application.Module, _ *repository.Store, hooks *heard) {
				token, _ := loginAs(t, svc, "alice")
				p, err := svc.Validate(ctx, token)
				if err != nil {
					t.Fatal(err)
				}
				rotated, err := svc.Rotate(ctx, p.SessionID)
				if err != nil || rotated == token || rotated == "" {
					t.Fatalf("rotate: %q, %v", rotated, err)
				}
				time.Sleep(30 * time.Second)
				for range 3 { // a Hello retried after a lost Welcome, calls across a reconnect's rotation
					if q, err := svc.Validate(ctx, token); err != nil || q.SessionID != p.SessionID {
						t.Fatalf("old token inside the grace: %+v, %v", q, err)
					}
				}
				if _, err := svc.Validate(ctx, rotated); err != nil {
					t.Fatalf("the current token after the old one was used: %v", err)
				}
				time.Sleep(31 * time.Second)
				if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("old token after the grace: %v", err)
				}
				if _, err := svc.Validate(ctx, rotated); !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("the current token after a reuse: %v", err)
				}
				if got := hooks.sessions(); !slices.Equal(
					got,
					[]application.SessionRevoked{{Session: p.SessionID, Reason: application.RevokeTokenReuse}},
				) {
					t.Fatalf("session ends %+v", got)
				}
				if _, err := svc.Rotate(ctx, p.SessionID); !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("rotating a revoked session: %v", err)
				}
				if err := svc.Check(ctx, p.SessionID); !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("check of a revoked session: %v", err)
				}
			})
		},
	)

	t.Run("the retired token used after the grace is reuse too", func(t *testing.T) {
		underSynctest(t, func(t *testing.T, svc *application.Module, _ *repository.Store, hooks *heard) {
			token, _ := loginAs(t, svc, "bob")
			p, err := svc.Validate(ctx, token)
			if err != nil {
				t.Fatal(err)
			}
			current, err := svc.Rotate(ctx, p.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(61 * time.Second)
			if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
				t.Fatalf("retired token after the grace: %v", err)
			}
			if _, err := svc.Validate(ctx, current); !errors.Is(err, kernel.ErrUnauthenticated) {
				t.Fatalf("the current token after a reuse: %v", err)
			}
			if got := hooks.sessions(); !slices.Equal(
				got,
				[]application.SessionRevoked{{Session: p.SessionID, Reason: application.RevokeTokenReuse}},
			) {
				t.Fatalf("session ends %+v", got)
			}
		})
	})

	t.Run("a second rotation retires the current token, not the one before", func(t *testing.T) {
		underSynctest(t, func(t *testing.T, svc *application.Module, _ *repository.Store, _ *heard) {
			token, _ := loginAs(t, svc, "carol")
			p, _ := svc.Validate(ctx, token)
			second, _ := svc.Rotate(ctx, p.SessionID)
			third, _ := svc.Rotate(ctx, p.SessionID)
			if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
				t.Fatalf("the first token after two rotations: %v", err)
			}
			if _, err := svc.Validate(ctx, third); err != nil {
				t.Fatalf("an unknown token does not end the session: %v", err)
			}
			if _, err := svc.Validate(ctx, second); err != nil {
				t.Fatalf("the retired token inside the grace: %v", err)
			}
		})
	})
}

func TestSlidingExpiry(t *testing.T) {
	t.Parallel()
	underSynctest(t, func(t *testing.T, svc *application.Module, store *repository.Store, _ *heard) {
		ctx := context.Background()
		start := time.Now()
		at := func(d time.Duration) { time.Sleep(time.Until(start.Add(d))) }
		token, _ := loginAs(t, svc, "alice")
		p, err := svc.Validate(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		expiresAt := func() time.Time {
			t.Helper()
			s, err := store.FindSession(ctx, p.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			return s.ExpiresAt
		}
		day := 24 * time.Hour
		if got := expiresAt(); !got.Equal(start.Add(7 * day)) {
			t.Fatalf("after login expires at %v", got)
		}
		// After 5 minutes nothing moves; after 10 the idle week restarts.
		at(5 * time.Minute)
		if _, err := svc.Validate(ctx, token); err != nil {
			t.Fatal(err)
		}
		if got := expiresAt(); !got.Equal(start.Add(7 * day)) {
			t.Fatalf("extended after 5 minutes: %v", got)
		}
		at(10 * time.Minute)
		if _, err := svc.Validate(ctx, token); err != nil {
			t.Fatal(err)
		}
		if got := expiresAt(); !got.Equal(start.Add(10*time.Minute + 7*day)) {
			t.Fatalf("not extended after 10 minutes: %v", got)
		}
		// Used every six days, the session stays alive, until the 30-day cap.
		for _, d := range []time.Duration{6 * day, 12 * day, 18 * day, 24 * day} {
			at(d)
			if _, err := svc.Validate(ctx, token); err != nil {
				t.Fatalf("at %v: %v", d, err)
			}
		}
		if got := expiresAt(); !got.Equal(start.Add(30 * day)) {
			t.Fatalf("not capped at 30 days: %v", got)
		}
		at(29*day + 23*time.Hour)
		if _, err := svc.Validate(ctx, token); err != nil {
			t.Fatalf("just before the cap: %v", err)
		}
		at(30 * day)
		if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("at 30 days: %v", err)
		}
		if err := svc.Check(ctx, p.SessionID); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("check at 30 days: %v", err)
		}
		token2, _ := loginAs(t, svc, "bob")
		time.Sleep(7 * day)
		if _, err := svc.Validate(ctx, token2); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("idle for a week: %v", err)
		}
	})
}

func TestLogOutEverywhere(t *testing.T) {
	t.Parallel()
	underSynctest(t, func(t *testing.T, svc *application.Module, _ *repository.Store, hooks *heard) {
		ctx := context.Background()
		token, accountID := loginAs(t, svc, "alice")
		p, err := svc.Validate(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.Check(ctx, p.SessionID); err != nil {
			t.Fatal(err)
		}
		if err := svc.RevokeAll(ctx, accountID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("after logging out everywhere: %v", err)
		}
		if err := svc.Check(ctx, p.SessionID); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("check after logging out everywhere: %v", err)
		}
		// The login ended the account's older sessions once; logging out everywhere ended them again.
		if got := hooks.accounts(); !slices.Equal(got, []application.Revoked{
			{Account: accountID, Reason: application.RevokeNewLogin},
			{Account: accountID, Reason: application.RevokeLogout},
		}) {
			t.Fatalf("account ends %+v", got)
		}
		token2, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"})
		if err != nil {
			t.Fatal(err)
		}
		p2, _ := svc.Validate(ctx, token2)
		if err := svc.Revoke(ctx, p2.SessionID); err != nil {
			t.Fatal(err)
		}
		if got := hooks.sessions(); !slices.Equal(
			got,
			[]application.SessionRevoked{{Session: p2.SessionID, Reason: application.RevokeLogout}},
		) {
			t.Fatalf("session ends %+v", got)
		}
	})
}
