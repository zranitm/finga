package account

import (
	application "finga/internal/application/account"
	"finga/internal/handler/transport"
)

// Handler is the account's side of the transport.
func Handler(accounts Accounts, gw *application.Commands) transport.Handler {
	return transport.Handler{Encoders: Encoders, WS: WSRoutes(gw), REST: RESTRoutes(accounts)}
}
