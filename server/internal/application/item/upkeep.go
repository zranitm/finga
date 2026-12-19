package item

import (
	"context"
	"time"
)

// upkeep is the deletion of what the module keeps only for a while: its idempotency keys and outbox rows.
type upkeep struct{ store Store }

// PruneKeys deletes at most limit idempotency keys made before the time, and says how many.
func (u *upkeep) PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error) {
	return u.store.PruneKeys(ctx, before, limit)
}

// PrunePublished deletes at most limit outbox events published before the time, and says how many.
func (u *upkeep) PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return u.store.PrunePublished(ctx, before, limit)
}

// PruneUnpublished deletes at most limit outbox events made before the time that no relay sent, and says how many.
func (u *upkeep) PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return u.store.PruneUnpublished(ctx, before, limit)
}

// Unpublished is how many outbox events wait for a relay.
func (u *upkeep) Unpublished(ctx context.Context) (int64, error) { return u.store.Unpublished(ctx) }
