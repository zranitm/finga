// Package pvp is the pvp module's Postgres store behind service.Store: ratings, match history and arena builds.
package pvp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/pvp"
	"finga/internal/infra/repository/pvp/internal/db"
	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
	"finga/pkg/dbx"
)

// Store is the module's store; every error it returns is classified.
type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
	obs  dbx.Observer // hears each transaction; nil hears none
}

// New builds the store over a pool, telling obs about each transaction.
func New(pool *pgxpool.Pool, obs dbx.Observer) *Store {
	return &Store{pool: pool, q: db.New(pool), obs: obs}
}

// failures has no row or constraint a caller can break: timeouts and outages are transient.ErrUnavailable.
var failures = dbx.Errors{}

// Rating is the character's rating in mode, false when they have none yet.
func (p *Store) Rating(ctx context.Context, id kernel.CharacterID, mode string) (model.Rating, bool, error) {
	r, err := p.q.Rating(ctx, db.RatingParams{CharacterID: uuid.UUID(id), Mode: mode})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Rating{}, false, nil
	}
	if err != nil {
		return model.Rating{}, false, failures.Classify(err)
	}
	return model.Rating{
		Mu:      r.Mu,
		Sigma:   r.Sigma,
		Matches: int(r.Matches),
		Wins:    int(r.Wins),
		Losses:  int(r.Losses),
		Draws:   int(r.Draws),
	}, true, nil
}

// InTx runs fn in one transaction, every write of it stamped with one time; the store classifies what it returns.
func (p *Store) InTx(ctx context.Context, fn func(tx application.Tx) error) error {
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		return fn(&txStore{q: db.New(tx), now: dbx.Now()})
	}, dbx.Observed(p.obs))
	return failures.Classify(err)
}

// txStore is the store inside one transaction.
type txStore struct {
	q   *db.Queries
	now dbx.Stamp
}

var _ application.Tx = (*txStore)(nil)

// LockRatings gives each character a rating row of mode, locks them until the transaction ends, and gives back the ratings of those that have one.
func (t *txStore) LockRatings(
	ctx context.Context,
	mode string,
	characters []kernel.CharacterID,
) (map[kernel.CharacterID]model.Rating, error) {
	ids := make([]uuid.UUID, 0, len(characters))
	for _, c := range characters {
		ids = append(ids, uuid.UUID(c))
	}
	if err := t.q.EnsureRatings(ctx, db.EnsureRatingsParams{Mode: mode, Characters: ids, Now: t.now}); err != nil {
		return nil, err
	}
	rows, err := t.q.LockRatings(ctx, db.LockRatingsParams{Mode: mode, Characters: ids})
	if err != nil {
		return nil, err
	}
	had := make(map[kernel.CharacterID]model.Rating, len(rows))
	for _, r := range rows {
		if r.Matches == 0 {
			continue // the row that holds the lock for a character with no rating yet
		}
		had[kernel.CharacterID(r.CharacterID)] = model.Rating{
			Mu:      r.Mu,
			Sigma:   r.Sigma,
			Matches: int(r.Matches),
			Wins:    int(r.Wins),
			Losses:  int(r.Losses),
			Draws:   int(r.Draws),
		}
	}
	return had, nil
}

// InsertMatch stores the match and each fighter's row once; a match stored before stores nothing, and gives back the characters as the first stored them.
func (t *txStore) InsertMatch(
	ctx context.Context,
	match model.Match,
	fighters []model.Fighter,
) ([]model.Fighter, bool, error) {
	n, err := t.q.RecordMatch(
		ctx,
		db.RecordMatchParams{
			ID:        uuid.UUID(match.ID),
			Mode:      match.Mode,
			StartedAt: match.Started,
			EndedAt:   match.Ended,
			Winner:    int16(match.Winner),
			Now:       t.now,
		},
	) //nolint:gosec // 0 to 2
	if err != nil {
		return nil, false, err
	}
	if n == 0 {
		stored, err := stored(ctx, t.q, match)
		return stored, false, err
	}
	for _, f := range fighters {
		row := db.RecordFighterParams{
			MatchID:     uuid.UUID(match.ID),
			Side:        int16(f.Side),
			Slot:        int16(f.Slot),
			LeftMatch:   f.Left,
			Downs:       int32(f.Downs),
			Untold:      f.Untold, //nolint:gosec // small
			MuBefore:    f.Before.Mu,
			SigmaBefore: f.Before.Sigma,
			MuAfter:     f.After.Mu,
			SigmaAfter:  f.After.Sigma,
			Now:         t.now,
		}
		if f.Character.IsZero() {
			row.BotTier = &f.Tier
		} else {
			id := uuid.UUID(f.Character)
			row.CharacterID = &id
		}
		if err := t.q.RecordFighter(ctx, row); err != nil {
			return nil, false, err
		}
	}
	return fighters, true, nil
}

