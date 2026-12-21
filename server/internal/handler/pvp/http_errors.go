package pvp

import (
	"net/http"

	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []rest.StatusRow{
	rest.Status(kernel.ErrPvpUnknownMode, http.StatusBadRequest),
	rest.Status(kernel.ErrBadPvpBuild, http.StatusBadRequest),
}
