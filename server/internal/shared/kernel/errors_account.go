package kernel

// The account module's rules.
var (
	ErrAccountNotFound  = Declare(110002, "ACCOUNT_NOT_FOUND", StatusNotFound, "account not found")
	ErrUsernameTaken    = Declare(110003, "USERNAME_TAKEN", StatusConflict, "that username is taken")
	ErrUnauthenticated  = Declare(110001, "UNAUTHENTICATED", StatusUnauthorized, "invalid credentials or session")
	ErrLoginRateLimited = Declare(
		110004,
		"LOGIN_RATE_LIMITED",
		StatusTooManyRequests,
		"too many login attempts, try again in a minute",
	)
	ErrBadUsername = Declare(
		110005,
		"BAD_USERNAME",
		StatusBadRequest,
		"username must be 3 to 16 letters, digits or underscores",
	)
	ErrBadPassword    = Declare(110006, "BAD_PASSWORD", StatusBadRequest, "password must be 8 to 128 characters")
	ErrBadKeyBindings = Declare(
		110008,
		"BAD_KEY_BINDINGS",
		StatusBadRequest,
		"key bindings: at most 64, each action and key 1 to 32 letters or digits, no key twice, and no Enter, Esc, system or browser key",
	)
	ErrBadZoom     = Declare(110009, "BAD_ZOOM", StatusBadRequest, "zoom must be from 0 to 1")
	ErrSessionRace = Declare(110007, "SESSION_RACE", StatusConflict, "another login is in progress, try again")
	ErrBusy        = NewRule(
		"busy",
		RateLimited,
	).Retryable()
	// password hashing is at capacity; the player tries again
)
