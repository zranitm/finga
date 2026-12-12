package world_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// fakeCharges is the item module's wallet as a join asks of it: the charges it holds by their keys.
type fakeCharges struct {
	held map[uuid.UUID]model.Wallet
	err  error

	mu    sync.Mutex
	asked []uuid.UUID
}

func (f *fakeCharges) Charged(
	_ context.Context,
	_ kernel.CharacterID,
	cause string,
	key uuid.UUID,
) (model.Wallet, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if cause != "reset" {
		return model.Wallet{}, false, fmt.Errorf("asked for %q, not a reset", cause)
	}
	f.asked = append(f.asked, key)
	w, ok := f.held[key]
	return w, ok, f.err
}

func (f *fakeCharges) Debit(context.Context, model.DebitCall) (model.Wallet, error) {
	return model.Wallet{}, errors.New("a join charges nothing")
}

func (f *fakeCharges) keys() []uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uuid.UUID(nil), f.asked...)
}

// A reset charged and never applied, as when the player left between the charge and its answer, is applied at the next join: the join asks for the charge of the next paid reset by its key, and a character holding it has every point back and the count moves on; with the free reset unused, or no charge held, nothing is asked or applied.
func TestAJoinAppliesAResetItsChargeWasMadeFor(t *testing.T) {
	account := kernel.NewAccountID()
	ayla := model.Character{
		ID:      kernel.NewCharacterID(),
		Account: account,
		Name:    "Ayla",
		Class:   kernel.Class("warrior"),
		Level:   3,
		HP:      100,
		MapID:   "willowmere",
		X:       17,
		Z:       20,
		Points:  model.Points{Spent: gamedata.Stats{STR: 8}, FreeResetUsed: true, PaidResets: 1},
	}
	join := func(t *testing.T, c model.Character, f *fakeCharges, saver *fakeSaver) (*worldtest.Sink, error) {
		t.Helper()
		chars := &fakeCharacters{chars: map[kernel.CharacterID]model.Character{c.ID: c}}
		w := worldtest.NewWorld(worldtest.LoadData(t), saver, worldtest.Options{Characters: chars, Wallet: f})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); _ = w.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done })
		s := &worldtest.Sink{}
		_, err := w.Join(context.Background(), account, c.ID, "c1", s)
		time.Sleep(worldtest.TickInterval)
		synctest.Wait()
		return s, err
	}
	next := model.ResetKey(ayla.ID, 2) // the second paid reset's
	t.Run("a held charge is applied and counted", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeCharges{held: map[uuid.UUID]model.Wallet{next: {Balance: 700, Delta: -300}}}
			saver := &fakeSaver{}
			s, err := join(t, ayla, f, saver)
			if err != nil {
				t.Fatal(err)
			}
			if got := f.keys(); len(got) != 1 || got[0] != next {
				t.Fatalf("asked for %v; want the next paid reset's key %v", got, next)
			}
			told := func() []model.WalletChanged {
				var out []model.WalletChanged
				for _, e := range s.All() {
					if w, ok := e.(model.WalletChanged); ok {
						out = append(out, w)
					}
				}
				return out
			}()
			if len(told) != 1 || told[0].Balance != 700 || told[0].Delta != -300 || told[0].Cause != "reset" {
				t.Fatalf("told %+v; want the charge's gold", told)
			}
			saver.mu.Lock()
			defer saver.mu.Unlock()
			want := model.Points{Unspent: 10, FreeResetUsed: true, PaidResets: 2}
			if len(saver.saved) == 0 || saver.saved[len(saver.saved)-1].Points != want {
				t.Fatalf("saved %+v; want the reset applied and counted, %+v", saver.saved, want)
			}
		})
	})
	t.Run("no charge held changes nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeCharges{}
			saver := &fakeSaver{}
			s, err := join(t, ayla, f, saver)
			if err != nil || len(f.keys()) != 1 {
				t.Fatalf("join: %v, asked %v", err, f.keys())
			}
			for _, e := range s.All() {
				if _, ok := e.(model.WalletChanged); ok {
					t.Fatal("a wallet change with no charge")
				}
			}
		})
	})
	t.Run("a character whose free reset is unused is never asked", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fresh := ayla
			fresh.Points = model.Points{Spent: gamedata.Stats{STR: 8}}
			f := &fakeCharges{}
			if _, err := join(t, fresh, f, &fakeSaver{}); err != nil || len(f.keys()) != 0 {
				t.Fatalf("join: %v, asked %v", err, f.keys())
			}
		})
	})
	t.Run("a join fails while the item module can't say", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			f := &fakeCharges{err: fmt.Errorf("%w: down", transient.ErrUnavailable)}
			if _, err := join(t, ayla, f, &fakeSaver{}); !errors.Is(err, transient.ErrUnavailable) {
				t.Fatalf("err = %v", err)
			}
		})
	})
}
