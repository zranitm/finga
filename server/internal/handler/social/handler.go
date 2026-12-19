package social

import "finga/internal/handler/transport"

// Handler is the social module's side of the transport: REST has none.
func Handler(s Social, chat Chat, says Says) transport.Handler {
	return transport.Handler{WS: WSRoutes(s, chat, says)}
}
