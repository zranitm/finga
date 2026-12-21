package character

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []transport.StatusRow{
	transport.Status(kernel.ErrUnknownClass, http.StatusBadRequest),
	transport.Status(kernel.ErrCharacterNotFound, http.StatusNotFound),
	transport.Status(kernel.ErrBadCharacterName, http.StatusBadRequest),
	transport.Status(kernel.ErrClassUnavailable, http.StatusBadRequest),
	transport.Status(kernel.ErrBadSkillBar, http.StatusBadRequest),
}
