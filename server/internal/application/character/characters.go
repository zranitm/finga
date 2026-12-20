package character

import (
	"context"
	"regexp"
	"time"

	"github.com/cenkalti/backoff/v5"

	model "finga/internal/model/character"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/retry"
)

// A starter grant retries from 50 ms, doubling up to a second, for 5 s; the world grants missed items on join.
const (
	starterTimeout    = 5 * time.Second
	starterBackoff    = 50 * time.Millisecond
	maxStarterBackoff = time.Second
)

const (
	nameMin       = 3
	nameMax       = 12
	maxCharacters = 3
)

var nameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

// Create makes a level 1 character with starter items; a failed grant still succeeds, as a retry would meet name_taken.
func (m *Module) Create(ctx context.Context, account kernel.AccountID, name string) (Character, error) {
	if len(name) < nameMin || len(name) > nameMax || !nameRe.MatchString(name) {
		return Character{}, kernel.ErrBadCharacterName
	}
	class := m.content.StartClass()
	town := m.content.StartTown()
	derived := progression.DeriveStats(m.content.StatRules(), class.ID, 1, class.BaseStats, progression.ItemStats{})
	c := model.Character{
		ID:        kernel.NewCharacterID(),
		AccountID: account,
		Name:      name,
		Class:     class.ID,
		Level:     1,
		Exp:       0,
		HP:        derived.MaxHP,
		MapID:     town.ID,
		X:         town.PlayerSpawn.X,
		Z:         town.PlayerSpawn.Z,
		Yaw:       float32(town.SpawnYaw),
		SkillBar:  make([]string, model.SkillBarKeys),
	}
	var stored model.Character
	err := m.store.InTx(ctx, func(uow UnitOfWork) error {
		n, err := uow.Characters().CountLocked(ctx, account)
		if err != nil {
			return err
		}
		if n >= maxCharacters {
			return kernel.ErrCharacterSlotsFull
		}
		stored, err = uow.Characters().Insert(ctx, c)
		return err
	})
	if err != nil {
		return Character{}, err
	}
	m.grantStarter(ctx, stored)
	return m.characterOf(stored), nil
}

// grantStarter retries until starterTimeout; keyed by character ID, a retry never grants twice.
func (m *Module) grantStarter(ctx context.Context, c model.Character) {
	ctx, cancel := context.WithTimeout(ctx, starterTimeout)
	defer cancel()
	var last error
	_, err := backoff.Retry(
		ctx,
		func() (struct{}, error) {
			last = m.starter.GrantStarter(ctx, c.AccountID, c.ID)
			if last != nil && !m.starter.Retryable(last) {
				return struct{}{}, backoff.Permanent(last)
			}
			return struct{}{}, last
		},
		backoff.WithBackOff(
			retry.Backoff(starterBackoff, maxStarterBackoff),
		),
		backoff.WithMaxElapsedTime(0),
	)
	switch {
	case err == nil:
	case ctx.Err() != nil:
		m.log.WarnContext(
			ctx,
			"starter items not granted yet; the next join grants them",
			"character_id",
			c.ID,
			"err",
			last,
		)
	default:
		m.log.ErrorContext(ctx, "starter items refused", "character_id", c.ID, "class", c.Class, "err", err)
	}
}

// SaveCheckpoint persists position, HP, energy, the whole progression, every quest, every skill, every skill timer and every waypoint found, in one transaction.
func (m *Module) SaveCheckpoint(ctx context.Context, cp Checkpoint) error {
	if _, ok := m.content.Class(cp.Class); !ok {
		return kernel.ErrClassUnavailable
	}
	seen := make(map[string]bool, len(cp.Quests))
	for _, q := range cp.Quests {
		if !q.Valid() || seen[q.ID] {
			return kernel.ErrBadQuest
		}
		seen[q.ID] = true
	}
	learned := make(map[string]bool, len(cp.Skills))
	for _, sk := range cp.Skills {
		if sk.ID == "" || sk.Points < 1 || learned[sk.ID] {
			return kernel.ErrBadSkill
		}
		learned[sk.ID] = true
	}
	if cp.UnspentSkillPoints < 0 {
		return kernel.ErrBadSkill
	}
	timed := make(map[SkillTimer]bool, len(cp.Timers))
	for _, t := range cp.Timers {
		key := SkillTimer{Skill: t.Skill, Kind: t.Kind}
		if !t.Valid() || timed[key] {
			return kernel.ErrBadSkillTimer
		}
		timed[key] = true
	}
	if e := cp.Explored; e != nil &&
		(e.Place == "" || e.Count < 0 || len(e.Cells) == 0 || len(e.Cells) > model.MaxExploredBytes) {
		return kernel.ErrBadExplored
	}
	found := make(map[string]bool, len(cp.Waypoints))
	for _, w := range cp.Waypoints {
		if w.ID == "" || found[w.ID] {
			return kernel.ErrBadWaypoint
		}
		found[w.ID] = true
	}
	if !cp.Fits() {
		return kernel.ErrBadCheckpoint
	}
	return m.store.InTx(ctx, func(uow UnitOfWork) error {
		return uow.Characters().SaveCheckpoint(ctx, cp)
	})
}

// FindWaypoints adds the waypoints the character has not found, each by a known id once, in one transaction.
func (m *Module) FindWaypoints(ctx context.Context, id kernel.CharacterID, found []Waypoint) error {
	seen := make(map[string]bool, len(found))
	for _, w := range found {
		if w.ID == "" || seen[w.ID] {
			return kernel.ErrBadWaypoint
		}
		seen[w.ID] = true
	}
	return m.store.Saves().SaveWaypoints(ctx, id, found)
}

// SetSkillBar stores which skill sits on each key; each is empty or an active skill in the game data, whether or not the character has learned it, as the world refuses those it hasn't, and none a follow-up of the character's class, which rides on its root's key as the client keeps it.
func (m *Module) SetSkillBar(ctx context.Context, id kernel.CharacterID, account kernel.AccountID, bar []string) error {
	if len(bar) != model.SkillBarKeys {
		return kernel.ErrBadSkillBar
	}
	for _, skill := range bar {
		if sk, ok := m.content.Skill(skill); skill != "" && (!ok || sk.Kind != gamedata.Active) {
			return kernel.ErrBadSkillBar
		}
	}
	c, err := m.store.Load(ctx, id, account)
	if err != nil {
		return err
	}
	class, _ := m.content.Class(c.Class)
	for _, skill := range bar {
		if skill != "" && !class.Keyable(skill) {
			return kernel.ErrBadSkillBar
		}
	}
	return m.store.Saves().SetSkillBar(ctx, id, account, bar)
}

// own is a character's own stats: the starting stats everyone shares, plus the points they spent.
func (m *Module) own(c model.Character) gamedata.Stats {
	return progression.AddStats(m.content.StartClass().BaseStats, c.Points)
}

// derived computes a character's derived stats with no equipment; a class the game data doesn't have is ErrClassUnavailable.
func (m *Module) derived(c model.Character) (progression.Derived, error) {
	if _, ok := m.content.Class(c.Class); !ok {
		return progression.Derived{}, kernel.ErrClassUnavailable
	}
	return progression.DeriveStats(m.content.StatRules(), c.Class, c.Level, m.own(c), progression.ItemStats{}), nil
}
