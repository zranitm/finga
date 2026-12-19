package jobs

import (
	"context"
	"log/slog"
	"time"

	"finga/internal/application/social"
	"finga/internal/process"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
)

const (
	// memberKeep is how long a member offline and in no party stays known: a late Online from an older join is refused by its join number, and the world's report of a character that lands before their login is kept for it.
	memberKeep = time.Minute
	// memberSweepEvery is how often the members past memberKeep are forgotten.
	memberSweepEvery = time.Minute
)

// memberStore is what the job asks of social: the module's PruneMembers.
type memberStore interface {
	PruneMembers(ctx context.Context, before time.Time) (int64, error)
}

// addSocial adds the social module's job: the forgetting of its members offline and in no party.
func addSocial(p *process.Process, m *social.Module) error {
	const module = "social"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log := p.Logger(module)
	p.Task(module, rec, "member retention", func(ctx context.Context) error {
		return forgetMembers(ctx, m, metrics, log)
	}, process.Restartable)
	return nil
}

// forgetMembers forgets the members past memberKeep now and every memberSweepEvery until ctx ends; a failed sweep is logged and the next tries again.
func forgetMembers(ctx context.Context, m memberStore, metrics retention.Observer, log *slog.Logger) error {
	t := time.NewTicker(memberSweepEvery)
	defer t.Stop()
	for {
		n, err := m.PruneMembers(ctx, time.Now().Add(-memberKeep))
		metrics.Deleted("members", n)
		switch {
		case err != nil && ctx.Err() == nil:
			log.WarnContext(ctx, "member retention failed", "err", err)
		case n > 0:
			log.InfoContext(ctx, "members forgotten", "deleted", n)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
