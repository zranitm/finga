// Package players holds what the players' connection flows and the push package pass among themselves: players, Welcomes, deliveries and why a session ends.
package players

import "finga/internal/model/kernel"

// Player is the character a connection plays, as its party sees it.
type Player struct {
	ID    kernel.CharacterID
	Name  string
	Class string
	Level int
	HP    int
	MaxHP int
}

// EndReason is why the server ends a player's session; the handler decides what the client sees.
type EndReason string

// The reasons a session ends.
const (
	EndLoggedInElsewhere EndReason = "logged_in_elsewhere"
	EndSessionExpired    EndReason = "session_expired"
	EndServerRestart     EndReason = "server_restart"
	EndDeliveryBacklog   EndReason = "delivery_backlog" // a join held more deliveries than it may
	EndRejoinFailed      EndReason = "rejoin_failed"
)