// PutRatings writes each character's rating of mode.
func (t *txStore) PutRatings(ctx context.Context, mode string, ratings map[kernel.CharacterID]model.Rating) error {
	for c, r := range ratings {
		if err := t.q.PutRating(ctx, db.PutRatingParams{
			CharacterID: uuid.UUID(c),
			Mode:        mode,
			Mu:          r.Mu,
			Sigma:       r.Sigma,
			Shown:       int32(r.Shown),
			Placed:      r.Placed, //nolint:gosec // a rating fits
			Matches:     int32(r.Matches),
			Wins:        int32(r.Wins),
			Losses:      int32(r.Losses),
			Draws:       int32(r.Draws), //nolint:gosec // counts fit
			Now:         t.now,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Untold is each stored match the character was away from at its end and hasn't been told of.
func (p *Store) Untold(ctx context.Context, id kernel.CharacterID) ([]model.Untold, error) {
	c := uuid.UUID(id)
	rows, err := p.q.Untold(ctx, &c)
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Untold, 0, len(rows))
	for _, r := range rows {
		out = append(
			out,
			model.Untold{
				Match:  kernel.MatchID(r.ID),
				Mode:   r.Mode,
				Ended:  r.EndedAt,
				Winner: int(r.Winner),
				Side:   int(r.Side),
				Left:   r.LeftMatch,
			},
		)
	}
	return out, nil
}

// MarkTold marks the character told of matches, as the server handed them their outcomes.
func (p *Store) MarkTold(ctx context.Context, id kernel.CharacterID, matches []kernel.MatchID) error {
	ids := make([]uuid.UUID, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, uuid.UUID(m))
	}
	c := uuid.UUID(id)
	return failures.Classify(p.q.MarkTold(ctx, db.MarkToldParams{Now: dbx.Now(), CharacterID: &c, Matches: ids}))
}

// stored is match's characters as it stored them: their ratings before and after, with their record as it is now.
func stored(ctx context.Context, q *db.Queries, match model.Match) ([]model.Fighter, error) {
	rows, err := q.StoredFighters(ctx, db.StoredFightersParams{MatchID: uuid.UUID(match.ID), Mode: match.Mode})
	if err != nil {
		return nil, err
	}
	out := make([]model.Fighter, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.Fighter{
			Side:      int(r.Side),
			Slot:      int(r.Slot),
			Character: kernel.CharacterID(*r.CharacterID),
			Before:    model.Rating{Mu: r.MuBefore, Sigma: r.SigmaBefore},
			After: model.Rating{
				Mu:      r.MuAfter,
				Sigma:   r.SigmaAfter,
				Matches: int(r.Matches),
				Wins:    int(r.Wins),
				Losses:  int(r.Losses),
				Draws:   int(r.Draws),
			},
		})
	}
	return out, nil
}

// Ratings are the character's ratings by mode, those they have.
func (p *Store) Ratings(ctx context.Context, id kernel.CharacterID) (map[string]model.Rating, error) {
	rows, err := p.q.Ratings(ctx, uuid.UUID(id))
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make(map[string]model.Rating, len(rows))
	for _, r := range rows {
		out[r.Mode] = model.Rating{
			Mu:      r.Mu,
			Sigma:   r.Sigma,
			Matches: int(r.Matches),
			Wins:    int(r.Wins),
			Losses:  int(r.Losses),
			Draws:   int(r.Draws),
		}
	}
	return out, nil
}

// Board is the most placed ratings of mode, highest first, a tie in character order.
func (p *Store) Board(ctx context.Context, mode string, most int) ([]model.Ranked, error) {
	rows, err := p.q.Board(ctx, db.BoardParams{Mode: mode, Most: int32(most)}) //nolint:gosec // a board's length
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.Ranked, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.Ranked{Character: kernel.CharacterID(r.CharacterID), Rating: model.Rating{
			Shown: int(
				r.Shown,
			),
			Placed:  true,
			Matches: int(r.Matches),
			Wins:    int(r.Wins),
			Losses:  int(r.Losses),
			Draws:   int(r.Draws),
		}})
	}
	return out, nil
}

// Above counts the placed ratings of mode higher than shown.
func (p *Store) Above(ctx context.Context, mode string, shown int) (int, error) {
	n, err := p.q.Above(ctx, db.AboveParams{Mode: mode, Shown: int32(shown)}) //nolint:gosec // a rating fits
	return int(n), failures.Classify(err)
}

// Build is the character's saved arena build, false when they've saved none.
func (p *Store) Build(ctx context.Context, id kernel.CharacterID) (model.Build, bool, error) {
	r, err := p.q.Build(ctx, uuid.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Build{}, false, nil
	}
	if err != nil {
		return model.Build{}, false, failures.Classify(err)
	}
	out := model.Build{Bar: r.SkillBar, Revision: int(r.Revision)}
	return out, true, json.Unmarshal(r.Traits, &out.Traits)
}

// PutBuild saves the character's arena build, giving back its revision: one more than the last save's.
func (p *Store) PutBuild(ctx context.Context, id kernel.CharacterID, b model.Build) (int, error) {
	traits, _ := json.Marshal(b.Traits) // a map of strings always marshals
	revision, err := p.q.PutBuild(
		ctx,
		db.PutBuildParams{CharacterID: uuid.UUID(id), SkillBar: b.Bar, Traits: traits, Now: dbx.Now()},
	)
	return int(revision), failures.Classify(err)
}
