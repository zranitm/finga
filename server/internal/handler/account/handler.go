package account

import (
	"finga/internal/handler/transport"
	"finga/internal/players"
)

// Handler is the account's side of the transport.
func Handler(accounts Accounts, gw *players.Commands) transport.Handler {
	return transport.Handler{WS: WSRoutes(gw), REST: RESTRoutes(accounts)}
}
