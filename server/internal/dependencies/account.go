package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
	"finga/pkg/facade"
)

// buildAccount adds the account module to h, over the database db.
func buildAccount(h *process, rules facade.Rules, cfg config.Config, db *pgxpool.Pool) (*account.Module, error) {
	m, err := h.module("account", rules)
	if err != nil {
		return nil, err
	}
	return account.New(m, cfg.Account, repository.New(db, m.Queries()))
}
