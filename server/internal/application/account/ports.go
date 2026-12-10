package account

import (
	"context"
	"time"

	model "finga/internal/model/account"
	"finga/internal/shared/kernel"
)

// Store is the use cases' persistence: reads and single-statement writes go straight to the pool, InTx only where several statements must land together.
type Store interface {
	InTx(ctx context.Context, fn func(uow UnitOfWork) error) error
	// Accounts and Sessions are the single-statement writes bound to the pool, each stamped at this call.
	Accounts() AccountWrites
	Sessions() SessionWrites
	FindByUsername(ctx context.Context, username string) (model.Credentials, error)
	// FindActiveSession finds the unrevoked session whose current or previous token has this hash.
	FindActiveSession(ctx context.Context, tokenHash []byte) (model.Session, error)
	FindSession(ctx context.Context, id kernel.SessionID) (model.Session, error)
	Settings(ctx context.Context, id kernel.AccountID) (model.Settings, error)
}

// UnitOfWork is every repository bound to one transaction.
type UnitOfWork interface {
	Accounts() Repository
	Sessions() SessionRepository
}

// AccountWrites are the accounts table's writes that are one statement each.
type AccountWrites interface {
	// Insert returns the account's created_at.
	Insert(ctx context.Context, a model.NewAccount) (time.Time, error)
	UpdateSettings(ctx context.Context, id kernel.AccountID, s model.Settings) error
	// ReplaceHash stores hash as the account's password hash while old is still it; otherwise nothing changes.
	ReplaceHash(ctx context.Context, id kernel.AccountID, old, hash string) error
}

// Repository writes the accounts table.
type Repository interface {
	AccountWrites
	// Lock takes the account's row lock, serialising logins per account.
	Lock(ctx context.Context, id kernel.AccountID) error
}

// SessionWrites are the sessions table's writes that are one statement each.
type SessionWrites interface {
	RevokeAll(ctx context.Context, accountID kernel.AccountID, at time.Time) error
	Revoke(ctx context.Context, id kernel.SessionID, at time.Time) error
	// Rotate retires the current token as the previous one; ErrNotFound when the session is not active.
	Rotate(ctx context.Context, id kernel.SessionID, newHash []byte, at time.Time) error
	Extend(ctx context.Context, id kernel.SessionID, until time.Time) error
	// DeleteEnded deletes at most limit sessions that ended, revoked or expired, before before, and reports how many.
	DeleteEnded(ctx context.Context, before time.Time, limit int) (int64, error)
}

// SessionRepository writes the sessions table.
type SessionRepository interface {
	SessionWrites
	Insert(ctx context.Context, s model.Session) error
	// Lock reads the session and holds its row until the transaction ends.
	Lock(ctx context.Context, id kernel.SessionID) (model.Session, error)
	ConsumePrevious(ctx context.Context, id kernel.SessionID) error
}

// Notifier hears of ended sessions, after they commit, so their connections close; it must not block.
type Notifier interface {
	SessionRevoked(ctx context.Context, sessionID kernel.SessionID, reason string)
	AccountRevoked(ctx context.Context, accountID kernel.AccountID, reason string)
}
