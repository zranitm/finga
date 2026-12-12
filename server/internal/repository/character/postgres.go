// Package character is the character module's Postgres store.
package character

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/character"
	model "finga/internal/model/character"
	"finga/internal/repository/character/internal/db"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/dbx"
)

// Postgres is the module's store.
type Postgres struct {
	pool *pgxpool.Pool
	q    *db.Queries
	obs  dbx.Observer // hears each transaction; nil hears none
}

// NewPostgres builds the store over a pool, telling obs about each transaction.
func NewPostgres(pool *pgxpool.Pool, obs dbx.Observer) *Postgres {
	return &Postgres{pool: pool, q: db.New(pool), obs: obs}
}

// InTx runs fn in one transaction; fn may run more than once, so it must have no outside effects.
func (p *Postgres) InTx(ctx context.Context, fn func(uow application.UnitOfWork) error) error {
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		return fn(unitOfWork{q: db.New(tx), now: dbx.Now()})
	}, dbx.Observed(p.obs))
	return failures.Classify(err)
}

// List is the account's characters, oldest first.
func (p *Postgres) List(ctx context.Context, account kernel.AccountID) ([]model.Character, error) {
	rows, err := p.q.ListCharactersByAccount(ctx, uuid.UUID(account))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Character, 0, len(rows))
	for _, row := range rows {
		out = append(out, toCharacter(row))
	}
	return out, nil
}

// Load is one character, only if the account owns it; otherwise ErrNotFound.
func (p *Postgres) Load(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (model.Character, error) {
	row, err := p.q.GetOwnedCharacter(ctx, db.GetOwnedCharacterParams{ID: uuid.UUID(id), AccountID: uuid.UUID(account)})
	if err != nil {
		return model.Character{}, failures.Classify(err)
	}
	return toCharacter(row), nil
}

// Find is the characters with ids, of any account; one that doesn't exist isn't there.
func (p *Postgres) Find(ctx context.Context, ids []kernel.CharacterID) ([]model.Character, error) {
	keys := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, uuid.UUID(id))
	}
	rows, err := p.q.ListCharactersByID(ctx, keys)
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Character, 0, len(rows))
	for _, r := range rows {
		out = append(out, toCharacter(r))
	}
	return out, nil
}

// Quests is the character's quests, by ID.
func (p *Postgres) Quests(ctx context.Context, id kernel.CharacterID) ([]model.Quest, error) {
	rows, err := p.q.ListQuests(ctx, uuid.UUID(id))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Quest, 0, len(rows))
	for _, q := range rows {
		progress := make([]int, len(q.Progress))
		for k, n := range q.Progress {
			progress[k] = int(n)
		}
		out = append(
			out,
			model.Quest{
				ID:            q.QuestID,
				Status:        model.QuestStatus(q.Status),
				Progress:      progress,
				TimesFinished: int(q.TimesFinished),
			},
		)
	}
	return out, nil
}

// Skills is the character's skills with points, by ID.
func (p *Postgres) Skills(ctx context.Context, id kernel.CharacterID) ([]model.SkillPoints, error) {
	rows, err := p.q.ListSkills(ctx, uuid.UUID(id))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.SkillPoints, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.SkillPoints{ID: r.SkillID, Points: int(r.Points), Trait: r.Trait})
	}
	return out, nil
}

// Timers is the character's skill timers, by skill and kind.
func (p *Postgres) Timers(ctx context.Context, id kernel.CharacterID) ([]model.SkillTimer, error) {
	rows, err := p.q.ListSkillTimers(ctx, uuid.UUID(id))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.SkillTimer, 0, len(rows))
	for _, r := range rows {
		out = append(
			out,
			model.SkillTimer{
				Skill:  r.SkillID,
				Kind:   model.TimerKind(r.Kind),
				Until:  r.Until,
				Points: int(r.Points),
				Trait:  r.Trait,
			},
		)
	}
	return out, nil
}

