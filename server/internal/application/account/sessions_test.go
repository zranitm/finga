package account_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	application "finga/internal/application/account"
	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

var cheapHash = password.Params{Time: 1, Memory: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32}

// idleTTL is the session policy's idle lifetime; the tests that move time run under synctest.
const idleTTL = 7 * 24 * time.Hour

// pushed is a session end the module pushed, and where.
type pushed struct {
	To    kernel.Address
	Event application.Event
}

// pushes is the module's push port: it keeps what the module pushed, in order, and reports every connection reached.
type pushes struct {
	mu  sync.Mutex
	got []pushed
}

func (p *pushes) Push(to kernel.Address, e application.Event) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, pushed{to, e})
	return true
}

// all is what was pushed so far.
func (p *pushes) all() []pushed {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.got)
}

func newModule(t *testing.T, store application.Store) *application.Module {
	t.Helper()
	return build(t, store, password.NewHasher(cheapHash, 4, time.Second), &pushes{})
}

func build(t *testing.T, store application.Store, h *password.Hasher, push application.Push) *application.Module {
	t.Helper()
	svc, err := application.NewModuleOver(store, h, push)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func register(t *testing.T, svc *application.Module, username, pw string) application.Account {
	t.Helper()
	acc, err := svc.Register(context.Background(), application.Credentials{Username: username, Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	return acc
}

func TestRegister(t *testing.T) {
	ctx := context.Background()
	t.Run("valid", func(t *testing.T) {
		store := newFakeStore()
		svc := newModule(t, store)
		acc := register(t, svc, "Alice_01", "correct horse")
		stored := store.accounts[acc.ID]
		// created_at is the store's, not a clock the use cases reads.
		if acc.Username != "Alice_01" || acc.ID.IsZero() || acc.CreatedAt.IsZero() ||
			!acc.CreatedAt.Equal(stored.Account.CreatedAt) ||
			!reflect.DeepEqual(acc.Settings, model.Settings{}) {
			t.Fatalf("account = %+v", acc)
		}
		if !strings.HasPrefix(stored.PasswordHash, "$argon2id$v=19$") {
			t.Fatalf("stored hash is not argon2id PHC: %q", stored.PasswordHash)
		}
		if strings.Contains(stored.PasswordHash, "correct horse") {
			t.Fatal("the password reached the repository")
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		tests := []struct {
			name     string
			username string
			password string
			want     error
		}{
			{"username too short", "ab", "longenough", kernel.ErrBadUsername},
			{"username too long", strings.Repeat("a", 17), "longenough", kernel.ErrBadUsername},
			{"username with a space", "al ice", "longenough", kernel.ErrBadUsername},
			{"username with a dash", "al-ice", "longenough", kernel.ErrBadUsername},
			{"username with unicode letters", "alicé", "longenough", kernel.ErrBadUsername},
			{"empty username", "", "longenough", kernel.ErrBadUsername},
			{"password too short", "alice", "1234567", kernel.ErrBadPassword},
			{"password too long", "alice", strings.Repeat("p", 129), kernel.ErrBadPassword},
			{"empty password", "alice", "", kernel.ErrBadPassword},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				store := newFakeStore()
				svc := newModule(t, store)
				_, err := svc.Register(ctx, application.Credentials{Username: tt.username, Password: tt.password})
				if !errors.Is(err, tt.want) {
					t.Fatalf("err = %v, want %v", err, tt.want)
				}
				if store.txCount != 0 {
					t.Fatal("an invalid input reached the store")
				}
			})
		}
	})

	t.Run("boundary lengths are accepted", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		register(t, svc, "abc", "12345678")
		register(t, svc, strings.Repeat("Z", 16), strings.Repeat("p", 128))
	})

	t.Run("a duplicate becomes conflict", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		register(t, svc, "alice", "correct horse")
		_, err := svc.Register(ctx, application.Credentials{Username: "ALICE", Password: "correct horse"})
		if !errors.Is(err, kernel.ErrUsernameTaken) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestVerify(t *testing.T) {
	ctx := context.Background()
	svc := newModule(t, newFakeStore())
	acc := register(t, svc, "alice", "correct horse")
	tests := []struct {
		name     string
		username string
		password string
		wantErr  bool
	}{
		{"correct password", "alice", "correct horse", false},
		{"username in another case", "ALICE", "correct horse", false},
		{"wrong password", "alice", "correct horsE", true},
		{"unknown user", "bob", "correct horse", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := svc.Verify(ctx, tt.username, tt.password)
			if tt.wantErr {
				if !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("err = %v, want ErrUnauthenticated", err)
				}
				return
			}
			if err != nil || id != acc.ID {
				t.Fatalf("id = %s, err = %v", id, err)
			}
		})
	}
}

// Once the cost is raised, an old hash checks faster than an unknown username's dummy, so a login upgrades it.
func TestALoginUpgradesAHashMadeAtAnotherCost(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	acc := register(t, newModule(t, store), "alice", "correct horse")
	old := store.accounts[acc.ID].PasswordHash
	raised := cheapHash
	raised.Time = 2
	svc := build(t, store, password.NewHasher(raised, 4, time.Second), &pushes{})

	if _, err := svc.Login(
		ctx,
		application.Credentials{Username: "alice", Password: "wrong horse"},
	); !errors.Is(
		err,
		kernel.ErrUnauthenticated,
	) {
		t.Fatalf("err = %v", err)
	}
	if store.accounts[acc.ID].PasswordHash != old {
		t.Fatal("a failed login replaced the hash")
	}
	if _, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	upgraded := store.accounts[acc.ID].PasswordHash
	if !strings.Contains(upgraded, "$m=8192,t=2,p=1$") {
		t.Fatalf("after a login the hash is %q, want it at the configured cost", upgraded)
	}
	if ok, err := password.Verify(upgraded, "correct horse"); err != nil || !ok {
		t.Fatalf("the upgraded hash does not verify: %v %v", ok, err)
	}
	if _, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	if store.accounts[acc.ID].PasswordHash != upgraded {
		t.Fatal("a hash already at the configured cost was made again")
	}
}

func TestLoginIssuesATokenAndStoresOnlyItsHash(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := newModule(t, store)
	acc := register(t, svc, "alice", "correct horse")
	before := time.Now()
	token, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"})
	after := time.Now()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 {
		t.Fatalf("token %q looks short for 32 random bytes", token)
	}
	if len(store.insertedTokenHashes) != 1 {
		t.Fatalf("%d sessions inserted", len(store.insertedTokenHashes))
	}
	want := sha256.Sum256([]byte(token))
	if string(store.insertedTokenHashes[0]) != string(want[:]) {
		t.Fatal("the stored hash is not SHA-256 of the token")
	}
	for _, se := range store.sessions {
		if strings.Contains(string(se.TokenHash), token) {
			t.Fatal("the token itself reached the repository")
		}
		if se.ExpiresAt.Before(before.Add(idleTTL)) || se.ExpiresAt.After(after.Add(idleTTL)) ||
			se.AccountID != acc.ID {
			t.Fatalf("session = %+v", se)
		}
	}
	p, err := svc.Validate(ctx, token)
	if err != nil || p.AccountID != acc.ID || p.SessionID.IsZero() {
		t.Fatalf("validate = %+v, %v", p, err)
	}
	t.Run("a second login revokes the first session", func(t *testing.T) {
		token2, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"})
		if err != nil {
			t.Fatal(err)
		}
		if token2 == token {
			t.Fatal("same token twice")
		}
		if _, err := svc.Validate(ctx, token); !errors.Is(err, kernel.ErrUnauthenticated) {
			t.Fatalf("first token still validates: %v", err)
		}
		if store.activeSessions(acc.ID) != 1 {
			t.Fatalf("%d active sessions", store.activeSessions(acc.ID))
		}
	})
}

// A login locks the account, ends its other sessions and starts the new one in one transaction, and writes nothing outside it.
func TestALoginWritesInOneTransaction(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := newModule(t, store)
	register(t, svc, "alice", "correct horse")
	tx, alone := store.txCount, store.aloneCount
	if _, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	if got := store.txCount - tx; got != 1 {
		t.Fatalf("a login opened %d transactions, want 1", got)
	}
	if got := store.aloneCount - alone; got != 0 {
		t.Fatalf("a login made %d writes outside its transaction", got)
	}
}

func TestValidateFailsTheSameWayForEveryBadToken(t *testing.T) {
	ctx := context.Background()
	login := func(t *testing.T, svc *application.Module) string {
		t.Helper()
		register(t, svc, "alice", "correct horse")
		token, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	tests := []struct {
		name  string
		token func(t *testing.T, svc *application.Module) string
	}{
		{"unknown token", func(*testing.T, *application.Module) string { return "not-a-token" }},
		{"empty token", func(*testing.T, *application.Module) string { return "" }},
		{"expired token", func(t *testing.T, svc *application.Module) string {
			tok := login(t, svc)
			time.Sleep(idleTTL) // exactly the lifetime: no longer valid
			return tok
		}},
		{"revoked token", func(t *testing.T, svc *application.Module) string {
			tok := login(t, svc)
			p, err := svc.Validate(ctx, tok)
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.Revoke(ctx, p.SessionID); err != nil {
				t.Fatal(err)
			}
			return tok
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := newModule(t, newFakeStore())
				_, err := svc.Validate(ctx, tt.token(t, svc))
				if !errors.Is(err, kernel.ErrUnauthenticated) {
					t.Fatalf("err = %v, want ErrUnauthenticated", err)
				}
			})
		})
	}
	t.Run("a token just before expiry still validates", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := newModule(t, newFakeStore())
			tok := login(t, svc)
			time.Sleep(idleTTL - time.Second)
			if _, err := svc.Validate(ctx, tok); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func TestLoginThrottling(t *testing.T) {
	ctx := context.Background()
	t.Run("too many attempts for one username give rate_limited, which resets after the window", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := newModule(t, newFakeStore())
			register(t, svc, "alice", "correct horse")
			for i := range 5 {
				if _, err := svc.Login(
					ctx,
					application.Credentials{Username: "alice", Password: "wrong"},
				); !errors.Is(
					err,
					kernel.ErrUnauthenticated,
				) {
					t.Fatalf("attempt %d: %v", i, err)
				}
			}
			_, err := svc.Login(ctx, application.Credentials{Username: "ALICE", Password: "correct horse"})
			if !errors.Is(err, kernel.ErrLoginRateLimited) {
				t.Fatalf("sixth attempt: %v, want rate_limited even with the right password", err)
			}
			time.Sleep(time.Minute)
			if _, err := svc.Login(
				ctx,
				application.Credentials{Username: "alice", Password: "correct horse"},
			); err != nil {
				t.Fatalf("after the window: %v", err)
			}
		})
	})
	t.Run("a username no registration could have made is bad credentials and takes no bucket", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		for _, name := range []string{strings.Repeat("a", 64<<10), "ab", "has space", "bad-name"} {
			for i := range 10 {
				if _, err := svc.Login(
					ctx,
					application.Credentials{Username: name, Password: "wrong"},
				); !errors.Is(
					err,
					kernel.ErrUnauthenticated,
				) {
					t.Fatalf("%.10q attempt %d: %v, want bad credentials every time, never rate_limited", name, i, err)
				}
			}
		}
	})
	t.Run("one username's throttle leaves the others alone: per-IP limits are the edge's (nginx)", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		register(t, svc, "alice", "correct horse")
		for i := range 5 {
			_, _ = svc.Login(ctx, application.Credentials{Username: fmt.Sprintf("user%d", i), Password: "wrong"})
		}
		if _, err := svc.Login(ctx, application.Credentials{Username: "alice", Password: "correct horse"}); err != nil {
			t.Fatalf("another username: %v", err)
		}
	})
	t.Run("Verify itself is not throttled: the handler's job", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		register(t, svc, "alice", "correct horse")
		for range 10 {
			if _, err := svc.Verify(ctx, "alice", "correct horse"); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	svc := newModule(t, newFakeStore())
	acc := register(t, svc, "alice", "correct horse")
	// Any action the client names: the server checks the shape, and a left Shift on its own is a key.
	want := model.Settings{
		AutoAssignPoints: true,
		HideMinimap:      true,
		Zoom:             0.375,
		Walk:             true,
		Keys:             map[string]string{"attack": "KeyV", "skill1": "ShiftLeft", "someLaterAction": "Digit9"},
	}
	if err := svc.UpdateSettings(ctx, acc.ID, want); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Settings(ctx, acc.ID); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %+v, %v; want %+v", got, err, want)
	}
	many := map[string]string{}
	for i := range model.MaxKeyBindings + 1 {
		many[fmt.Sprintf("a%d", i)] = fmt.Sprintf("K%d", i)
	}
	for name, keys := range map[string]map[string]string{
		"one key for two actions":     {"attack": "KeyV", "skill1": "KeyV"},
		"Enter, the chat's":           {"attack": "Enter"},
		"the numpad's Enter":          {"attack": "NumpadEnter"},
		"Esc, the windows'":           {"close": "Escape"},
		"the Windows or Command key":  {"attack": "MetaLeft"},
		"the menu key":                {"attack": "ContextMenu"},
		"F5, the browser's":           {"attack": "F5"},
		"F11":                         {"attack": "F11"},
		"F12":                         {"attack": "F12"},
		"an empty key":                {"attack": ""},
		"a key that isn't a word":     {"attack": "Key V"},
		"a key past 32 letters":       {"attack": strings.Repeat("K", 33)},
		"an action that isn't a word": {"at-tack": "KeyV"},
		"more than the most kept":     many,
	} {
		if err := svc.UpdateSettings(
			ctx,
			acc.ID,
			model.Settings{Keys: keys},
		); !errors.Is(
			err,
			kernel.ErrBadKeyBindings,
		) {
			t.Errorf("%s: %v, want ErrBadKeyBindings", name, err)
		}
	}
	for _, zoom := range []float64{-0.001, 1.001, -1, 2, math.NaN()} {
		if err := svc.UpdateSettings(ctx, acc.ID, model.Settings{Zoom: zoom}); !errors.Is(err, kernel.ErrBadZoom) {
			t.Errorf("zoom %v: %v, want ErrBadZoom", zoom, err)
		}
	}
	if got, _ := svc.Settings(ctx, acc.ID); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings %+v after refusals, want %+v kept", got, want)
	}
	exactly := map[string]string{}
	for i := range model.MaxKeyBindings {
		exactly[fmt.Sprintf("a%d", i)] = fmt.Sprintf("K%d", i)
	}
	if err := svc.UpdateSettings(ctx, acc.ID, model.Settings{Keys: exactly}); err != nil {
		t.Fatalf("the most kept: %v", err)
	}
	for _, zoom := range []float64{0, 1} {
		if err := svc.UpdateSettings(ctx, acc.ID, model.Settings{Zoom: zoom}); err != nil {
			t.Errorf("zoom %v, at an end: %v", zoom, err)
		}
	}
}

