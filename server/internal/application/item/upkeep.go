package item

import (
	"context"
	"time"
)

// PruneKeys deletes at most limit idempotency keys made before the time, and says how many.
func (m *Module) PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.store.PruneKeys(ctx, before, limit)
}

// PrunePublished deletes at most limit outbox events published before the time, and says how many.
func (m *Module) PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.store.PrunePublished(ctx, before, limit)
}

// PruneUnpublished deletes at most limit outbox events made before the time that no relay sent, and says how many.
func (m *Module) PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.store.PruneUnpublished(ctx, before, limit)
}

// Unpublished is how many outbox events wait for a relay.
func (m *Module) Unpublished(ctx context.Context) (int64, error) { return m.store.Unpublished(ctx) }
