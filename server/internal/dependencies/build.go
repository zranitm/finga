package dependencies

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/shared/host"
	"finga/internal/shared/kernel"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
)

// callRules are what the facades' calls need of the game, which the wiring knows and the facade package doesn't: the reason of the rule an error breaks, and the error a panic becomes.
var callRules = facade.Rules{ReasonOf: kernel.ReasonOf, Internal: kernel.ErrInternal}

// database says whether a module has a database of its own.
type database int

const (
	noDatabase database = iota
	withDatabase
)

// parts is what a module is built from: its part of the process, its calls, and, with a database, its pool and the
// metrics of its queries.
type parts struct {
	*host.Module
	Calls     *facade.Calls
	Pool      *pgxpool.Pool
	DBMetrics *dbxprom.Metrics
}

// build adds the module called name to h and gives fill what it is built from. Its database is opened first, which
// fails fast on one that is unreachable, then its calls, so the module's metrics register in that order.
func build[T any](
	ctx context.Context,
	h *host.Host,
	name string,
	db database,
	fill func(p parts) (T, error),
) (T, error) {
	var zero T
	m, err := h.Module(name)
	if err != nil {
		return zero, err
	}
	p := parts{Module: m}
	if db == withDatabase {
		if p.Pool, p.DBMetrics, err = m.Database(ctx); err != nil {
			return zero, err
		}
	}
	if p.Calls, err = m.Calls(callRules); err != nil {
		return zero, err
	}
	return fill(p)
}
