// Command finga runs the game: every module in one process.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"finga/config"
	"finga/internal/dependencies"
	"finga/internal/model/gamedata/load"
	"finga/pkg/observability/logger"
)

const service = "finga"

func main() {
	os.Exit(untilSignalled(func(ctx context.Context) int { return start(ctx, os.Stderr) }))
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

// start loads the configuration and the game data once and runs the game on them until ctx ends; what stops it before its logger exists goes to stderr.
func start(ctx context.Context, stderr io.Writer) int {
	cfg, err := config.Load[config.Config](config.Dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, service+": invalid configuration:", err)
		return 1
	}
	data, err := load.Dir(cfg.DataDir) // checked as the server loads it, and handed to every module
	if err != nil {
		_, _ = fmt.Fprintln(stderr, service+": invalid game data:", err)
		return 1
	}
	log, err := logger.New(os.Stdout, cfg.Log)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, service+": invalid log configuration:", err)
		return 1
	}
	if err := dependencies.Run(ctx, log, *cfg, data); err != nil { // logged by Run
		return 1
	}
	return 0
}
