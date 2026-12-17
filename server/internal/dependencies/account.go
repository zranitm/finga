package dependencies

import (
	"context"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildAccount adds the account module to h.
func buildAccount(ctx context.Context, h *host.Host, rules facade.Rules, cfg config.Config) (*account.Module, error) {
	return build(ctx, h, rules, "account", withDatabase, func(p parts) (*account.Module, error) {
		return account.New(
			account.Deps{
				Calls:    p.Calls,
				Logger:   p.Logger,
				Registry: p.Registry(),
				Tasks:    p.Module,
				Config:   cfg.Account,
				Store:    repository.NewPostgres(p.Pool, p.DBMetrics),
			},
		)
	})
}
