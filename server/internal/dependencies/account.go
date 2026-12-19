package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
)

// buildAccount adds the account module to h, over the database db.
func buildAccount(h *process, cfg config.Config, db *pgxpool.Pool) (*account.Module, error) {
	m, err := h.module("account")
	if err != nil {
		return nil, err
	}
	return account.New(m, cfg.Account, repository.New(db, m.Queries()))
}
