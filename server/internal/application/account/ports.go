package account

import (
	"context"
	"time"

	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// Store is the use cases' persistence. A write that runs alone is a method of it, one statement stamped at its call; InTx is the one way to a transaction, and the use case calls it where several statements must land together.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(tx Tx) error) error
	FindByUsername(ctx context.Context, username string) (model.Credentials, error)
	// FindActiveSession finds the unrevoked session whose current or previous token has this hash.
	FindActiveSession(ctx context.Context, tokenHash []byte) (model.Session, error)
	FindSession(ctx context.Context, id kernel.SessionID) (model.Session, error)
	Settings(ctx context.Context, id kernel.AccountID) (model.Settings, error)
	// InsertAccount returns the account's created_at.
	InsertAccount(ctx context.Context, a model.NewAccount) (time.Time, error)
	UpdateSettings(ctx context.Context, id kernel.AccountID, s model.Settings) error
	// ReplacePasswordHash stores hash as the account's password hash while old is still it; otherwise nothing changes.
	ReplacePasswordHash(ctx context.Context, id kernel.AccountID, old, hash string) error
	RevokeSession(ctx context.Context, id kernel.SessionID, at time.Time) error
	// RotateSession retires the current token as the previous one; ErrNotFound when the session is not active.
	RotateSession(ctx context.Context, id kernel.SessionID, newHash []byte, at time.Time) error
	ExtendSession(ctx context.Context, id kernel.SessionID, until time.Time) error
	// DeleteEndedSessions deletes at most limit sessions that ended, revoked or expired, before before, and reports how many.
	DeleteEndedSessions(ctx context.Context, before time.Time, limit int) (int64, error)
}

// Tx is what a transaction writes, every row stamped with its time; the Store embeds it, so these also run alone, where the lock holds for one statement.
type Tx interface {
	// LockAccount takes the account's row lock, serialising logins per account.
	LockAccount(ctx context.Context, id kernel.AccountID) error
	RevokeSessions(ctx context.Context, accountID kernel.AccountID, at time.Time) error
	InsertSession(ctx context.Context, s model.Session) error
}

// Push ends the connections an address names, for the reason the event gives; it never blocks, and says whether the server held one.
type Push interface {
	Push(to kernel.Address, e Event) bool
}
