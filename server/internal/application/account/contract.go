package account

import model "finga/internal/model/account"

// Credentials are a username and a password, to register or to log in.
type Credentials struct {
	Username string
	Password string
}

// Account is an account as its callers see it.
type Account = model.Account

// Settings are an account's game settings.
type Settings = model.Settings

// Principal is who a session's token speaks for.
type Principal = model.Principal
