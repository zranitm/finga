package jobs

import (
	"context"
	"time"

	"finga/internal/application/social"
	"finga/internal/startup/process"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
)

const (
	// memberKeep is how long a member offline and in no party stays known: a late Online from an older join is refused by its join number, and the world's report of a character that lands before their login is kept for it.
	memberKeep = time.Minute
	// memberSweepEvery is how often the members past memberKeep are forgotten.
	memberSweepEvery = time.Minute
)

// addSocial adds the social module's job: the forgetting of its members offline and in no party.
func addSocial(p *process.Process, m *social.Module) error {
	const module = "social"
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log, gone := p.Logger(module), retention.Policy{Keep: memberKeep, Every: memberSweepEvery}
	prune := func(ctx context.Context, before time.Time, _ int) (int64, error) { return m.PruneMembers(ctx, before) }
	p.Task(module, "member retention", func(ctx context.Context) error {
		return retention.Run(ctx, "members", gone, prune, metrics, log)
	}, process.Restartable)
	return nil
}
