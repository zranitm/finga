package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildAccount adds the account module to h, over the database db.
func buildAccount(h *host.Host, rules facade.Rules, cfg config.Config, db *pgxpool.Pool) (*account.Module, error) {
	m, err := h.Module("account")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.Registry(), "account")
	if err != nil {
		return nil, err
	}
	return account.New(
		account.Deps{
			Calls:    calls,
			Logger:   m.Logger,
			Registry: m.Registry(),
			Tasks:    m,
			Config:   cfg.Account,
			Store:    repository.New(db, queries),
		},
	)
}
