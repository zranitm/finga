// Package store is a store whose methods issue one query, or more than one, in and out of a transaction.
package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/pkg/dbx"

	"finga/test/rules/testdata/onequery/lib"
	"finga/test/rules/testdata/onequery/store/internal/db"
)

type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

// at is the writes of one call: a Store method may run a helper type's methods, which count as its own queries.
func (p *Store) at() writes { return writes{q: p.q} }

type writes struct{ q *db.Queries }

func (w writes) Put(ctx context.Context) error { return w.q.One(ctx) }

func (w writes) PutAndLog(ctx context.Context) error {
	if err := w.q.One(ctx); err != nil {
		return err
	}
	return w.q.Two(ctx)
}

// Lock is a method of the helper type that no Store method calls, so it may issue what it likes.
func (w writes) Lock(ctx context.Context) error {
	if err := w.q.One(ctx); err != nil {
		return err
	}
	return w.q.Two(ctx)
}

// Put is one query, run through the helper type.
func (p *Store) Put(ctx context.Context) error { return p.at().Put(ctx) }

// PutAndLog is two queries, run through the helper type.
func (p *Store) PutAndLog(ctx context.Context) error { return p.at().PutAndLog(ctx) }

// Find is one query.
func (p *Store) Find(ctx context.Context) error { return p.q.One(ctx) }

// FindAndCount is two.
func (p *Store) FindAndCount(ctx context.Context) error {
	if err := p.q.One(ctx); err != nil {
		return err
	}
	return p.q.Two(ctx)
}

// FindEach is one call in a loop.
func (p *Store) FindEach(ctx context.Context, ids []int) error {
	for range ids {
		if err := p.q.One(ctx); err != nil {
			return err
		}
	}
	return nil
}

// FindWithHelper hides its second query in a helper.
func (p *Store) FindWithHelper(ctx context.Context) error {
	if err := p.q.One(ctx); err != nil {
		return err
	}
	return again(ctx, p.q)
}

func again(ctx context.Context, q *db.Queries) error { return q.Two(ctx) }

// FindInTx wraps one query in a transaction.
func (p *Store) FindInTx(ctx context.Context) error {
	return dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error { return p.q.One(ctx) })
}

// Both is a transaction around two statements that must land together.
func (p *Store) Both(ctx context.Context) error {
	return dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		if err := p.q.One(ctx); err != nil {
			return err
		}
		return p.q.Two(ctx)
	})
}

// Raw is one statement on the pool itself.
func (p *Store) Raw(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, "select 1")
	return err
}

// RawAndQuery is a statement on the pool and a query.
func (p *Store) RawAndQuery(ctx context.Context) error {
	if _, err := p.pool.Exec(ctx, "select 1"); err != nil {
		return err
	}
	return p.q.One(ctx)
}

// InTx is what the use cases call, with the work in fn.
func (p *Store) InTx(ctx context.Context, fn func() error) error {
	return dbx.InTx(ctx, p.pool, func(pgx.Tx) error { return fn() })
}

// Delegated hands the pool to a library that runs one statement on it.
func (p *Store) Delegated(ctx context.Context) error { return lib.Count(ctx, p.pool) }

// DelegatedTwice hands the pool to it twice.
func (p *Store) DelegatedTwice(ctx context.Context) error {
	if err := lib.Count(ctx, p.pool); err != nil {
		return err
	}
	return lib.Count(ctx, p.pool)
}
