// Package character is the character module's facade: characters, their progression and their saves; its types and kernel errors are the module's contract.
package character

import (
	"context"
	"errors"
	"log/slog"

	adapter "finga/internal/adapter/character"
	model "finga/internal/model/character"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/facade"
)

// Module is the character module; every call to it goes through these methods.
type Module struct {
	calls *facade.Calls
	svc   useCases
}

// useCases is the module's use cases, as the facade calls them.
type useCases interface {
	Create(ctx context.Context, account kernel.AccountID, in CreateInput) (model.Character, error)
	List(ctx context.Context, account kernel.AccountID) ([]model.Character, error)
	Load(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (model.Character, error)
	Find(ctx context.Context, ids []kernel.CharacterID) ([]model.Character, error)
	Quests(ctx context.Context, id kernel.CharacterID) ([]model.Quest, error)
	Skills(ctx context.Context, id kernel.CharacterID) ([]model.SkillPoints, error)
	Timers(ctx context.Context, id kernel.CharacterID) ([]model.SkillTimer, error)
	Waypoints(ctx context.Context, id kernel.CharacterID) ([]model.Waypoint, error)
	Explored(ctx context.Context, id kernel.CharacterID, place string) (model.Explored, bool, error)
	Own(c model.Character) gamedata.Stats
	Derived(c model.Character) (progression.Derived, error)
	SaveCheckpoint(ctx context.Context, cp model.Checkpoint) error
	SaveLevelUp(ctx context.Context, lu model.LevelUp) error
	FindWaypoints(ctx context.Context, id kernel.CharacterID, found []model.Waypoint) error
	SetSkillBar(ctx context.Context, id kernel.CharacterID, account kernel.AccountID, bar []string) error
}

// Items is the item module in the same process, as character creation calls it.
type Items = adapter.Items

// Deps are what the module is built from; Item grants a new character its starter items.
type Deps struct {
	Calls  *facade.Calls  // traces, counts and times its facade calls
	Logger *slog.Logger   // its lines, tagged with the module
	Data   *gamedata.Data // classes, stat rules, the start town and skills
	Item   Items
	Store  Store // its persistence, which the wiring builds on the process's database
}

// New builds the module.
func New(d Deps) (*Module, error) {
	if d.Item == nil {
		return nil, errors.New("character: give Item")
	}
	svc := newCases(casesDeps{Store: d.Store, Content: d.Data, Starter: adapter.NewStarter(d.Item), Logger: d.Logger})
	return &Module{calls: d.Calls, svc: svc}, nil
}

// Create makes a level 1 character of the account and grants its starter items.
func (m *Module) Create(ctx context.Context, account kernel.AccountID, name string) (_ Character, err error) {
	ctx, call := m.calls.Start(ctx, "Create")
	defer call.End(&err)
	c, err := m.svc.Create(ctx, account, CreateInput{Name: name})
	if err != nil {
		return Character{}, err
	}
	return m.characterOf(c), nil
}

// List is the account's characters, oldest first.
func (m *Module) List(ctx context.Context, account kernel.AccountID) (_ []Character, err error) {
	ctx, call := m.calls.Start(ctx, "List")
	defer call.End(&err)
	cs, err := m.svc.List(ctx, account)
	if err != nil {
		return nil, err
	}
	out := make([]Character, 0, len(cs))
	for _, c := range cs {
		out = append(out, m.characterOf(c))
	}
	return out, nil
}

// Owned is one of the account's characters alone; another account's is ErrCharacterNotFound, as none is.
// It is the one ownership check: Load, the skill bar and the arena's builds all read the character by account.
func (m *Module) Owned(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (_ Character, err error) {
	ctx, call := m.calls.Start(ctx, "Owned")
	defer call.End(&err)
	c, err := m.svc.Load(ctx, id, account)
	if err != nil {
		return Character{}, err
	}
	return m.characterOf(c), nil
}

// Load is one of the account's characters, with its quests, skills and skill timers; a class the game data doesn't have is refused.
func (m *Module) Load(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (_ Loaded, err error) {
	ctx, call := m.calls.Start(ctx, "Load")
	defer call.End(&err)
	c, err := m.svc.Load(ctx, id, account)
	if err != nil {
		return Loaded{}, err
	}
	if _, err := m.svc.Derived(c); err != nil {
		return Loaded{}, err
	}
	qs, err := m.svc.Quests(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	sks, err := m.svc.Skills(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	ts, err := m.svc.Timers(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	ws, err := m.svc.Waypoints(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	out := Loaded{
		Character: m.characterOf(c),
		Quests:    make([]Quest, 0, len(qs)),
		Skills:    make([]SkillPoints, 0, len(sks)),
		Timers:    make([]SkillTimer, 0, len(ts)),
		Waypoints: make([]Waypoint, 0, len(ws)),
	}
	for _, w := range ws {
		out.Waypoints = append(out.Waypoints, Waypoint(w))
	}
	for _, q := range qs {
		out.Quests = append(out.Quests, questOf(q))
	}
	for _, sk := range sks {
		out.Skills = append(out.Skills, SkillPoints(sk))
	}
	for _, t := range ts {
		out.Timers = append(out.Timers, timerOf(t))
	}
	return out, nil
}

// Find is the characters with ids, of any account; one that doesn't exist isn't there.
func (m *Module) Find(ctx context.Context, ids []kernel.CharacterID) (_ []Character, err error) {
	ctx, call := m.calls.Start(ctx, "Find")
	defer call.End(&err)
	cs, err := m.svc.Find(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Character, 0, len(cs))
	for _, c := range cs {
		out = append(out, m.characterOf(c))
	}
	return out, nil
}

// Skills is a character's skills with points and their traits, of any account.
func (m *Module) Skills(ctx context.Context, id kernel.CharacterID) (_ []SkillPoints, err error) {
	ctx, call := m.calls.Start(ctx, "Skills")
	defer call.End(&err)
	sks, err := m.svc.Skills(ctx, id)
	out := make([]SkillPoints, 0, len(sks))
	for _, sk := range sks {
		out = append(out, SkillPoints(sk))
	}
	return out, err
}

// SaveCheckpoint saves position, HP, energy and the whole progression.
func (m *Module) SaveCheckpoint(ctx context.Context, cp Checkpoint) (err error) {
	ctx, call := m.calls.Start(ctx, "SaveCheckpoint")
	defer call.End(&err)
	return m.svc.SaveCheckpoint(ctx, cp.model())
}

// Explored is what the character has uncovered of a place below, false when it has uncovered nothing there yet.
func (m *Module) Explored(
	ctx context.Context,
	id kernel.CharacterID,
	place string,
) (_ Explored, found bool, err error) {
	ctx, call := m.calls.Start(ctx, "Explored")
	defer call.End(&err)
	e, found, err := m.svc.Explored(ctx, id, place)
	return Explored(e), found, err
}

// FindWaypoints adds waypoints to the character's found ones: those it has not found, with when; none it has is changed or taken away.
func (m *Module) FindWaypoints(ctx context.Context, id kernel.CharacterID, found []Waypoint) (err error) {
	ctx, call := m.calls.Start(ctx, "FindWaypoints")
	defer call.End(&err)
	in := make([]model.Waypoint, len(found))
	for i, w := range found {
		in[i] = model.Waypoint(w)
	}
	return m.svc.FindWaypoints(ctx, id, in)
}

// SaveLevelUp saves a level-up right away.
func (m *Module) SaveLevelUp(ctx context.Context, lu LevelUp) (err error) {
	ctx, call := m.calls.Start(ctx, "SaveLevelUp")
	defer call.End(&err)
	return m.svc.SaveLevelUp(ctx, model.LevelUp(lu))
}

// SetSkillBar stores which skill sits on each key, for one of the account's characters.
func (m *Module) SetSkillBar(
	ctx context.Context,
	id kernel.CharacterID,
	account kernel.AccountID,
	bar []string,
) (err error) {
	ctx, call := m.calls.Start(ctx, "SetSkillBar")
	defer call.End(&err)
	return m.svc.SetSkillBar(ctx, id, account, bar)
}

// characterOf adds the own stats and the maximums, left 0 when the class is unknown (Load refuses that case).
func (m *Module) characterOf(c model.Character) Character {
	d, _ := m.svc.Derived(c)
	return Character{
		ID:                 c.ID,
		AccountID:          c.AccountID,
		Name:               c.Name,
		Class:              c.Class,
		Level:              c.Level,
		Exp:                c.Exp,
		Points:             c.Points,
		UnspentPoints:      c.UnspentPoints,
		FreeResetUsed:      c.FreeResetUsed,
		PaidResets:         c.PaidResets,
		OwnStats:           m.svc.Own(c),
		UnspentSkillPoints: c.UnspentSkillPoints,
		HP:                 c.HP,
		MaxHP:              d.MaxHP,
		Energy:             c.Energy,
		MapID:              c.MapID,
		X:                  c.X,
		Y:                  c.Y,
		Z:                  c.Z,
		Yaw:                c.Yaw,
		UpdatedAt:          c.UpdatedAt,
		SkillBar:           c.SkillBar,
	}
}
