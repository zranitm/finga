package dependencies

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/application/account"
	"finga/internal/process"
	repository "finga/internal/repository/account"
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
