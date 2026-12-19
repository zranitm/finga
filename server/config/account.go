package config

import "time"

// Account is the account module's section of config/config.yaml; FINGA_ACCOUNT_<PATH> overrides a key.
type Account struct {
	Password Password  `mapstructure:"password"`
	Sessions Retention `mapstructure:"sessions"` // how long a session is kept once it ended, revoked or expired, and how older ones are deleted
}

// Password is the Argon2id cost of a password hash, raised as the hardware allows; a login rehashes an older one.
type Password struct {
	Time      uint32 `mapstructure:"time" validate:"min=1"`          // passes over the memory
	MemoryKiB uint32 `mapstructure:"memory_kib" validate:"min=8192"` // the memory each hash fills
	Threads   uint8  `mapstructure:"threads" validate:"min=1"`       // lanes hashed in parallel
	// Concurrent hashes at most, each holding MemoryKiB; past them a login waits up to Wait, then is refused.
	Concurrent int64         `mapstructure:"concurrent" validate:"min=1"`
	Wait       time.Duration `mapstructure:"wait" validate:"gt=0"`
}
