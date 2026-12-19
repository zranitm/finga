package jobs

import (
	"context"

	"finga/config"
	"finga/internal/application/social"
	"finga/internal/process"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
	"finga/pkg/runner"
)

// addSocial adds the social module's job: its forgotten members' retention.
func addSocial(p *process.Process, cfg config.Social, m *social.Module) error {
	const module = "social"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log, gone := p.Logger(module), cfg.Members.Policy()
	p.Task(module, rec, "member retention", func(ctx context.Context) error {
		return retention.Run(ctx, "members", gone, m.PruneMembers, metrics, log)
	}, runner.Restartable)
	return nil
}
