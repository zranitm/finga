package config

import (
	"fmt"
	"time"

	"finga/pkg/idempotency"
	"finga/pkg/retention"
)

// Item is the item module's section of config/config.yaml; FINGA_ITEM_<PATH> overrides a key.
type Item struct {
	IdempotencyKeys IdempotencyKeys `mapstructure:"idempotency_keys"`
	Outbox          Outbox          `mapstructure:"outbox"`
}

// IdempotencyKeys is how long a command's key replays its first answer, and how older keys are deleted; its keep is never under idempotency.MinKeep, as a retry after it runs the command again.
type IdempotencyKeys = Retention

// Outbox is how long outbox rows are kept, and how older ones are deleted.
type Outbox struct {
	PublishedKeep   time.Duration `mapstructure:"published_keep" validate:"gt=0"`    // a published row goes this long after published_at
	UnpublishedKeep time.Duration `mapstructure:"unpublished_keep" validate:"gte=0"` // Stage 1 only, 0 is off: Stage 2's relay needs it off, or its unsent events are deleted
	PruneEvery      time.Duration `mapstructure:"prune_every" validate:"gt=0"`       // how often older rows are deleted
	PruneBatch      int           `mapstructure:"prune_batch" validate:"min=1"`      // rows per DELETE
	PruneGap        time.Duration `mapstructure:"prune_gap" validate:"gte=0"`        // the pause between DELETEs
}

// Policy is the outbox's retention for rows kept keep: a published row's, or an unpublished one's.
func (o Outbox) Policy(keep time.Duration) retention.Policy {
	return retention.Policy{Keep: keep, Every: o.PruneEvery, Batch: o.PruneBatch, Gap: o.PruneGap}
}

// Validate refuses a key kept less than the idempotency library's floor.
func (c Item) Validate() error {
	if c.IdempotencyKeys.Keep < idempotency.MinKeep {
		return fmt.Errorf(
			"idempotency_keys.keep: %s is under %s, so a retry could run its command twice",
			c.IdempotencyKeys.Keep,
			idempotency.MinKeep,
		)
	}
	return nil
}
