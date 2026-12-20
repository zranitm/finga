// Package account is the account module's Postgres store behind application.Store.
package account

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/account"
	"finga/internal/infra/repository/account/internal/db"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
	"finga/pkg/dbx"
)

// Store is the module's store; every error it returns is classified into the model's.
type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
	obs  dbx.Observer // hears each transaction; nil hears none
}

// New builds the store over a pool, telling obs about each transaction.
func New(pool *pgxpool.Pool, obs dbx.Observer) *Store {
	return &Store{pool: pool, q: db.New(pool), obs: obs}
}

// InTx runs fn in one transaction; fn may be retried, so it must have no outside side effects.
func (p *Store) InTx(ctx context.Context, fn func(tx application.Tx) error) error {
	err := dbx.InTx(ctx, p.pool, func(pt pgx.Tx) error {
		return fn(writes{q: db.New(pt), now: dbx.Now()})
	}, dbx.Observed(p.obs))
	return failures.Classify(err)
}

// FindByUsername loads an account and its password hash, matching the username case-insensitively.
func (p *Store) FindByUsername(ctx context.Context, username string) (model.Credentials, error) {
	row, err := p.q.FindAccountByUsername(ctx, username)
	if err != nil {
		return model.Credentials{}, failures.Classify(err)
	}
	var settings model.Settings
	if err := json.Unmarshal(row.Settings, &settings); err != nil {
		return model.Credentials{}, fmt.Errorf("account %s: settings: %w", row.ID, err)
	}
	return model.Credentials{
		Account: model.Account{
			ID:        kernel.AccountID(row.ID),
			Username:  row.Username,
			Settings:  settings,
			CreatedAt: row.CreatedAt.Time(),
		},
		PasswordHash: row.PasswordHash,
	}, nil
}

// FindActiveSession loads the unrevoked session with this token hash.
func (p *Store) FindActiveSession(ctx context.Context, tokenHash []byte) (model.Session, error) {
	row, err := p.q.FindActiveSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return model.Session{}, failures.Classify(err)
	}
	return model.Session{
		ID: kernel.SessionID(row.ID), AccountID: kernel.AccountID(row.AccountID), TokenHash: row.TokenHash,
		PreviousTokenHash: row.PreviousTokenHash, RotatedAt: row.RotatedAt,
		CreatedAt: row.CreatedAt.Time(), ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
	}, nil
}

// Settings reads an account's settings.
func (p *Store) Settings(ctx context.Context, id kernel.AccountID) (model.Settings, error) {
	raw, err := p.q.GetSettings(ctx, uuid.UUID(id))
	if err != nil {
		return model.Settings{}, failures.Classify(err)
	}
	var s model.Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return model.Settings{}, fmt.Errorf("account %s: settings: %w", id, err)
	}
	return s, nil
}

// writes is every write of the module, stamping each row with now: the transaction's time on the app's clock, or the call's for a Store write.
type writes struct {
	q   *db.Queries
	now dbx.Stamp
}

// at is the writes of one Store call, stamped now.
func (p *Store) at() writes { return writes{q: p.q, now: dbx.Now()} }

// InsertAccount adds an account row and returns its created_at.
func (p *Store) InsertAccount(ctx context.Context, a model.NewAccount) (time.Time, error) {
	return p.at().InsertAccount(ctx, a)
}

// LockAccount takes the account row lock; it holds only for the statement, so it serialises nothing outside a transaction.
func (p *Store) LockAccount(ctx context.Context, id kernel.AccountID) error {
	return p.at().LockAccount(ctx, id)
}

// UpdateSettings replaces the settings JSON.
func (p *Store) UpdateSettings(ctx context.Context, id kernel.AccountID, s model.Settings) error {
	return p.at().UpdateSettings(ctx, id, s)
}

// ReplacePasswordHash swaps the password hash while it is still old.
func (p *Store) ReplacePasswordHash(ctx context.Context, id kernel.AccountID, old, hash string) error {
	return p.at().ReplacePasswordHash(ctx, id, old, hash)
}

// InsertSession adds a session row.
func (p *Store) InsertSession(ctx context.Context, s model.Session) error {
	return p.at().InsertSession(ctx, s)
}

// RevokeSessions ends every active session of the account.
func (p *Store) RevokeSessions(ctx context.Context, accountID kernel.AccountID, at time.Time) error {
	return p.at().RevokeSessions(ctx, accountID, at)
}

// RevokeSession ends one session.
func (p *Store) RevokeSession(ctx context.Context, id kernel.SessionID, at time.Time) error {
	return p.at().RevokeSession(ctx, id, at)
}

// RotateSession retires the current token and installs a new hash.
func (p *Store) RotateSession(ctx context.Context, id kernel.SessionID, newHash []byte, at time.Time) error {
	return p.at().RotateSession(ctx, id, newHash, at)
}

// ExtendSession moves the expiry.
func (p *Store) ExtendSession(ctx context.Context, id kernel.SessionID, until time.Time) error {
	return p.at().ExtendSession(ctx, id, until)
}

// DeleteEndedSessions deletes the sessions over since before, oldest first, limit at a time.
func (p *Store) DeleteEndedSessions(ctx context.Context, before time.Time, limit int) (int64, error) {
	return p.at().DeleteEndedSessions(ctx, before, limit)
}

