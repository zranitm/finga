// Package store is a Postgres store whose methods issue one query, or more than one, in and out of a transaction.
package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/pkg/dbx"

	"finga/test/rules/testdata/onequery/lib"
	"finga/test/rules/testdata/onequery/store/internal/db"
)

type Postgres struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

// Writes is the pool-bound accessor: every method of what it returns is reachable outside a transaction.
func (p *Postgres) Writes() Writes { return repo{q: p.q} }

type Writes interface {
	Put(ctx context.Context) error
	PutAndLog(ctx context.Context) error
}

type repo struct{ q *db.Queries }

func (r repo) Put(ctx context.Context) error { return r.q.One(ctx) }

func (r repo) PutAndLog(ctx context.Context) error {
	if err := r.q.One(ctx); err != nil {
		return err
	}
	return r.q.Two(ctx)
}

// Lock is on the tx-bound repo only, which no accessor hands out, so it may issue what it likes.
func (r repo) Lock(ctx context.Context) error {
	if err := r.q.One(ctx); err != nil {
		return err
	}
	return r.q.Two(ctx)
}

// Find is one query.
func (p *Postgres) Find(ctx context.Context) error { return p.q.One(ctx) }

// FindAndCount is two.
func (p *Postgres) FindAndCount(ctx context.Context) error {
	if err := p.q.One(ctx); err != nil {
		return err
	}
	return p.q.Two(ctx)
}

// FindEach is one call in a loop.
func (p *Postgres) FindEach(ctx context.Context, ids []int) error {
	for range ids {
		if err := p.q.One(ctx); err != nil {
			return err
		}
	}
	return nil
}

// FindWithHelper hides its second query in a helper.
func (p *Postgres) FindWithHelper(ctx context.Context) error {
	if err := p.q.One(ctx); err != nil {
		return err
	}
	return again(ctx, p.q)
}

func again(ctx context.Context, q *db.Queries) error { return q.Two(ctx) }

// FindInTx wraps one query in a transaction.
func (p *Postgres) FindInTx(ctx context.Context) error {
	return dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error { return p.q.One(ctx) })
}

// Both is a transaction around two statements that must land together.
func (p *Postgres) Both(ctx context.Context) error {
	return dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		if err := p.q.One(ctx); err != nil {
			return err
		}
		return p.q.Two(ctx)
	})
}

// Raw is one statement on the pool itself.
func (p *Postgres) Raw(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, "select 1")
	return err
}

// RawAndQuery is a statement on the pool and a query.
func (p *Postgres) RawAndQuery(ctx context.Context) error {
	if _, err := p.pool.Exec(ctx, "select 1"); err != nil {
		return err
	}
	return p.q.One(ctx)
}

// InTx is what the use cases call, with the work in fn.
func (p *Postgres) InTx(ctx context.Context, fn func() error) error {
	return dbx.InTx(ctx, p.pool, func(pgx.Tx) error { return fn() })
}

// Delegated hands the pool to a library that runs one statement on it.
func (p *Postgres) Delegated(ctx context.Context) error { return lib.Count(ctx, p.pool) }

// DelegatedTwice hands the pool to it twice.
func (p *Postgres) DelegatedTwice(ctx context.Context) error {
	if err := lib.Count(ctx, p.pool); err != nil {
		return err
	}
	return lib.Count(ctx, p.pool)
}
