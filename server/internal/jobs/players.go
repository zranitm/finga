package jobs

import (
	"context"
	"time"

	"finga/internal/players"
	"finga/internal/process"
)

// addPlayers adds the players' keeper's session check, which asks the account module every interval whether each login still holds, and its drain.
func addPlayers(p *process.Process, every time.Duration, k *players.Keeper) {
	const module = "players"
	p.Task(module, "session check", func(ctx context.Context) error {
		return matchEach(ctx, every, func(time.Time) { k.CheckSessions(ctx) })
	}, process.Restartable)
	p.OnDrain(k.Drain)
}
