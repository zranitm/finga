package dependencies

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	"finga/internal/model/kernel"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// ErrorTable is every handler's rows: the one table that says what each of the modules' errors reads as, to the transport and to the facades' calls.
func ErrorTable() (*transport.ErrorTable, error) {
	return transport.NewErrorTable(
		handleraccount.ErrorRows,
		handlercharacter.ErrorRows,
		handleritem.ErrorRows,
		handlerpvp.ErrorRows,
		handlersocial.ErrorRows,
		handlerworld.ErrorRows,
	)
}

// CallRules are what the facades' calls need of the game, which the wiring knows and the facade package doesn't: the reason of the rule an error breaks, from errs, and the error a panic becomes.
func CallRules(errs *transport.ErrorTable) facade.Rules {
	return facade.Rules{ReasonOf: errs.ReasonOf, Internal: kernel.ErrInternal}
}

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
	rules facade.Rules,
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
	if p.Calls, err = m.Calls(rules); err != nil {
		return zero, err
	}
	return fill(p)
}
