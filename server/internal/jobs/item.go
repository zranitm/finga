package jobs

import (
	"context"
	"time"

	"finga/config"
	"finga/internal/application/item"
	"finga/internal/process"
	"finga/pkg/outbox/outboxprom"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
	"finga/pkg/runner"
)

// expireBatch is the most listings one sweep expires; the next sweep takes the rest.
const expireBatch = 100

// sweepEvery is how often the sweeper ends the listings past their life.
const sweepEvery = time.Minute

// outboxCountEvery is how often the finga_outbox_unpublished gauge is counted again.
const outboxCountEvery = 15 * time.Second

// ItemStore is what the item jobs read and prune: the module's store.
type ItemStore interface {
	Unpublished(ctx context.Context) (int64, error)
	PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error)
	PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error)
	PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error)
}

// addItem adds the item module's jobs: the outbox gauge, the retention of its idempotency keys and outbox rows, and the sweep of its expired listings.
func addItem(p *process.Process, cfg config.Item, m *item.Module, store ItemStore) error {
	const module = "item"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	gauge, err := outboxprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log := p.Logger(module)
	p.Task(module, rec, "outbox gauge", func(ctx context.Context) error {
		return gauge.Track(ctx, outboxCountEvery, store.Unpublished, log)
	}, runner.Restartable)
	keys := cfg.IdempotencyKeys.Policy()
	p.Task(module, rec, "idempotency key retention", func(ctx context.Context) error {
		return retention.Run(ctx, "idempotency_keys", keys, store.PruneKeys, metrics, log)
	}, runner.Restartable)
	p.Task(module, rec, "outbox published retention", func(ctx context.Context) error {
		return retention.Run(
			ctx,
			"outbox",
			cfg.Outbox.Policy(cfg.Outbox.PublishedKeep),
			store.PrunePublished,
			metrics,
			log.With("rows", "published"),
		)
	}, runner.Restartable)
	if cfg.Outbox.UnpublishedKeep > 0 { // Stage 1 only: with Stage 2's relay it would delete events not yet sent
		p.Task(module, rec, "outbox unpublished retention", func(ctx context.Context) error {
			return retention.Run(
				ctx,
				"outbox",
				cfg.Outbox.Policy(cfg.Outbox.UnpublishedKeep),
				store.PruneUnpublished,
				metrics,
				log.With("rows", "unpublished"),
			)
		}, runner.Restartable)
	}
	p.Task(module, rec, "market expiry", func(ctx context.Context) error {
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
	}, runner.Restartable)
	return nil
}
