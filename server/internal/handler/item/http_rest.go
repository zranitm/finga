package item

import (
	"context"
	"net/http"

	"finga/internal/application/item"
	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"

	"github.com/gin-gonic/gin"
)

// rest serves an account's wardrobe over REST: client to server.
type restHandler struct {
	items Wardrobes
}

// Wardrobes is the item module as its REST routes call it.
type Wardrobes interface {
	Wardrobe(ctx context.Context, account kernel.AccountID) ([]item.Piece, error)
}

// RESTRoutes adds the module's REST routes to the API.
func RESTRoutes(items Wardrobes) rest.Routes {
	h := &restHandler{items: items}
	return func(r rest.REST) {
		r.Authed.GET("/wardrobe", h.wardrobe)
	}
}

func (h *restHandler) wardrobe(c *gin.Context) {
	pieces, err := h.items.Wardrobe(c.Request.Context(), rest.PrincipalOf(c).AccountID)
	if err != nil {
		rest.WriteError(c, err)
		return
	}
	rest.WriteJSON(c, http.StatusOK, toWardrobe(pieces))
}
