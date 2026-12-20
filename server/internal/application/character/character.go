// Package character is the character module: characters, their progression and their saves; its types and kernel errors are the module's contract.
package character

import (
	"context"
	"errors"
	"log/slog"

	model "finga/internal/model/character"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// Module is the character module; every call to it goes through these methods.
type Module struct {
	store   Store
	content Content
	starter StarterItems // grants a new character its starter items after it commits
	log     *slog.Logger
}

// Ports are the other modules as the character module calls them.
type Ports struct {
	Starter StarterItems // grants a new character its starter items
}

// New builds the module from the game data (classes, stat rules, the start town and skills).
func New(log *slog.Logger, data *gamedata.Data, store Store, ports Ports) (*Module, error) {
	if ports.Starter == nil {
		return nil, errors.New("character: give Starter")
	}
	return &Module{store: store, content: data, starter: ports.Starter, log: log}, nil
}

// List is the account's characters, oldest first.
func (m *Module) List(ctx context.Context, account kernel.AccountID) ([]Character, error) {
	cs, err := m.store.List(ctx, account)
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
func (m *Module) Owned(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (Character, error) {
	c, err := m.store.Load(ctx, id, account)
	if err != nil {
		return Character{}, err
	}
	return m.characterOf(c), nil
}

// Load is one of the account's characters, with its quests, skills and skill timers; a class the game data doesn't have is refused.
func (m *Module) Load(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (Loaded, error) {
	c, err := m.store.Load(ctx, id, account)
	if err != nil {
		return Loaded{}, err
	}
	if _, err := m.derived(c); err != nil {
		return Loaded{}, err
	}
	qs, err := m.store.Quests(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	sks, err := m.store.Skills(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	ts, err := m.store.Timers(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	ws, err := m.store.Waypoints(ctx, id)
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{Character: m.characterOf(c), Quests: qs, Skills: sks, Timers: ts, Waypoints: ws}, nil
}

// Find is the characters with ids, of any account; one that doesn't exist isn't there.
func (m *Module) Find(ctx context.Context, ids []kernel.CharacterID) ([]Character, error) {
	cs, err := m.store.Find(ctx, ids)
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
func (m *Module) Skills(ctx context.Context, id kernel.CharacterID) ([]SkillPoints, error) {
	return m.store.Skills(ctx, id)
}

// Explored is what the character has uncovered of a place below, false when it has uncovered nothing there yet; the world reads it as the character enters the place, while it is the only writer.
func (m *Module) Explored(ctx context.Context, id kernel.CharacterID, place string) (Explored, bool, error) {
	return m.store.Explored(ctx, id, place)
}

// characterOf adds the own stats and the maximums, left 0 when the class is unknown (Load refuses that case).
func (m *Module) characterOf(c model.Character) Character {
	d, _ := m.derived(c)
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
		OwnStats:           m.own(c),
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