// Waypoints is the waypoints the character has found, by id.
func (p *Postgres) Waypoints(ctx context.Context, id kernel.CharacterID) ([]model.Waypoint, error) {
	rows, err := p.q.ListWaypoints(ctx, uuid.UUID(id))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Waypoint, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.Waypoint{ID: r.WaypointID, FoundAt: r.FoundAt})
	}
	return out, nil
}

// Explored is what the character has uncovered of a place below.
func (p *Postgres) Explored(ctx context.Context, id kernel.CharacterID, place string) (model.Explored, bool, error) {
	row, err := p.q.GetExplored(ctx, db.GetExploredParams{CharacterID: uuid.UUID(id), PlaceID: place})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Explored{}, false, nil
	}
	if err != nil {
		return model.Explored{}, false, failures.Classify(err)
	}
	return model.Explored{Place: place, Cells: row.Cells, Count: int(row.Explored)}, true, nil
}

func toCharacter(r db.Character) model.Character {
	return model.Character{
		ID: kernel.CharacterID(
			r.ID,
		),
		AccountID: kernel.AccountID(r.AccountID),
		Name:      r.Name,
		Class:     kernel.Class(r.Class),
		Level:     int(r.Level),
		Exp:       r.Exp,
		Points: gamedata.Stats{
			STR: int(r.StrPoints),
			DEX: int(r.DexPoints),
			INT: int(r.IntPoints),
			AGI: int(r.AgiPoints),
			VIT: int(r.VitPoints),
		},
		UnspentPoints: int(
			r.UnspentPoints,
		),
		FreeResetUsed:      r.FreeResetUsed,
		PaidResets:         int(r.PaidResets),
		HP:                 int(r.Hp),
		Energy:             int(r.Energy),
		MapID:              r.MapID,
		X:                  float64(r.PosX),
		Y:                  float64(r.PosY),
		Z:                  float64(r.PosZ),
		Yaw:                r.Yaw,
		UpdatedAt:          r.UpdatedAt.Time(),
		UnspentSkillPoints: int(r.UnspentSkillPoints),
		SkillBar:           r.SkillBar,
	}
}

// Saves is the single-statement writes bound to the pool, stamped at this call.
func (p *Postgres) Saves() application.Saves { return repo{q: p.q, now: dbx.Now()} }

// unitOfWork stamps every row it writes with now, the transaction's time on the app's clock.
type unitOfWork struct {
	q   *db.Queries
	now dbx.Stamp
}

// Characters is the character repository bound to the transaction.
func (u unitOfWork) Characters() application.Repository { return repo(u) }

type repo struct {
	q   *db.Queries
	now dbx.Stamp
}

// CountLocked takes the account's advisory lock, then counts its characters.
func (r repo) CountLocked(ctx context.Context, account kernel.AccountID) (int, error) {
	if err := r.q.LockAccountCharacters(ctx, account.String()); err != nil {
		return 0, failures.Classify(err)
	}
	n, err := r.q.CountCharactersByAccount(ctx, uuid.UUID(account))
	return int(n), failures.Classify(err)
}

// Insert adds a character row and returns it as stored.
func (r repo) Insert(ctx context.Context, c model.Character) (model.Character, error) {
	row, err := r.q.InsertCharacter(ctx, db.InsertCharacterParams{
		ID:        uuid.UUID(c.ID),
		AccountID: uuid.UUID(c.AccountID),
		Name:      c.Name,
		Class:     string(c.Class),
		Level:     int32(c.Level),
		Exp:       c.Exp, //nolint:gosec // levels are small
		StrPoints: int32(
			c.Points.STR,
		),
		DexPoints: int32(c.Points.DEX),
		IntPoints: int32(c.Points.INT), //nolint:gosec // points are small
		AgiPoints: int32(
			c.Points.AGI,
		),
		VitPoints:     int32(c.Points.VIT),
		UnspentPoints: int32(c.UnspentPoints),
		FreeResetUsed: c.FreeResetUsed, //nolint:gosec // points are small
		Hp: int32(
			c.HP,
		),
		MapID: c.MapID,
		PosX:  float32(c.X),
		PosY:  float32(c.Y),
		PosZ:  float32(c.Z),
		Yaw:   c.Yaw, //nolint:gosec // HP fits
		Now:   r.now,
	})
	if err != nil {
		return model.Character{}, err
	}
	return toCharacter(row), nil
}

