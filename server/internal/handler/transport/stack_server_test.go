package transport_test

import (
	adapter "finga/internal/adapter/players"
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
	routes := []transport.Routes{
		haccount.WSRoutes(gw),
		hitem.WSRoutes(m.Items, m.World),
		hsocial.WSRoutes(
			m.Social,
			adapter.NewSocial(m.Social, m.Logger, nil),
			adapter.NewWorld(m.World, m.Logger, nil),
		),
		hworld.WSRoutes(m.World, shared()),
	}
	if !m.WithoutPvpRoutes {
		routes = append(routes, hpvp.WSRoutes(m.Pvp))
	}
	srv, err := transport.NewServer(gw, opts, routes...)
	if err != nil {
		panic(err)
	}
	return srv
}
