package rest_test

import (
	"github.com/gin-gonic/gin"

	"finga/internal/handler/transport/transporttest"

	haccount "finga/internal/handler/account"
	hcharacter "finga/internal/handler/character"
	hitem "finga/internal/handler/item"
	hpvp "finga/internal/handler/pvp"
	"finga/internal/handler/transport/rest"
)

// restModules are the modules the REST routes call.
type restModules struct {
	Accounts   haccount.Accounts
	Characters hcharacter.Characters
	Wardrobes  hitem.Wardrobes
	Arena      hpvp.Arena
}

// mountREST serves the whole REST API on e, each module's routes on the transport, and a stand-in WebSocket, as the wiring does.
func mountREST(e *gin.Engine, d rest.Options, m restModules) {
	d.Errors, d.Statuses = transporttest.Errors(), statuses()
	rest.Mount(
		e,
		d,
		named("ws"),
		haccount.RESTRoutes(m.Accounts),
		hcharacter.RESTRoutes(m.Characters),
		hitem.RESTRoutes(m.Wardrobes),
		hpvp.RESTRoutes(m.Arena),
	)
}
