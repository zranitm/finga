package config

import (
	"time"

	"finga/pkg/retention"
)

// Retention is how long rows of one kind are kept after they end, and how older ones are deleted: a pass each
// PruneEvery, in batches of PruneBatch, with PruneGap between them so other writers get the table.
type Retention struct {
	Keep       time.Duration `mapstructure:"keep" validate:"gt=0"`
	PruneEvery time.Duration `mapstructure:"prune_every" validate:"gt=0"`
	PruneBatch int           `mapstructure:"prune_batch" validate:"min=1"`
	PruneGap   time.Duration `mapstructure:"prune_gap" validate:"gte=0"`
}

// Policy is r as the retention library runs it.
func (r Retention) Policy() retention.Policy {
	return retention.Policy{Keep: r.Keep, Every: r.PruneEvery, Batch: r.PruneBatch, Gap: r.PruneGap}
}
