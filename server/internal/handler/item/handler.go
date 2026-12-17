package item

import "finga/internal/handler/transport"

// Handler is the item module's side of the transport; holds says which items an open trade has offered.
func Handler(items Items, wardrobes Wardrobes, holds Holds) transport.Handler {
	return transport.Handler{Encoders: Encoders, WS: WSRoutes(items, holds), REST: RESTRoutes(wardrobes)}
}
