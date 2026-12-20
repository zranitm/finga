package wiring

import (
	"context"
	"log/slog"
	"time"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/startup/jobs"
	"finga/internal/startup/process"
	"finga/pkg/configload"
	"finga/pkg/observability/metrics"
)

const buildTimeout = 30 * time.Second

// Run is the game: every module in one process over cfg and data, logging to log, serving until ctx ends; it returns nil after a clean stop.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config, data *gamedata.Data) error {
	// Every line of the process, its modules' too, says whose it is.
	log = log.With("service", process.Service)
	// Warned, not refused, so a shell's own FINGA_ variables don't stop a service.
	for _, unknown := range configload.UnknownEnv[config.Config](config.EnvPrefix) {
		log.WarnContext(ctx, "an environment variable names no configuration key; ignored", "var", unknown)
	}
	p, err := process.New(cfg, log, metrics.NewRegistry(), buildVersion)
	if err != nil {
		log.ErrorContext(ctx, "startup failed", "err", err)
		return err
	}
	defer p.Close()
	buildCtx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	built, err := build(buildCtx, p, cfg, data)
	if err != nil {
		log.ErrorContext(ctx, "startup failed", "err", err)
		return err
	}
	if err := jobs.Add(p, cfg, built); err != nil {
		log.ErrorContext(ctx, "startup failed", "err", err)
		return err
	}
	log.InfoContext(ctx, "starting", "version", buildVersion)
	if err := p.Run(ctx); err != nil {
		log.ErrorContext(ctx, "stopped with an error", "err", err)
		return err
	}
	log.InfoContext(ctx, "stopped")
	return nil
}
