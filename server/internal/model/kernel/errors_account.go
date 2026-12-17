package kernel

// The account module's rules.
var (
	ErrAccountNotFound  = NewRule("account not found")
	ErrUsernameTaken    = NewRule("that username is taken")
	ErrUnauthenticated  = NewRule("invalid credentials or session")
	ErrLoginRateLimited = NewRule("too many login attempts, try again in a minute")
	ErrBadUsername      = NewRule("username must be 3 to 16 letters, digits or underscores")
	ErrBadPassword      = NewRule("password must be 8 to 128 characters")
	ErrBadKeyBindings   = NewRule(
		"key bindings: at most 64, each action and key 1 to 32 letters or digits, no key twice, and no enter, esc, system or browser key",
	)
	ErrBadZoom     = NewRule("zoom must be from 0 to 1")
	ErrSessionRace = NewRule("another login is in progress, try again")
	ErrBusy        = NewRule("busy").Retryable()
	// password hashing is at capacity; the player tries again
)
