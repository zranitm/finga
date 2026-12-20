package jobs

import (
	"context"
	"time"

	"finga/internal/application/online"
	"finga/internal/startup/process"
)

// addOnline adds the players' keeper's session check, which asks the account module every interval whether each login still holds, and its drain.
func addOnline(p *process.Process, every time.Duration, k *online.Keeper) {
	const module = "players"
	p.Task(module, "session check", func(ctx context.Context) error {
		return matchEach(ctx, every, func(time.Time) { k.CheckSessions(ctx) })
	}, process.Restartable)
	p.OnDrain(k.Drain)
}
