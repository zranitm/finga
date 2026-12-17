package character

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"

	model "finga/internal/model/character"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/facade"
	"finga/pkg/panics"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"
)

var (
	owner = kernel.NewAccountID()
	ayla  = model.Character{
		ID:            kernel.NewCharacterID(),
		AccountID:     owner,
		Name:          "Ayla",
		Class:         "warrior",
		Level:         3,
		Exp:           40,
		Points:        gamedata.Stats{STR: 6, VIT: 3},
		UnspentPoints: 1,
		FreeResetUsed: true,
		HP:            150,
		Energy:        6,
		MapID:         "forest",
		X:             412.5,
		Y:             608,
		UpdatedAt: time.Date(
			2026,
			11,
			13,
			9,
			0,
			0,
			0,
			time.UTC,
		),
		UnspentSkillPoints: 4,
		SkillBar:           []string{"strike", "", "", "", "", "", "", ""},
	}
	own = gamedata.Stats{STR: 18, DEX: 5, INT: 4, AGI: 5, VIT: 13}
	end = time.Date(2026, 11, 13, 10, 0, 30, 0, time.UTC)
)

// fakeCases records what the facade passed in and answers err when set; derivedErr fails Derived alone.
type fakeCases struct {
	in         any
	read       []string // what Load read, in order
	derivedErr error
	err        error
}

func (f *fakeCases) Create(_ context.Context, account kernel.AccountID, in CreateInput) (model.Character, error) {
	f.in = []any{account, in}
	return ayla, f.err
}

func (f *fakeCases) List(_ context.Context, account kernel.AccountID) ([]model.Character, error) {
	f.in = account
	return []model.Character{ayla}, f.err
}

func (f *fakeCases) Load(_ context.Context, id kernel.CharacterID, account kernel.AccountID) (model.Character, error) {
	f.in, f.read = []any{id, account}, append(f.read, "character")
	return ayla, f.err
}

func (f *fakeCases) Find(_ context.Context, ids []kernel.CharacterID) ([]model.Character, error) {
	f.in = ids
	return []model.Character{ayla}, f.err
}

func (f *fakeCases) Quests(_ context.Context, _ kernel.CharacterID) ([]model.Quest, error) {
	f.read = append(f.read, "quests")
	return []model.Quest{
		{ID: "slime_cleanup", Status: model.QuestActive, Progress: []int{7}},
		{ID: "sticky_samples", Status: model.QuestFinished, TimesFinished: 2},
	}, nil
}

func (f *fakeCases) Skills(_ context.Context, _ kernel.CharacterID) ([]model.SkillPoints, error) {
	f.read = append(f.read, "skills")
	return []model.SkillPoints{{ID: "strike", Points: 25, Trait: "concussion"}}, nil
}

func (f *fakeCases) Timers(_ context.Context, _ kernel.CharacterID) ([]model.SkillTimer, error) {
	f.read = append(f.read, "timers")
	return []model.SkillTimer{
		{Skill: "iron_body", Kind: model.BuffTimer, Until: end, Points: 3, Trait: "iron_wall"},
	}, nil
}

func (f *fakeCases) Waypoints(_ context.Context, _ kernel.CharacterID) ([]model.Waypoint, error) {
	f.read = append(f.read, "waypoints")
	return []model.Waypoint{{ID: "town", FoundAt: end}}, nil
}

func (f *fakeCases) Explored(_ context.Context, _ kernel.CharacterID, place string) (model.Explored, bool, error) {
	f.read = append(f.read, "explored")
	return model.Explored{Place: place, Cells: []byte{1, 2}, Count: 2}, true, nil
}

func (f *fakeCases) Own(model.Character) gamedata.Stats { return own }

func (f *fakeCases) Derived(model.Character) (progression.Derived, error) {
	if f.derivedErr != nil {
		return progression.Derived{}, f.derivedErr
	}
	return progression.Derived{MaxHP: 250}, nil
}

func (f *fakeCases) SaveCheckpoint(_ context.Context, cp model.Checkpoint) error {
	f.in = cp
	return f.err
}

func (f *fakeCases) SaveLevelUp(_ context.Context, lu model.LevelUp) error {
	f.in = lu
	return f.err
}

func (f *fakeCases) FindWaypoints(_ context.Context, id kernel.CharacterID, found []model.Waypoint) error {
	f.in = []any{id, found}
	return f.err
}

func (f *fakeCases) SetSkillBar(
	_ context.Context,
	id kernel.CharacterID,
	account kernel.AccountID,
	bar []string,
) error {
	f.in = []any{id, account, bar}
	return f.err
}

