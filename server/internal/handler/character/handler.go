package character

import "finga/internal/handler/transport"

// Handler is the character module's side of the transport: REST alone.
func Handler(characters Characters) transport.Handler {
	return transport.Handler{REST: RESTRoutes(characters)}
}
