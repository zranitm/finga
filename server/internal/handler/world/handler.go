package world

import "finga/internal/handler/transport"

// Handler is the world's side of the transport: REST has none.
func Handler(w World, errs *transport.ErrorTable) transport.Handler {
	return transport.Handler{Encoders: Encoders, WS: WSRoutes(w, errs)}
}
