package account

import (
	"net/http"

	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []rest.StatusRow{
	rest.Status(kernel.ErrUnauthenticated, http.StatusUnauthorized),
	rest.Status(kernel.ErrAccountNotFound, http.StatusNotFound),
	rest.Status(kernel.ErrLoginRateLimited, http.StatusTooManyRequests),
	rest.Status(kernel.ErrBadUsername, http.StatusBadRequest),
	rest.Status(kernel.ErrBadPassword, http.StatusBadRequest),
	rest.Status(kernel.ErrBadKeyBindings, http.StatusBadRequest),
	rest.Status(kernel.ErrBadZoom, http.StatusBadRequest),
}
