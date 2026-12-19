package transport_test

import (
	haccount "finga/internal/handler/account"
	hitem "finga/internal/handler/item"
	hpvp "finga/internal/handler/pvp"
	hsocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	hworld "finga/internal/handler/world"
	"finga/internal/players"
	pushaccount "finga/internal/push/account"
	pushitem "finga/internal/push/item"
	pushpvp "finga/internal/push/pvp"
	pushworld "finga/internal/push/world"
	"finga/internal/wire"
)

// allWelcomes are the sections of the Welcome of every module, as the wiring registers them.
func allWelcomes() *wire.Welcomes {
	welcomes := wire.NewWelcomes()
	pushaccount.Welcome(welcomes)
	pushitem.Welcome(welcomes)
	pushpvp.Welcome(welcomes)
	pushworld.Welcome(welcomes)
	return welcomes
}

// newServer is the WebSocket server over every module's routes and Welcome sections, as the wiring builds it.
func newServer(gw *players.Commands, m deps, opts transport.ServerOptions) *transport.Server {
	opts.Entries = entries
	opts.Errors = shared()
	routes := []transport.Routes{
		haccount.WSRoutes(gw),
		hitem.WSRoutes(m.Items, m.World),
		hsocial.WSRoutes(m.Social, gw),
		hworld.WSRoutes(m.World, shared()),
	}
	if !m.WithoutPvpRoutes {
		routes = append(routes, hpvp.WSRoutes(m.Pvp))
	}
	srv, err := transport.NewServer(gw, opts, allWelcomes(), routes...)
	if err != nil {
		panic(err)
	}
	return srv
}
