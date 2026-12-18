package dependencies

import (
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	"finga/internal/model/kernel"
	"finga/pkg/facade"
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
