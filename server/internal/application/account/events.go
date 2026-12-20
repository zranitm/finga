package account

import (
	"finga/internal/model/kernel"
	"finga/pkg/hub"
)

// sessionsQueue bounds the session ends queued for a slow subscriber before its subscription is closed.
const sessionsQueue = 1024

// Event is what the server hears on its sessions stream: a SessionRevoked or a Revoked, each after it commits.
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

// Subscribe opens the sessions stream from now on; a newer one closes the older, as a full queue does.
func (m *Module) Subscribe() *hub.Sub[Event] { return m.sessions.Subscribe(hub.Sole) }
