package transport

import (
	"net/http"

	"finga/internal/shared/kernel"
)

// adminFailure is an error the admin API answers with a status of its own; own is a reason only the admin API has, the error's text, and detail adds what was wrong.
type adminFailure struct {
	err    error
	status int
	own    bool
	detail bool
}

// adminFailures is the admin API's failures by the order a wrapped error is matched in; they are not the player client's failures, so testdata/errors/codes.json doesn't hold them. A rule the caller broke is 422, a module down 503 and anything else 500 beyond them (adminStatus).
var adminFailures = []adminFailure{
	{ErrAdminBadBody, http.StatusBadRequest, true, true},
	{ErrAdminBadProgress, http.StatusUnprocessableEntity, true, true},
	{ErrAdminOnline, http.StatusConflict, true, false},
	{kernel.ErrUnauthenticated, http.StatusUnauthorized, false, false},
	{kernel.ErrCharacterNotFound, http.StatusNotFound, false, false},
	{kernel.ErrBadID, http.StatusBadRequest, false, false},
}
