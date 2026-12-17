package social

import "finga/internal/handler/transport"

// Handler is the social module's side of the transport: REST has none.
func Handler(s Social, chat Chat) transport.Handler {
	return transport.Handler{Encoders: Encoders, WS: WSRoutes(s, chat)}
}
