package character_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"

	application "finga/internal/application/character"
	model "finga/internal/model/character"
	repository "finga/internal/repository/character"
	"finga/internal/repository/dbtest"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/kernel"
)

// Concurrent creates for one account count one by one, so the cap holds under a race.
func TestConcurrentCreatesKeepTheCharacterCap(t *testing.T) {
	ctx := context.Background()
	data := gamedatatest.Shipped(t)
	store := repository.NewPostgres(dbtest.DB(t), nil)
	svc := application.NewCases(
		application.CasesDeps{Store: store, Content: data, Starter: granted{}, Logger: slog.New(slog.DiscardHandler)},
	)
	account := kernel.NewAccountID()
	const n = 6
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, errs[i] = svc.Create(ctx, account, application.CreateInput{Name: fmt.Sprintf("Hero%d", i)})
		})
	}
	wg.Wait()
	created, full := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, kernel.ErrCharacterSlotsFull):
			full++
		default:
			t.Fatalf("create %d: %v", i, err)
		}
	}
	list, err := store.List(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	if created != 3 || full != n-3 || len(list) != 3 {
		t.Fatalf("%d created, %d refused as full, %d stored; want 3, %d, 3", created, full, len(list), n-3)
	}
}

// granted is an item module that grants every starter set.
type granted struct{}

func (granted) GrantStarter(context.Context, kernel.AccountID, kernel.CharacterID) error {
	return nil
}
func (granted) Retryable(error) bool { return false }

// A checkpoint's explored place is stored in Postgres with the rest, replaced by a later one, read back byte for byte, kept per place, and refused with the whole checkpoint when it's bad; a checkpoint with none leaves the stored one.
func TestACheckpointStoresWhatACharacterUncoveredOfAPlace(t *testing.T) {
	ctx := context.Background()
	data := gamedatatest.Shipped(t)
	store := repository.NewPostgres(dbtest.DB(t), nil)
	svc := application.NewCases(
		application.CasesDeps{Store: store, Content: data, Starter: granted{}, Logger: slog.New(slog.DiscardHandler)},
	)
	c, err := svc.Create(ctx, kernel.NewAccountID(), application.CreateInput{Name: "Delver"})
	if err != nil {
		t.Fatal(err)
	}
	cp := func(e *model.Explored) model.Checkpoint {
		return model.Checkpoint{ID: c.ID, Class: c.Class, MapID: c.MapID, Level: 1, Explored: e}
	}
	if _, found, err := svc.Explored(ctx, c.ID, "greyfang_cave"); err != nil || found {
		t.Fatalf("before any: %v, %v", found, err)
	}
	first := &model.Explored{Place: "greyfang_cave", Cells: []byte{1, 0, 0xff, 7}, Count: 11}
	for _, e := range []*model.Explored{first, nil, {Place: "sunken_shrine", Cells: []byte{0}, Count: 0}} {
		if err := svc.SaveCheckpoint(ctx, cp(e)); err != nil {
			t.Fatal(err)
		}
	}
	got, found, err := svc.Explored(ctx, c.ID, "greyfang_cave")
	if err != nil || !found || got.Place != first.Place || !bytes.Equal(got.Cells, first.Cells) || got.Count != 11 {
		t.Fatalf("read back %+v (found %v, %v); want %+v", got, found, err, first)
	}
	later := &model.Explored{Place: "greyfang_cave", Cells: []byte{1, 0xff, 0xff, 0xff, 1}, Count: 20}
	if err := svc.SaveCheckpoint(ctx, cp(later)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.Explored(ctx, c.ID, "greyfang_cave"); !bytes.Equal(got.Cells, later.Cells) || got.Count != 20 {
		t.Fatalf("after the later checkpoint %+v; want it replaced", got)
	}
	if _, found, _ := svc.Explored(ctx, c.ID, "sunken_shrine"); !found {
		t.Fatal("another place's row is gone")
	}
	if err := svc.SaveCheckpoint(
		ctx,
		cp(&model.Explored{Place: "greyfang_cave", Count: 1}),
	); !errors.Is(
		err,
		kernel.ErrBadExplored,
	) {
		t.Fatalf("a bad one: %v", err)
	}
}
