package config

import (
	"fmt"

	"finga/pkg/idempotency"
)

// Item is the item module's section of config/config.yaml; FINGA_ITEM_<PATH> overrides a key.
type Item struct {
	IdempotencyKeys Retention `mapstructure:"idempotency_keys"` // how long a command's key replays its first answer, and how older keys are deleted; keep is never under idempotency.MinKeep, as a retry after it runs the command again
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
