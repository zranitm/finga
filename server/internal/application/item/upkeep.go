package item

import (
	"context"
	"time"
)

// PruneKeys deletes at most limit idempotency keys made before the time, and says how many.
func (m *Module) PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.store.PruneKeys(ctx, before, limit)
}
