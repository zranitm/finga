// Package players holds what the players' connection flows pass among themselves: players, presences, joins, Welcomes, and the world's, social's and sessions' events.
package players

import (
	"reflect"
	"time"

	"finga/internal/model/kernel"
)

// Player is the character a connection plays, as its party sees it.
type Player struct {
	ID    kernel.CharacterID
	Name  string
	Class string
	Level int
	HP    int
	MaxHP int
}

// Presence is a connected player: its character and the connection it joined through; every world command carries it.
type Presence struct {
	Character  kernel.CharacterID
	Connection string
}

// Actor is who acts on items: the account scopes idempotency keys, the character owns the items.
type Actor struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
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
	EndWelcomeFailed     EndReason = "welcome_failed"    // a module's part of the Welcome was missing
	EndTickRateChanged   EndReason = "tick_rate_changed" // a rejoin found the world at another rate, which the client learns from a new Welcome
)

// Joined is a player the world has joined, and on which map: what the connection flows need of the join, and the world's own view of it, which the world's handler reads for the Welcome.
type Joined struct {
	Player     Player
	MapID      string
	TickRateHz int    // the world's ticks per second
	JoinSeq    uint64 // rises with each join, so the character's later login has the higher one
	Waypoints  []string
	View       any // the world's own view of the character, as it joined
}

// Welcome is what a joined player's screen starts from, after a login or a rejoin the player didn't ask for. Each module's handler fills its part from what the module sent, which the connection flows hold without reading.
type Welcome struct {
	Token      string // replaces the one Hello sent; empty after a rejoin, where the client keeps its own
	Player     Player
	MapID      string
	ServerTime time.Time
	TickRateHz int
	Waypoints  []string // the ids of those found
	Parts      Parts    // each module's own part: the world's view of the character as it joined, the item module's inventory, the pvp module's missed matches
	Written    func()   // run once the Welcome is written to the socket, never if it isn't; nil for none
}

// Parts are the modules' own parts of a Welcome, one value to a type, which each module's handler reads by that type.
type Parts map[reflect.Type]any

// Put adds a module's part, as the type it is; a nil part adds nothing.
func Put(p *Parts, part any) {
	if part == nil {
		return
	}
	if *p == nil {
		*p = Parts{}
	}
	(*p)[reflect.TypeOf(part)] = part
}

// Of is the part of type T, and whether the Welcome has one.
func (p Parts) Of[T any]() (T, bool) {
	v, ok := p[reflect.TypeFor[T]()].(T)
	return v, ok
}

// MissedMatches are the matches the Welcome tells of, which are marked told once it is written.
type MissedMatches struct {
	Told    []kernel.MatchID
	Details any // the pvp module's own account of them
}