// InsertAccount adds an account row and returns its created_at.
func (r writes) InsertAccount(ctx context.Context, a model.NewAccount) (time.Time, error) {
	settings, err := json.Marshal(a.Settings)
	if err != nil {
		return time.Time{}, err
	}
	err = r.q.InsertAccount(ctx, db.InsertAccountParams{
		ID: uuid.UUID(a.ID), Username: a.Username, PasswordHash: a.PasswordHash, Settings: settings, Now: r.now,
	})
	return r.now.Time(), failures.Classify(err)
}

// LockAccount takes the account row lock.
func (r writes) LockAccount(ctx context.Context, id kernel.AccountID) error {
	_, err := r.q.LockAccount(ctx, uuid.UUID(id))
	return err
}

// UpdateSettings replaces the settings JSON.
func (r writes) UpdateSettings(ctx context.Context, id kernel.AccountID, s model.Settings) error {
	settings, err := json.Marshal(s)
	if err != nil {
		return err
	}
	n, err := r.q.UpdateSettings(ctx, db.UpdateSettingsParams{ID: uuid.UUID(id), Settings: settings, Now: r.now})
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}
	return failures.Classify(err)
}

// ReplacePasswordHash swaps the password hash while it is still old; zero rows means it changed since, which is fine.
func (r writes) ReplacePasswordHash(ctx context.Context, id kernel.AccountID, old, hash string) error {
	_, err := r.q.ReplacePasswordHash(
		ctx,
		db.ReplacePasswordHashParams{ID: uuid.UUID(id), OldHash: old, NewHash: hash, Now: r.now},
	)
	return failures.Classify(err)
}

// InsertSession adds a session row.
func (r writes) InsertSession(ctx context.Context, s model.Session) error {
	return r.q.InsertSession(ctx, db.InsertSessionParams{
		ID: uuid.UUID(
			s.ID,
		),
		AccountID: uuid.UUID(s.AccountID),
		TokenHash: s.TokenHash,
		ExpiresAt: s.ExpiresAt,
		Now:       r.now,
	})
}

// RevokeSessions ends every active session of the account.
func (r writes) RevokeSessions(ctx context.Context, accountID kernel.AccountID, at time.Time) error {
	_, err := r.q.RevokeAccountSessions(
		ctx,
		db.RevokeAccountSessionsParams{AccountID: uuid.UUID(accountID), RevokedAt: &at, Now: r.now},
	)
	return failures.Classify(err)
}

// RevokeSession ends one session; zero rows is fine, the session is ended either way.
func (r writes) RevokeSession(ctx context.Context, id kernel.SessionID, at time.Time) error {
	_, err := r.q.RevokeSession(ctx, db.RevokeSessionParams{ID: uuid.UUID(id), RevokedAt: &at, Now: r.now})
	return failures.Classify(err)
}

const (
	constraintUsername      = "accounts_username_key"
	constraintActiveSession = "one_active_session"
)

var failures = dbx.Errors{
	NotFound: kernel.ErrAccountNotFound,
	Constraints: map[string]error{
		constraintUsername:      kernel.ErrUsernameTaken,
		constraintActiveSession: kernel.ErrSessionRace,
	},
}

// FindSession loads a session by ID, revoked or not.
func (p *Store) FindSession(ctx context.Context, id kernel.SessionID) (model.Session, error) {
	row, err := p.q.FindSessionByID(ctx, uuid.UUID(id))
	if err != nil {
		return model.Session{}, failures.Classify(err)
	}
	return sessionOf(row), nil
}

func sessionOf(row db.FindSessionByIDRow) model.Session {
	return model.Session{
		ID: kernel.SessionID(row.ID), AccountID: kernel.AccountID(row.AccountID), TokenHash: row.TokenHash,
		PreviousTokenHash: row.PreviousTokenHash, RotatedAt: row.RotatedAt,
		CreatedAt: row.CreatedAt.Time(), ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
	}
}

// RotateSession retires the current token and installs a new hash.
func (r writes) RotateSession(ctx context.Context, id kernel.SessionID, newHash []byte, at time.Time) error {
	n, err := r.q.RotateSessionToken(
		ctx,
		db.RotateSessionTokenParams{ID: uuid.UUID(id), TokenHash: newHash, RotatedAt: &at, Now: r.now},
	)
	if err != nil {
		return failures.Classify(err)
	}
	if n == 0 {
		return kernel.ErrAccountNotFound
	}
	return nil
}

// DeleteEndedSessions deletes the sessions over since before, oldest first, limit at a time.
func (r writes) DeleteEndedSessions(ctx context.Context, before time.Time, limit int) (int64, error) {
	n, err := r.q.DeleteEndedSessions(
		ctx,
		db.DeleteEndedSessionsParams{EndedBefore: before, MaxRows: int32(limit)},
	) //nolint:gosec // a configured batch
	return n, failures.Classify(err)
}

// ExtendSession moves the expiry.
func (r writes) ExtendSession(ctx context.Context, id kernel.SessionID, until time.Time) error {
	_, err := r.q.ExtendSession(ctx, db.ExtendSessionParams{ID: uuid.UUID(id), ExpiresAt: until, Now: r.now})
	return failures.Classify(err)
}
