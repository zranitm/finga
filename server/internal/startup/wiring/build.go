package wiring

import (
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	"finga/internal/handler/transport/rest"
	handlerworld "finga/internal/handler/world"
)

// StatusTable is the HTTP status of each failure the REST routes answer, over errs; the modules without REST routes declare none.
func StatusTable(errs *transport.ErrorTable) (*rest.StatusTable, error) {
	return rest.NewStatusTable(
		errs,
		handleraccount.StatusRows,
		handlercharacter.StatusRows,
		handleritem.StatusRows,
		handlerpvp.StatusRows,
	)
}

// ErrorTable is every handler's rows: the one table that says what each of the modules' errors reads as, to the transport.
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
