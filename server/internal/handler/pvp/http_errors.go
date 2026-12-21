package pvp

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []transport.StatusRow{
	transport.Status(kernel.ErrPvpUnknownMode, http.StatusBadRequest),
	transport.Status(kernel.ErrBadPvpBuild, http.StatusBadRequest),
}
