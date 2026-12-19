// Package dbx is the thin layer under module stores: a pool, the DBTX interface and InTx.
package dbx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/pkg/retry"
)

// DBTX is what queries run on; *pgxpool.Pool, pgx.Tx and sqlc's DBTX satisfy it.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Beginner opens transactions; *pgxpool.Pool satisfies it.
type Beginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Postgres error codes that mean "try the whole transaction again".
const (
	codeSerializationFailure = "40001"
	codeDeadlockDetected     = "40P01"
	codeLockNotAvailable     = "55P03" // a lock wait past lock_timeout
)

// codeQueryCanceled is a statement past statement_timeout; a rerun would likely run as long.
const codeQueryCanceled = "57014"

const (
	maxAttempts = 3
	retryFirst  = 20 * time.Millisecond
	retryMax    = 200 * time.Millisecond
)

// OpenOption tunes the pool Open makes, such as dbxotel.WithTracing.
type OpenOption func(*pgxpool.Config)

// Open connects with c's limits on every connection and pings the database.
func Open(ctx context.Context, c Config, opts ...OpenOption) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(c.URL)
	if err != nil {
		return nil, fmt.Errorf("dbx: parse database url: %w", err)
	}
	cfg.MaxConns = c.MaxConns
	for name, d := range map[string]time.Duration{
		"statement_timeout":                   c.StatementTimeout,
		"lock_timeout":                        c.LockTimeout,
		"idle_in_transaction_session_timeout": c.IdleInTransactionTimeout,
	} {
		if d > 0 {
			cfg.ConnConfig.RuntimeParams[name] = strconv.FormatInt(d.Milliseconds(), 10)
		}
	}
	for _, opt := range opts {
		opt(cfg)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("dbx: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("dbx: ping: %w", err)
	}
	return pool, nil
}

// Observer hears how each transaction went: its time, retries included, and how many times it ran.
type Observer interface {
	TxDone(ctx context.Context, took time.Duration, runs int)
}

// TxOption tunes InTx.
type TxOption func(*txOptions)

type txOptions struct {
	obs Observer
	tx  pgx.TxOptions
}

// Observed tells obs about the transaction once it is done, whatever its outcome.
func Observed(obs Observer) TxOption { return func(o *txOptions) { o.obs = obs } }

// Snapshot makes the transaction read-only and REPEATABLE READ, so all its reads see one moment of the database.
func Snapshot() TxOption {
	return func(o *txOptions) { o.tx = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly} }
}

// InTx runs fn in a READ COMMITTED transaction, unless Snapshot, rerun on deadlock, serialization failure or lock timeout, so fn must have no outside effects.
func InTx(ctx context.Context, db Beginner, fn func(tx pgx.Tx) error, opts ...TxOption) error {
	o := txOptions{tx: pgx.TxOptions{IsoLevel: pgx.ReadCommitted}}
	for _, opt := range opts {
		opt(&o)
	}
	start, runs := time.Now(), 0
	if o.obs != nil {
		defer func() { o.obs.TxDone(ctx, time.Since(start), runs) }()
	}
	var last error
	_, err := backoff.Retry(
		ctx,
		func() (struct{}, error) {
			runs++
			last = runOnce(ctx, db, o.tx, fn)
			if last != nil && !retryable(last) {
				return struct{}{}, backoff.Permanent(last)
			}
			return struct{}{}, last
		},
		backoff.WithBackOff(
			retry.Backoff(retryFirst, retryMax),
		),
		backoff.WithMaxTries(maxAttempts),
		backoff.WithMaxElapsedTime(0),
	)
	if err != nil && last != nil && !errors.Is(err, last) {
		return fmt.Errorf("dbx: retry abandoned: %w (last error: %w)", err, last)
	}
	return err
}

func runOnce(ctx context.Context, db Beginner, opts pgx.TxOptions, fn func(tx pgx.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("dbx: begin: %w", err)
	}
	// Rollback must run even when ctx is cancelled, or the connection returns to the pool mid-transaction.
	rollbackCtx := context.WithoutCancel(ctx)
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(rollbackCtx)
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback(rollbackCtx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("dbx: commit: %w", err)
	}
	return nil
}

func retryable(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == codeSerializationFailure || pgErr.Code == codeDeadlockDetected ||
		pgErr.Code == codeLockNotAvailable
}

// timedOut reports whether err is a lock wait or a statement past its timeout: the database was busy, not wrong, so a later try may pass.
func timedOut(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == codeLockNotAvailable || pgErr.Code == codeQueryCanceled)
}
