package pvp

import (
	"context"
	"net/http"

	"finga/internal/application/pvp"
	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"

	"github.com/gin-gonic/gin"
)

// rest serves a character's arena profile, build and the boards over REST: client to server.
type restHandler struct {
	arena Arena
}

// Arena is the pvp module as its REST routes call it.
type Arena interface {
	Profile(ctx context.Context, account kernel.AccountID, id kernel.CharacterID) (pvp.Profile, error)
	SetBuild(
		ctx context.Context,
		account kernel.AccountID,
		id kernel.CharacterID,
		bar []string,
		traits map[string]string,
	) error
	Leaderboard(ctx context.Context, mode string) ([]pvp.Row, error)
}

// RESTRoutes adds the module's REST routes to the API.
func RESTRoutes(arena Arena) rest.Routes {
	h := &restHandler{arena: arena}
	return func(r rest.REST) {
		r.Authed.GET("/characters/:id/pvp", h.pvpProfile)
		r.Authed.PUT("/characters/:id/pvp-build", h.setArenaBuild)
		r.Authed.GET("/pvp/leaderboard", h.leaderboard)
	}
}

func (h *restHandler) pvpProfile(c *gin.Context) {
	id, ok := rest.CharacterParam(c)
	if !ok {
		return
	}
	p, err := h.arena.Profile(c.Request.Context(), rest.PrincipalOf(c).AccountID, id)
	if err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, toPvpProfile(p))
}

func (h *restHandler) setArenaBuild(c *gin.Context) {
	id, ok := rest.CharacterParam(c)
	if !ok {
		return
	}
	var req ArenaBuildRequest
	if rest.Decode(c, &req) != nil {
		return
	}
	b := pvp.Build{Bar: req.SkillBar, Traits: req.Traits}
	if err := h.arena.SetBuild(
		c.Request.Context(),
		rest.PrincipalOf(c).AccountID,
		id,
		b.Bar,
		b.Traits,
	); err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, toArenaBuild(b))
}

func (h *restHandler) leaderboard(c *gin.Context) {
	var q LeaderboardQuery
	if rest.DecodeQuery(c, &q) != nil {
		return
	}
	rows, err := h.arena.Leaderboard(c.Request.Context(), q.Mode)
	if err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, toLeaderboard(q.Mode, rows))
}