// SaveCheckpoint updates the class, position, HP, energy, level, EXP and points; no row is pgx.ErrNoRows.
func (r repo) SaveCheckpoint(ctx context.Context, cp model.Checkpoint) error {
	n, err := r.q.SaveCheckpoint(ctx, db.SaveCheckpointParams{
		ID: uuid.UUID(
			cp.ID,
		),
		Class: cp.Class.String(),
		MapID: cp.MapID,
		PosX:  float32(cp.X),
		PosY:  float32(cp.Y),
		PosZ:  float32(cp.Z),
		Yaw:   cp.Yaw,
		Hp: int32(
			cp.HP,
		),
		Energy: int16(cp.Energy),
		Level:  int32(cp.Level),
		Exp:    cp.Exp, //nolint:gosec // HP, energy and levels fit
		StrPoints: int32(
			cp.Points.STR,
		),
		DexPoints: int32(cp.Points.DEX),
		IntPoints: int32(cp.Points.INT), //nolint:gosec // points are small
		AgiPoints: int32(
			cp.Points.AGI,
		),
		VitPoints:          int32(cp.Points.VIT),
		UnspentPoints:      int32(cp.UnspentPoints),
		FreeResetUsed:      cp.FreeResetUsed,
		PaidResets:         int32(cp.PaidResets),         //nolint:gosec // points are small
		UnspentSkillPoints: int32(cp.UnspentSkillPoints), //nolint:gosec // points are small
		Now:                r.now,
	})
	if err := dbx.RowsOrNotFound(n, err); err != nil {
		return err
	}
	sk := db.SaveSkillsParams{
		CharacterID: uuid.UUID(cp.ID),
		SkillIds:    []string{},
		Points:      []int32{},
		Traits:      []string{},
		Now:         r.now,
	}
	for _, s := range cp.Skills {
		sk.SkillIds = append(sk.SkillIds, s.ID)
		sk.Points = append(sk.Points, int32(s.Points)) //nolint:gosec // points are small
		sk.Traits = append(sk.Traits, s.Trait)
	}
	if err := r.q.SaveSkills(ctx, sk); err != nil {
		return err
	}
	q := db.SaveQuestsParams{CharacterID: uuid.UUID(cp.ID), QuestIds: []string{}, Now: r.now}
	for _, quest := range cp.Quests {
		counts := make([]string, len(quest.Progress))
		for k, n := range quest.Progress {
			counts[k] = strconv.Itoa(n)
		}
		q.QuestIds = append(q.QuestIds, quest.ID)
		q.Statuses = append(q.Statuses, string(quest.Status))
		q.Progress = append(q.Progress, strings.Join(counts, ","))
		q.TimesFinished = append(q.TimesFinished, int32(quest.TimesFinished)) //nolint:gosec // counts are small
	}
	if err := r.q.SaveQuests(ctx, q); err != nil {
		return err
	}
	if err := r.q.DropOtherQuests(
		ctx,
		db.DropOtherQuestsParams{CharacterID: uuid.UUID(cp.ID), QuestIds: q.QuestIds},
	); err != nil {
		return err
	}
	t := db.SaveSkillTimersParams{
		CharacterID: uuid.UUID(cp.ID),
		SkillIds:    []string{},
		Kinds:       []string{},
		Untils:      []time.Time{},
		Points:      []int32{},
		Traits:      []string{},
		Now:         r.now,
	}
	for _, timer := range cp.Timers {
		t.SkillIds = append(t.SkillIds, timer.Skill)
		t.Kinds = append(t.Kinds, string(timer.Kind))
		t.Untils = append(t.Untils, timer.Until)
		t.Points = append(t.Points, int32(timer.Points)) //nolint:gosec // points are small
		t.Traits = append(t.Traits, timer.Trait)
	}
	if err := r.q.SaveSkillTimers(ctx, t); err != nil {
		return err
	}
	if err := r.q.DropOtherSkillTimers(
		ctx,
		db.DropOtherSkillTimersParams{CharacterID: uuid.UUID(cp.ID), SkillIds: t.SkillIds, Kinds: t.Kinds},
	); err != nil {
		return err
	}
	if err := r.SaveWaypoints(ctx, cp.ID, cp.Waypoints); err != nil {
		return err
	}
	if cp.Explored != nil {
		return r.SaveExplored(ctx, cp.ID, *cp.Explored)
	}
	return nil
}

