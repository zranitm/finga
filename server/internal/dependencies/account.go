package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
)

// buildAccount adds the account module to h, over the database db.
func buildAccount(h *process, rules facade.Rules, cfg config.Config, db *pgxpool.Pool) (*account.Module, error) {
	m, err := h.module("account", rules)
	if err != nil {
		return nil, err
	}
	queries, err := dbxprom.New(h.registry, "account")
	if err != nil {
		return nil, err
	}
	return account.New(
		account.Deps{
			Calls:    m.Calls,
			Logger:   m.Logger,
			Registry: m.Registry(),
			Tasks:    m,
			Config:   cfg.Account,
			Store:    repository.New(db, queries),
		},
	)
}