func newModule(t *testing.T, svc useCases) *Module {
	t.Helper()
	calls, err := facade.New(
		facade.Options{
			Rules:    facade.Rules{Internal: kernel.ErrInternal},
			Module:   "character",
			Traces:   noop.NewTracerProvider(),
			Registry: prometheus.NewRegistry(),
			Panics:   panics.NewRecorder(slog.New(slog.DiscardHandler), nil),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return &Module{calls: calls, svc: svc}
}

// wantAyla is ayla as callers see her, with her own stats and maximums.
var wantAyla = Character{
	ID:                 ayla.ID,
	AccountID:          owner,
	Name:               "Ayla",
	Class:              "warrior",
	Level:              3,
	Exp:                40,
	Points:             gamedata.Stats{STR: 6, VIT: 3},
	UnspentPoints:      1,
	FreeResetUsed:      true,
	OwnStats:           own,
	UnspentSkillPoints: 4,
	HP:                 150,
	MaxHP:              250,
	Energy:             6,
	MapID:              "forest",
	X:                  412.5,
	Y:                  608,
	UpdatedAt:          ayla.UpdatedAt,
	SkillBar:           ayla.SkillBar,
}

func TestEachCallConvertsToAndFromTheModel(t *testing.T) {
	ctx := t.Context()
	t.Run("Create", func(t *testing.T) {
		f := &fakeCases{}
		c, err := newModule(t, f).Create(ctx, owner, "Ayla")
		if err != nil || !reflect.DeepEqual(c, wantAyla) ||
			!reflect.DeepEqual(f.in, []any{owner, CreateInput{Name: "Ayla"}}) {
			t.Fatalf("got %+v from %+v, err %v", c, f.in, err)
		}
	})
	t.Run("List", func(t *testing.T) {
		f := &fakeCases{}
		cs, err := newModule(t, f).List(ctx, owner)
		if err != nil || len(cs) != 1 || !reflect.DeepEqual(cs[0], wantAyla) || f.in != owner {
			t.Fatalf("got %+v, err %v", cs, err)
		}
	})
	t.Run("Load reads the character, then its quests, skills, timers and found waypoints", func(t *testing.T) {
		f := &fakeCases{}
		l, err := newModule(t, f).Load(ctx, ayla.ID, owner)
		want := Loaded{
			Character: wantAyla,
			Quests: []Quest{
				{ID: "slime_cleanup", Status: QuestActive, Progress: []int{7}},
				{ID: "sticky_samples", Status: QuestFinished, TimesFinished: 2},
			},
			Skills:    []SkillPoints{{ID: "strike", Points: 25, Trait: "concussion"}},
			Timers:    []SkillTimer{{Skill: "iron_body", Kind: BuffTimer, Until: end, Points: 3, Trait: "iron_wall"}},
			Waypoints: []Waypoint{{ID: "town", FoundAt: end}},
		}
		if err != nil || !reflect.DeepEqual(l, want) || !reflect.DeepEqual(f.in, []any{ayla.ID, owner}) ||
			!slices.Equal(f.read, []string{"character", "quests", "skills", "timers", "waypoints"}) {
			t.Fatalf("got %+v after reading %v, err %v", l, f.read, err)
		}
	})
	t.Run("Owned reads the character alone, and what the use cases refuse it refuses", func(t *testing.T) {
		f := &fakeCases{}
		c, err := newModule(t, f).Owned(ctx, ayla.ID, owner)
		if err != nil || !reflect.DeepEqual(c, wantAyla) || !reflect.DeepEqual(f.in, []any{ayla.ID, owner}) ||
			!slices.Equal(f.read, []string{"character"}) {
			t.Fatalf("got %+v after reading %v, err %v", c, f.read, err)
		}
		f = &fakeCases{err: kernel.ErrCharacterNotFound}
		if _, err := newModule(
			t,
			f,
		).Owned(ctx, ayla.ID, kernel.NewAccountID()); !errors.Is(
			err,
			kernel.ErrCharacterNotFound,
		) {
			t.Fatalf("another account's: %v, want ErrCharacterNotFound", err)
		}
	})
	t.Run("SaveCheckpoint passes an unknown status or kind on, for the module to refuse", func(t *testing.T) {
		f := &fakeCases{}
		cp := Checkpoint{
			ID:            ayla.ID,
			Class:         "thief",
			MapID:         "cave",
			X:             10,
			Y:             20,
			HP:            5,
			Energy:        6,
			Level:         5,
			Exp:           7,
			Points:        gamedata.Stats{STR: 9},
			UnspentPoints: 1,
			FreeResetUsed: true,
			Quests: []Quest{
				{ID: "slime_cleanup", Status: QuestActive, Progress: []int{3, 0}, TimesFinished: 1},
				{ID: "odd"},
			},
			UnspentSkillPoints: 3,
			Skills:             []SkillPoints{{ID: "spark", Points: 25, Trait: "static"}},
			Timers: []SkillTimer{
				{Skill: "haste", Kind: CooldownTimer, Until: end},
				{Skill: "haste", Kind: BuffTimer, Until: end, Points: 2, Trait: "blur"},
				{Skill: "odd", Until: end},
			},
		}
		if err := newModule(t, f).SaveCheckpoint(ctx, cp); err != nil {
			t.Fatal(err)
		}
		want := model.Checkpoint{
			ID:            ayla.ID,
			Class:         "thief",
			MapID:         "cave",
			X:             10,
			Y:             20,
			HP:            5,
			Energy:        6,
			Level:         5,
			Exp:           7,
			Points:        gamedata.Stats{STR: 9},
			UnspentPoints: 1,
			FreeResetUsed: true,
			Quests: []model.Quest{
				{ID: "slime_cleanup", Status: model.QuestActive, Progress: []int{3, 0}, TimesFinished: 1},
				{ID: "odd"},
			},
			UnspentSkillPoints: 3,
			Skills:             []model.SkillPoints{{ID: "spark", Points: 25, Trait: "static"}},
			Timers: []model.SkillTimer{
				{Skill: "haste", Kind: model.CooldownTimer, Until: end},
				{Skill: "haste", Kind: model.BuffTimer, Until: end, Points: 2, Trait: "blur"},
				{Skill: "odd", Until: end},
			},
		}
		if !reflect.DeepEqual(f.in, want) {
			t.Fatalf("got %+v", f.in)
		}
	})
	t.Run("SaveLevelUp", func(t *testing.T) {
		f := &fakeCases{}
		if err := newModule(
			t,
			f,
		).SaveLevelUp(ctx, LevelUp{ID: ayla.ID, Level: 4, Exp: 3, Points: gamedata.Stats{STR: 9, VIT: 6}, HP: 280}); err != nil {
			t.Fatal(err)
		}
		if f.in != (model.LevelUp{ID: ayla.ID, Level: 4, Exp: 3, Points: gamedata.Stats{STR: 9, VIT: 6}, HP: 280}) {
			t.Fatalf("got %+v", f.in)
		}
	})
	t.Run("FindWaypoints", func(t *testing.T) {
		f := &fakeCases{}
		if err := newModule(
			t,
			f,
		).FindWaypoints(ctx, ayla.ID, []Waypoint{{ID: "town", FoundAt: end}, {ID: "cave", FoundAt: end}}); err != nil {
			t.Fatal(err)
		}
		if want := []any{
			ayla.ID,
			[]model.Waypoint{{ID: "town", FoundAt: end}, {ID: "cave", FoundAt: end}},
		}; !reflect.DeepEqual(
			f.in,
			want,
		) {
			t.Fatalf("got %+v, want %+v", f.in, want)
		}
	})
	t.Run("SetSkillBar", func(t *testing.T) {
		f := &fakeCases{}
		bar := []string{"", "throw", "", "", "", "strike", "", "spark"}
		if err := newModule(
			t,
			f,
		).SetSkillBar(ctx, ayla.ID, owner, bar); err != nil ||
			!reflect.DeepEqual(f.in, []any{ayla.ID, owner, bar}) {
			t.Fatalf("got %+v, err %v", f.in, err)
		}
	})
}

// A class the game data lost is refused at Load, before any quest is read; in a list it only leaves the maximums 0.
func TestAClassTheGameDataLacks(t *testing.T) {
	f := &fakeCases{derivedErr: kernel.ErrClassUnavailable}
	m := newModule(t, f)
	if _, err := m.Load(
		t.Context(),
		ayla.ID,
		owner,
	); !errors.Is(err, kernel.ErrClassUnavailable) ||
		!slices.Equal(f.read, []string{"character"}) {
		t.Fatalf("got %v after reading %v", err, f.read)
	}
	cs, err := m.List(t.Context(), owner)
	if err != nil || len(cs) != 1 || cs[0].MaxHP != 0 || cs[0].OwnStats != own {
		t.Fatalf("got %+v, err %v", cs, err)
	}
}
