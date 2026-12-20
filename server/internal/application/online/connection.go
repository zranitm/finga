package online

import (
	"context"
	"sync/atomic"

	"golang.org/x/sync/semaphore"

	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/infra/push"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// Connection is one connection's state from Open to Remove; its first join sets its identity.
type Connection struct {
	connID   string
	outbox   *push.Outbox
	registry *Connections // where a detach has it rejoin
	// ctx ends at Remove, so a rejoin in flight stops.
	ctx       context.Context
	cancel    context.CancelFunc
	isActive  atomic.Bool
	elsewhere atomic.Bool   // an End said the character logged in elsewhere: its connection is a drop, whatever login's end comes after
	loggedOut atomic.Bool   // an End was the login's: a logout, never a drop
	tickRate  atomic.Int32  // the world's ticks a second, from the latest join; 0 before one
	joinSeq   atomic.Uint64 // the world's sequence of the latest join, which social orders logins by
	rejoin    atomic.Bool   // a rejoin is waiting to start, so another asked for meanwhile is the same one

	// who the session plays: set whole by a join, never changed in place, so reading it takes no lock
	id     atomic.Pointer[identity]
	closed bool // under the registry's lock: a rejoin finishing after Remove leaves again

	social *semaphore.Weighted // one call at a time tells the social module of the player: a registration or the close's Offline
}

// identity is who a session plays; a join replaces it whole.
type identity struct {
	account   kernel.AccountID
	sessionID kernel.SessionID
	character model.Player
}

// who is the session's identity; zero until a join begins.
func (s *Connection) who() identity {
	if p := s.id.Load(); p != nil {
		return *p
	}
	return identity{}
}

// TickRateHz is the world's ticks a second as the latest join reported them, 0 before a join.
func (s *Connection) TickRateHz() int { return int(s.tickRate.Load()) }

// ConnID names the session's connection.
func (s *Connection) ConnID() string { return s.connID }

// Character is the character the session plays; zero until a join claims one.
func (s *Connection) Character() kernel.CharacterID { return s.who().character.ID }

// Player is the character as its party sees it, once a join finished.
func (s *Connection) Player() model.Player { return s.who().character }

// LoginSession is the login session the player's token belongs to.
func (s *Connection) LoginSession() kernel.SessionID { return s.who().sessionID }

// Active reports whether a join finished: the player is on its map.
func (s *Connection) Active() bool { return s.isActive.Load() }

func (s *Connection) setActive() { s.isActive.Store(true) }

// End ends the player's session; the first End wins. The login's expiry is a logout unless the session already ended for the character's login elsewhere, whose newer connection took the character on: the older one's logout would then take them off their map and forfeit their match.
func (s *Connection) End(reason model.EndReason) {
	switch reason {
	case model.EndLoggedInElsewhere:
		s.elsewhere.Store(true)
	case model.EndSessionExpired:
		if !s.elsewhere.Load() {
			s.loggedOut.Store(true)
		}
	}
	s.finish(reason)
}

// finish ends the connection with the reason, sending the player what the protocol says of it.
func (s *Connection) finish(reason model.EndReason) { s.outbox.Finish(push.Ending(reason)) }

// LoggedOut reports whether the session ended as its login did, by a logout or the login's expiry, which forfeits a match at once; any other end, or a connection closing, is a drop.
func (s *Connection) LoggedOut() bool { return s.loggedOut.Load() }

// Outbox is where the connection's pushes are written.
func (s *Connection) Outbox() *push.Outbox { return s.outbox }

// Detached has the world join s again: it holds the character on no map any more.
func (s *Connection) Detached() { s.registry.Rejoin(s) }

var _ push.Endpoint = (*Connection)(nil)

// Presence is the player and its connection; every world command carries it.
func (s *Connection) Presence() world.Presence {
	return world.Presence{Character: s.Character(), Conn: s.connID}
}

// Actor is who acts on items.
func (s *Connection) Actor() item.Actor {
	who := s.who()
	return item.Actor{Account: who.account, Character: who.character.ID}
}

func (s *Connection) mapID() string { return s.outbox.MapID() }
