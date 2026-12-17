package pvp

import "finga/internal/handler/transport"

// Handler is the pvp module's side of the transport.
func Handler(queue Queue, arena Arena) transport.Handler {
	return transport.Handler{Encoders: Encoders, WS: WSRoutes(queue), REST: RESTRoutes(arena)}
}
