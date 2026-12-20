package transport_test

import (
	"finga/internal/application/online"
	haccount "finga/internal/handler/account"
	hitem "finga/internal/handler/item"
	hpvp "finga/internal/handler/pvp"
	hsocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	hworld "finga/internal/handler/world"
)

// newServer is the WebSocket server over every module's routes, as the wiring builds it.
func newServer(
	commands *online.Commands,
	sessions *online.Connections,
	m deps,
	opts transport.ServerOptions,
) *transport.Server {
	opts.Errors = shared()
	routes := []transport.WSRoutes{
		haccount.WSRoutes(commands),
		hitem.WSRoutes(m.Items, m.World),
		hsocial.WSRoutes(m.Social, m.Social, m.World),
		hworld.WSRoutes(m.World, shared()),
	}
	if !m.WithoutPvpRoutes {
		routes = append(routes, hpvp.WSRoutes(m.Pvp))
	}
	srv, err := transport.NewServer(sessions, opts, routes...)
	if err != nil {
		panic(err)
	}
	return srv
}
