package dependencies

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/load"
	"finga/pkg/configload"
	"finga/pkg/observability/logger"
	"finga/pkg/observability/metrics"
)

const buildTimeout = 30 * time.Second

// Main runs the game until SIGINT or SIGTERM (a second one kills the process), or with healthcheckArg probes the running game; it returns the process's exit code.
func Main() int {
	if slices.Equal(os.Args[1:], []string{healthcheckArg}) {
		ctx, cancel := context.WithTimeout(context.Background(), healthcheckTimeout)
		defer cancel()
		return healthcheck(ctx, os.Stderr)
	}
	return untilSignalled(func(ctx context.Context) int { return start(ctx, os.Stderr) })
}

// untilSignalled runs f until SIGINT or SIGTERM ends its context; a second signal gets the default action.
func untilSignalled(f func(ctx context.Context) int) int {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The shutdown starts only once the handler is gone, so the next signal gets the default action.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	context.AfterFunc(signalCtx, func() { stop(); cancel() })
	return f(ctx)
}

// start loads the configuration and the game data, once, and runs the game on them until ctx ends; what stops it before its logger exists goes to stderr.
func start(ctx context.Context, stderr io.Writer) int {
	cfg, err := config.Load[config.Config](config.Dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, serviceName+": invalid configuration:", err)
		return 1
	}
	data, err := load.Dir(cfg.DataDir) // checked as the server loads it, and handed to every module
	if err != nil {
		_, _ = fmt.Fprintln(stderr, serviceName+": invalid game data:", err)
		return 1
	}
	if err := Run(ctx, *cfg, data); err != nil {
		if errors.Is(err, errNoLogger) { // the rest of what stops it is logged
			_, _ = fmt.Fprintln(stderr, serviceName+":", err)
		}
		return 1
	}
	return 0
}

// Run is the game: every module in one process over cfg and data, serving until ctx ends, logging to stdout. It returns nil after a clean stop.
func Run(ctx context.Context, cfg config.Config, data *gamedata.Data) error {
	return run(ctx, os.Stdout, cfg, data, build)
}

// errNoLogger is a configuration whose log section builds no logger.
var errNoLogger = errors.New("invalid log configuration")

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
		return fmt.Errorf("%w: %w", errNoLogger, err)
	}
	log := base.With("service", serviceName)                                         // every line of the process, its modules' too, says whose it is
	for _, unknown := range configload.UnknownEnv[config.Config](config.EnvPrefix) { // warned, not refused, so a shell's own FINGA_ variables don't stop a service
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
