package dependencies

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/pkg/configload"
	"finga/pkg/observability/logger"
	"finga/pkg/observability/metrics"
)

const buildTimeout = 30 * time.Second

// Run is the game: every module in one process over cfg and data, serving until ctx ends, logging to stdout. It returns nil after a clean stop.
func Run(ctx context.Context, cfg config.Config, data *gamedata.Data) error {
	return run(ctx, os.Stdout, cfg, data, build)
}

// ErrNoLogger is a configuration whose log section builds no logger.
var ErrNoLogger = errors.New("invalid log configuration")

// run is Run with the game's composition and its log's destination chosen: it makes the process, builds the modules, serves, and closes what it opened, last first.
func run(
	ctx context.Context,
	out io.Writer,
	cfg config.Config,
	data *gamedata.Data,
	compose func(ctx context.Context, p *process, cfg config.Config, data *gamedata.Data) error,
) error {
	base, err := logger.New(out, cfg.Log)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoLogger, err)
	}
	// Every line of the process, its modules' too, says whose it is.
	log := base.With("service", serviceName)
	// Warned, not refused, so a shell's own FINGA_ variables don't stop a service.
	for _, unknown := range configload.UnknownEnv[config.Config](config.EnvPrefix) {
		log.WarnContext(ctx, "an environment variable names no configuration key; ignored", "var", unknown)
	}
	p, err := newProcess(cfg, log, metrics.NewRegistry())
	if err != nil {
		log.ErrorContext(ctx, "startup failed", "err", err)
		return err
	}
	defer p.close()
	buildCtx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	if err := compose(buildCtx, p, cfg, data); err != nil {
		log.ErrorContext(ctx, "startup failed", "err", err)
		return err
	}
	log.InfoContext(ctx, "starting", "version", buildVersion)
	if err := p.run(ctx); err != nil {
		log.ErrorContext(ctx, "stopped with an error", "err", err)
		return err
	}
	log.InfoContext(ctx, "stopped")
	return nil
}
