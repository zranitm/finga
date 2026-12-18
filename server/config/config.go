// Package config is the server's configuration, config/config.yaml: the sections every module shares, then one per module, each in its own file.
package config

import (
	"errors"
	"time"

	"finga/pkg/configload"
	"finga/pkg/dbx"
	"finga/pkg/observability/logger"
	"finga/pkg/observability/tracing"
)

// Config is config/config.yaml; FINGA_<PATH> overrides any key.
type Config struct {
	HTTP          HTTP           `mapstructure:"http"`
	Ops           OpsSection     `mapstructure:"ops"`
	Admin         AdminSection   `mapstructure:"admin"`
	ShutdownGrace time.Duration  `mapstructure:"shutdown_grace" validate:"gt=0"`
	Log           logger.Config  `mapstructure:"log"`
	Tracing       tracing.Config `mapstructure:"tracing"`
	Database      dbx.Config     `mapstructure:"database"`
	DataDir       string         `mapstructure:"data_dir" validate:"required"`
	WS            WS             `mapstructure:"ws"`
	Account       Account        `mapstructure:"account"`
	Item          Item           `mapstructure:"item"`
	World         World          `mapstructure:"world"`
	Social        Social         `mapstructure:"social"`
}

// AdminSection is the private admin API's listener (internal/handler/adminapi), off unless Enabled: it writes as any session's account, so it never faces players.
type AdminSection struct {
	Addr    string `mapstructure:"addr" validate:"required"`
	Enabled bool   `mapstructure:"enabled"`
}

// Validate checks the rules of each section that no validate tag can express.
func (c Config) Validate() error {
	return errors.Join(c.Item.Validate(), c.Social.Validate())
}

// EnvPrefix starts every environment override: database.url is FINGA_DATABASE_URL, world.tick_rate_hz FINGA_WORLD_TICK_RATE_HZ.
const EnvPrefix = "FINGA"

// Dir holds the server's configuration, relative to server/ (/app in an image).
const Dir = "config"

// OpsSection is where the process serves /healthz, /readyz and /metrics.
type OpsSection struct {
	Addr string `mapstructure:"addr" validate:"required"`
}

// Load reads the configuration of type C from dir under where the binary runs, or CONFIG_PATH, with FINGA_ overrides; a key no field names is an error.
func Load[C any](dir string) (*C, error) {
	return configload.Load[C](configload.Options{Path: configload.ResolvePath(dir), EnvPrefix: EnvPrefix, Strict: true})
}
