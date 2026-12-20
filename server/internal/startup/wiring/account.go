package wiring

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	repository "finga/internal/infra/repository/account"
	"finga/internal/startup/process"
	"finga/pkg/dbx/dbxprom"
)

// buildAccount builds the account module over the database db.
func buildAccount(
	p *process.Process,
	cfg config.Config,
	db *pgxpool.Pool,
	push account.Push,
) (*account.Module, error) {
	queries, err := dbxprom.New(p.Registry(), "account")
	if err != nil {
		return nil, err
	}
	return account.New(cfg.Account, repository.New(db, queries), push)
}
