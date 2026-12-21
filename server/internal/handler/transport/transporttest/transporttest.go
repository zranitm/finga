// Package transporttest is what the transports' tests share: the error table every handler's rows build, as the wiring builds it.
package transporttest

import (
	"sync"

	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
)

// Errors is the table of every handler's rows; building it checks each sentinel has one row and each reason and code is used once.
var Errors = sync.OnceValue(func() *transport.ErrorTable {
	errs, err := transport.NewErrorTable(
		handleraccount.ErrorRows,
		handlercharacter.ErrorRows,
		handleritem.ErrorRows,
		handlerpvp.ErrorRows,
		handlersocial.ErrorRows,
		handlerworld.ErrorRows,
	)
	if err != nil {
		panic(err)
	}
	return errs
})

// Public is err as a client sees it, by every handler's rows.
func Public(err error) transport.Public { return Errors().PublicOf(err) }
