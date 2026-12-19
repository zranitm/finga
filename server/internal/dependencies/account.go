package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/process"
	"finga/pkg/dbx/dbxprom"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/repository/account"
)

// buildAccount adds the account module to h, over the database db.
func buildAccount(h *process.Process, cfg config.Config, db *pgxpool.Pool) (*account.Module, error) {
	queries, err := dbxprom.New(h.Registry(), "account")
	if err != nil {
		return nil, err
	}
	return account.New(h, cfg.Account, repository.New(db, queries))
}
