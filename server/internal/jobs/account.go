package jobs

import (
	"context"

	"finga/config"
	"finga/internal/application/account"
	"finga/internal/process"
	"finga/pkg/retention"
	"finga/pkg/retention/retentionprom"
	"finga/pkg/runner"
)

// addAccount adds the account module's job: its ended sessions' retention.
func addAccount(p *process.Process, cfg config.Account, m *account.Module) error {
	const module = "account"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	metrics, err := retentionprom.New(p.Registry(), module)
	if err != nil {
		return err
	}
	log, ended := p.Logger(module), cfg.Sessions.Policy()
	p.Task(module, rec, "session retention", func(ctx context.Context) error {
		return retention.Run(ctx, "sessions", ended, m.PruneSessions, metrics, log)
	}, runner.Restartable)
	return nil
}