func TestUseCasesSurfaceTheirFailures(t *testing.T) {
	t.Run("Issue for an unknown account fails", func(t *testing.T) {
		svc := newModule(t, newFakeStore())
		if _, err := svc.Issue(
			context.Background(),
			kernel.NewAccountID(),
		); !errors.Is(
			err,
			kernel.ErrAccountNotFound,
		) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a store failure surfaces", func(t *testing.T) {
		store := newFakeStore()
		svc := newModule(t, store)
		store.failWrites = errors.New("db down")
		if _, err := svc.Register(
			context.Background(),
			application.Credentials{Username: "alice", Password: "correct horse"},
		); err == nil ||
			!strings.Contains(err.Error(), "db down") {
			t.Fatalf("err = %v", err)
		}
	})
}

// A burst of sign-ups past the hash slots answers busy once the wait runs out, instead of taking 64 MiB a hash.
func TestSignUpsPastTheHashSlotsAreBusy(t *testing.T) {
	svc := build(t, newFakeStore(), password.NewHasher(password.Default, 1, time.Millisecond), &pushes{})
	var wg sync.WaitGroup
	var ok, busy atomic.Int32
	for k := range 16 {
		wg.Go(func() {
			_, err := svc.Register(
				context.Background(),
				application.Credentials{Username: fmt.Sprintf("player_%d", k), Password: "correct horse"},
			)
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, kernel.ErrBusy):
				busy.Add(1)
			default:
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ok.Load() == 0 || busy.Load() == 0 {
		t.Fatalf("%d signed up, %d busy; want some of each with one slot", ok.Load(), busy.Load())
	}
}
