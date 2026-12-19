package account

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the account module's failures as a client reads them: the code, name, status and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Reuse(kernel.ErrHelloRejected, "hello_rejected", unauthenticated),
	transport.Declare(
		kernel.ErrAccountNotFound,
		110002,
		"ACCOUNT_NOT_FOUND",
		http.StatusNotFound,
		"account not found",
	),
	transport.Declare(
		kernel.ErrUsernameTaken,
		110003,
		"USERNAME_TAKEN",
		http.StatusConflict,
		"that username is taken",
	),
	transport.Reuse(kernel.ErrUnauthenticated, "unauthenticated", unauthenticated),
	transport.Declare(
		kernel.ErrLoginRateLimited,
		110004,
		"LOGIN_RATE_LIMITED",
		http.StatusTooManyRequests,
		"too many login attempts, try again in a minute",
	),
	transport.Declare(
		kernel.ErrBadUsername,
		110005,
		"BAD_USERNAME",
		http.StatusBadRequest,
		"username must be 3 to 16 letters, digits or underscores",
	),
	transport.Declare(
		kernel.ErrBadPassword,
		110006,
		"BAD_PASSWORD",
		http.StatusBadRequest,
		"password must be 8 to 128 characters",
	),
	transport.Declare(
		kernel.ErrBadKeyBindings,
		110008,
		"BAD_KEY_BINDINGS",
		http.StatusBadRequest,
		"key bindings: at most 64, each action and key 1 to 32 letters or digits, no key twice, and no Enter, Esc, system or browser key",
	),
	transport.Declare(kernel.ErrBadZoom, 110009, "BAD_ZOOM", http.StatusBadRequest, "zoom must be from 0 to 1"),
	transport.Declare(
		kernel.ErrSessionRace,
		110007,
		"SESSION_RACE",
		http.StatusConflict,
		"another login is in progress, try again",
	),
	transport.Reuse(kernel.ErrBusy, "busy", transport.RateLimited),
}

// unauthenticated is what a bad token, a wrong password and a character that isn't the account's all read as.
var unauthenticated = transport.NewPublic(
	110001,
	"UNAUTHENTICATED",
	http.StatusUnauthorized,
	"invalid credentials or session",
)
