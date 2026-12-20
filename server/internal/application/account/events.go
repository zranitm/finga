package account

import "finga/internal/model/kernel"

// Event is what the module pushes when sessions end: a SessionRevoked or a Revoked, each after it commits.
//
//sumtype:decl
type Event interface{ sessionEvent() }

// SessionRevoked is one ended session: the server closes its connection.
type SessionRevoked struct {
	Session kernel.SessionID
	Reason  RevokeReason
}

// Revoked is every session of an account ended at once.
type Revoked struct {
	Account kernel.AccountID
	Reason  RevokeReason
}

func (SessionRevoked) sessionEvent() {}
func (Revoked) sessionEvent()        {}

// RevokeReason is why sessions ended, which the player is told.
type RevokeReason int

// The reasons a session ends.
const (
	RevokeUnspecified RevokeReason = iota // the zero: a reason the contract has no name for
	RevokeTokenReuse                      // a rotated-out token came back: someone else may hold it
	RevokeLogout
	RevokeNewLogin // the account logged in elsewhere
)
