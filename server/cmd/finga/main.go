// Command finga runs the game: every module in one process.
package main

import (
	"context"
	"os"

	"finga/config"
	"finga/internal/dependencies"
	"finga/internal/shared/gamedata/load"
	"finga/internal/shared/host"
)

func main() {
	os.Exit(host.Main("finga", func(ctx context.Context, h *host.Host, cfg config.Config) error {
		data, err := load.Dir(h.DataDir()) // checked as the server loads it, once, and handed to every module
		if err != nil {
			return err
		}
		return dependencies.Build(ctx, h, cfg, data)
	}))
}
