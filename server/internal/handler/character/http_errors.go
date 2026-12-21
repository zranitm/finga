package character

import (
	"net/http"

	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []rest.StatusRow{
	rest.Status(kernel.ErrUnknownClass, http.StatusBadRequest),
	rest.Status(kernel.ErrCharacterNotFound, http.StatusNotFound),
	rest.Status(kernel.ErrBadCharacterName, http.StatusBadRequest),
	rest.Status(kernel.ErrClassUnavailable, http.StatusBadRequest),
	rest.Status(kernel.ErrBadSkillBar, http.StatusBadRequest),
}
