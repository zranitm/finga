package character

import (
	"context"
	"net/http"

	"finga/internal/application/character"
	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"

	"github.com/gin-gonic/gin"
)

// rest serves a player's characters over REST: client to server.
type restHandler struct {
	characters Characters
}

// Characters is the character module as its REST routes call it.
type Characters interface {
	List(ctx context.Context, account kernel.AccountID) ([]character.Character, error)
	Create(ctx context.Context, account kernel.AccountID, name string) (character.Character, error)
	SetSkillBar(ctx context.Context, id kernel.CharacterID, account kernel.AccountID, bar []string) error
}

// RESTRoutes adds the module's REST routes to the API.
func RESTRoutes(characters Characters) rest.Routes {
	h := &restHandler{characters: characters}
	return func(r rest.REST) {
		r.Authed.GET("/characters", h.listCharacters)
		r.Authed.POST("/characters", h.createCharacter)
		r.Authed.PUT("/characters/:id/skill-bar", h.setSkillBar)
	}
}

func (h *restHandler) listCharacters(c *gin.Context) {
	cs, err := h.characters.List(c.Request.Context(), rest.PrincipalOf(c).AccountID)
	if err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, toCharacters(cs))
}

func (h *restHandler) createCharacter(c *gin.Context) {
	var req CreateCharacterRequest
	if rest.Decode(c, &req) != nil {
		return
	}
	ch, err := h.characters.Create(c.Request.Context(), rest.PrincipalOf(c).AccountID, req.Name)
	if err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusCreated, toCharacter(ch))
}

func (h *restHandler) setSkillBar(c *gin.Context) {
	id, ok := rest.CharacterParam(c)
	if !ok {
		return
	}
	var req SkillBarRequest
	if rest.Decode(c, &req) != nil {
		return
	}
	if err := h.characters.SetSkillBar(
		c.Request.Context(),
		id,
		rest.PrincipalOf(c).AccountID,
		req.Slots,
	); err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, SkillBarResponse(req))
}
