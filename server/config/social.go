package config

import (
	"fmt"
	"time"
)

// Social is the social module's section of config/config.yaml; FINGA_SOCIAL_<PATH> overrides a key.
type Social struct {
	Members Members `mapstructure:"members"`
}

// Members is how long a member offline and in no party is remembered, and how older ones are forgotten. A node back
// within its 30 s grace re-registers its players from them, so their keep is never under a few minutes.
type Members = Retention

// minMembersKeep is the floor of Members.Keep.
const minMembersKeep = 5 * time.Minute

// Validate refuses a member kept less than the floor.
func (c Social) Validate() error {
	if c.Members.Keep < minMembersKeep {
		return fmt.Errorf(
			"members.keep: %s is under %s, so a node back within its grace could not re-register",
			c.Members.Keep,
			minMembersKeep,
		)
	}
	return nil
}