// SaveExplored replaces what the character has uncovered of a place below.
func (r repo) SaveExplored(ctx context.Context, id kernel.CharacterID, e model.Explored) error {
	return r.q.SaveExplored(
		ctx,
		db.SaveExploredParams{
			CharacterID: uuid.UUID(id),
			PlaceID:     e.Place,
			Cells:       e.Cells,
			Explored:    int32(e.Count),
			CreatedAt:   r.now,
		},
	) //nolint:gosec // a count of cells
}

// SaveWaypoints adds the waypoints not found yet; one found keeps its row, and when it was found.
func (r repo) SaveWaypoints(ctx context.Context, id kernel.CharacterID, found []model.Waypoint) error {
	w := db.SaveWaypointsParams{
		CharacterID: uuid.UUID(id),
		WaypointIds: []string{},
		FoundAts:    []time.Time{},
		Now:         r.now,
	}
	for _, f := range found {
		w.WaypointIds = append(w.WaypointIds, f.ID)
		w.FoundAts = append(w.FoundAts, f.FoundAt)
	}
	return failures.Classify(r.q.SaveWaypoints(ctx, w))
}

// SaveLevelUp updates level, EXP, points and HP; no row is pgx.ErrNoRows.
func (r repo) SaveLevelUp(ctx context.Context, lu model.LevelUp) error {
	n, err := r.q.SaveLevelUp(ctx, db.SaveLevelUpParams{
		ID:    uuid.UUID(lu.ID),
		Level: int32(lu.Level),
		Exp:   lu.Exp, //nolint:gosec // levels are small
		StrPoints: int32(
			lu.Points.STR,
		),
		DexPoints: int32(lu.Points.DEX),
		IntPoints: int32(lu.Points.INT), //nolint:gosec // points are small
		AgiPoints: int32(lu.Points.AGI),
		VitPoints: int32(lu.Points.VIT), //nolint:gosec // points are small
		Hp:        int32(lu.HP),         //nolint:gosec // HP fits
		Now:       r.now,
	})
	return failures.Classify(dbx.RowsOrNotFound(n, err))
}

// SetSkillBar replaces the character's skill bar, if the account owns it; otherwise ErrNotFound.
func (r repo) SetSkillBar(ctx context.Context, id kernel.CharacterID, account kernel.AccountID, bar []string) error {
	n, err := r.q.SetSkillBar(
		ctx,
		db.SetSkillBarParams{ID: uuid.UUID(id), AccountID: uuid.UUID(account), SkillBar: bar, Now: r.now},
	)
	return failures.Classify(dbx.RowsOrNotFound(n, err))
}

const constraintName = "characters_name_key"

var failures = dbx.Errors{
	NotFound:    kernel.ErrCharacterNotFound,
	Constraints: map[string]error{constraintName: kernel.ErrNameTaken},
}
