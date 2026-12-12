// Package outboxpg writes outbox events to Postgres in the caller's transaction.
package outboxpg

import (
	"context"
	"fmt"
	"time"

	"finga/pkg/dbx"
	"finga/pkg/outbox"
	"finga/pkg/uuidv7"
)

// NewWriter binds a writer to db, usually a transaction, stamping its rows with now.
func NewWriter(db dbx.DBTX, now dbx.Stamp) outbox.Writer {
	return &writer{db: db, now: now}
}

type writer struct {
	db  dbx.DBTX
	now dbx.Stamp
}

// Unpublished counts the rows a relay has not published yet.
func Unpublished(ctx context.Context, db dbx.DBTX) (int64, error) {
	var n int64
	err := db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE published_at IS NULL`).Scan(&n)
	return n, err
}

// PrunePublished deletes at most limit rows a relay published before before, oldest first, skipping those another transaction holds; the relay stamps published_at from the app's clock.
func PrunePublished(ctx context.Context, db dbx.DBTX, before time.Time, limit int) (int64, error) {
	return prune(ctx, db, prunePublishedSQL, "published", before, limit)
}

// PruneUnpublished deletes at most limit rows written before before that no relay published, oldest first: for Stage 1 only, which has no relay, as with one it deletes events not yet sent.
func PruneUnpublished(ctx context.Context, db dbx.DBTX, before time.Time, limit int) (int64, error) {
	return prune(ctx, db, pruneUnpublishedSQL, "unpublished", before, limit)
}

func prune(ctx context.Context, db dbx.DBTX, sql, rows string, before time.Time, limit int) (int64, error) {
	tag, err := db.Exec(ctx, sql, before, limit)
	if err != nil {
		return 0, fmt.Errorf("outbox: prune %s: %w", rows, err)
	}
	return tag.RowsAffected(), nil
}

const (
	insertSQL         = `INSERT INTO outbox (event_id, topic, key, type, content_type, payload, occurred_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`
	prunePublishedSQL = `DELETE FROM outbox WHERE id IN (
		SELECT id FROM outbox WHERE published_at < $1 ORDER BY published_at LIMIT $2 FOR UPDATE SKIP LOCKED)`
	pruneUnpublishedSQL = `DELETE FROM outbox WHERE id IN (
		SELECT id FROM outbox WHERE published_at IS NULL AND created_at < $1 ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`
)

// Add implements outbox.Writer.
func (w *writer) Add(ctx context.Context, events ...outbox.Event) error {
	for _, e := range events {
		if e.OccurredAt.IsZero() {
			e.OccurredAt = w.now.Time()
		}
		if e.ContentType == "" {
			e.ContentType = outbox.DefaultContentType
		}
		if e.Topic == "" || e.Type == "" {
			return fmt.Errorf("outbox: event keyed %q needs a topic and a type", e.Key)
		}
		if e.Payload == nil {
			e.Payload = []byte("{}")
		}
		if _, err := w.db.Exec(
			ctx,
			insertSQL,
			uuidv7.New(),
			e.Topic,
			e.Key,
			e.Type,
			e.ContentType,
			e.Payload,
			e.OccurredAt,
			w.now,
		); err != nil {
			return fmt.Errorf("outbox: add %s: %w", e.Type, err)
		}
	}
	return nil
}
