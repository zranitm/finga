package transport_test

import (
	haccount "finga/internal/handler/account"
	hitem "finga/internal/handler/item"
	hpvp "finga/internal/handler/pvp"
	hsocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	hworld "finga/internal/handler/world"
	"finga/internal/players"
)

// newServer is the WebSocket server over every module's routes, as the wiring builds it.
func newServer(gw *players.Commands, m deps, opts transport.ServerOptions) *transport.Server {
	opts.Entries = entries
	opts.Errors = shared()
	srv, err := transport.NewServer(
		gw,
		opts,
		haccount.WSRoutes(gw),
		hitem.WSRoutes(m.Items, m.World),
		hpvp.WSRoutes(m.Pvp),
		hsocial.WSRoutes(m.Social, gw),
		hworld.WSRoutes(m.World, shared()),
	)
	if err != nil {
		panic(err)
	}
	return srv
}
