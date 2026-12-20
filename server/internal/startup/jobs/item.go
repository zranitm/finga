package jobs

import (
	"context"
	"time"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/startup/process"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
)

// expireBatch is the most listings one sweep expires; the next sweep takes the rest.
const expireBatch = 100

// sweepEvery is how often the sweeper ends the listings past their life.
const sweepEvery = time.Minute

// addItem adds the item module's jobs: the retention of its idempotency keys, and the sweep of its expired listings.
func addItem(p *process.Process, cfg config.Item, m *item.Module) error {
	const module = "item"
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log := p.Logger(module)
	keys := cfg.IdempotencyKeys.Policy()
	p.Task(module, "idempotency key retention", func(ctx context.Context) error {
		return retention.Run(ctx, "idempotency_keys", keys, m.PruneKeys, metrics, log)
	}, process.Restartable)
	p.Task(module, "market expiry", func(ctx context.Context) error {
		sweep := time.NewTicker(sweepEvery)
		defer sweep.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-sweep.C:
			}
			if n, err := m.ExpireDue(ctx, time.Now(), expireBatch); err != nil {
				log.WarnContext(ctx, "the listing sweep failed; the next tries again", "err", err)
			} else if n > 0 {
				log.InfoContext(ctx, "listings expired", "count", n)
			}
		}
	}, process.Restartable)
	return nil
}
