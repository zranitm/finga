package ws_test

import (
	aeconomy "finga/internal/adapter/economy"
	"finga/internal/application/economy"
	"finga/internal/application/online"
	haccount "finga/internal/handler/account"
	heconomy "finga/internal/handler/economy"
	hpvp "finga/internal/handler/pvp"
	hsocial "finga/internal/handler/social"
	"finga/internal/handler/transport/transporttest"
	"finga/internal/handler/transport/ws"
	hworld "finga/internal/handler/world"
)

// newServer is the WebSocket server over every module's routes, as the wiring builds it.
func newServer(
	logins *online.Logins,
	sessions *online.Connections,
	m deps,
	opts ws.ServerOptions,
) *ws.Server {
	opts.Errors = transporttest.Errors()
	routes := []ws.Routes{
		haccount.WSRoutes(logins),
		heconomy.WSRoutes(
			economy.New(economy.Ports{World: aeconomy.NewWorld(m.World), Items: aeconomy.NewItems(m.Items)}),
		),
		hsocial.WSRoutes(m.Social, m.Social, m.World),
		hworld.WSRoutes(m.World, transporttest.Errors()),
	}
	if !m.WithoutPvpRoutes {
		routes = append(routes, hpvp.WSRoutes(m.Pvp))
	}
	srv, err := ws.NewServer(sessions, opts, routes...)
	if err != nil {
		panic(err)
	}
	return srv
}
