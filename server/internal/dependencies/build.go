package dependencies

import (
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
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
