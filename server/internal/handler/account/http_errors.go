package account

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []transport.StatusRow{
	transport.Status(kernel.ErrUnauthenticated, http.StatusUnauthorized),
	transport.Status(kernel.ErrAccountNotFound, http.StatusNotFound),
	transport.Status(kernel.ErrLoginRateLimited, http.StatusTooManyRequests),
	transport.Status(kernel.ErrBadUsername, http.StatusBadRequest),
	transport.Status(kernel.ErrBadPassword, http.StatusBadRequest),
	transport.Status(kernel.ErrBadKeyBindings, http.StatusBadRequest),
	transport.Status(kernel.ErrBadZoom, http.StatusBadRequest),
}
