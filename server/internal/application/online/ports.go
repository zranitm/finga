package online

import (
	"time"

	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// Book is the address book of the connections on this server: the players open a connection, claim a character and a login for it, and close it, and are the only writers. The push package, which finds a connection by a module's Push, implements it.
type Book interface {
	Open(conn string, e Endpoint)
	Close(conn string)
	Play(character kernel.CharacterID, conn string)
	Unplay(character kernel.CharacterID, conn string)
	Login(account kernel.AccountID, session kernel.SessionID, conn string)
}

// Endpoint is one connection as the book holds it: the queue a push is written to, and how an end of its session reaches the player's session.
type Endpoint interface {
	Queue() Queue
	// End ends the player's session for reason; the book never waits for it.
	End(reason model.EndReason)
	// Detached says the world holds the connection's character on no map any more: the server joins it again. It never waits for the join.
	Detached()
}

// Queue is one connection's outgoing queue: the players own one for each connection, and the push package writes into it and onto the socket.
type Queue interface {
	// MapID is the map the player's latest delivery or join named.
	MapID() string
	// Hold starts a join: deliveries are kept back until Join, and the next Snapshot may start the ticks again.
	Hold()
	// Abort ends a join that failed: nothing it held is coming.
	Abort()
	// Join sends the join's Welcome, then the held deliveries in order, and stops holding; w.Written runs once the Welcome is written to the socket, never if it isn't.
	Join(mapID string, w WelcomeParts)
	// EndSession ends the connection, sending the player what the protocol says of the reason.
	EndSession(reason model.EndReason)
	// Deliver sends a delivery with no world tick to shift, a social, pvp or item one, held during a join.
	Deliver(d model.Delivery)
	// DeliverWorld sends a world delivery, held during a join, with its tick shifted.
	DeliverWorld(d model.Delivery)
}

// WelcomeParts are what a joined player's screen starts from, after a login or a rejoin the player didn't ask for: the account's own fields and each module's part as the module left it.
type WelcomeParts struct {
	Token      string // replaces the one Hello sent; empty after a rejoin, where the client keeps its own
	Player     model.Player
	MapID      string
	ServerTime time.Time
	TickRateHz int
	Waypoints  []string // the ids of those found
	World      world.View
	Items      item.Inventory
	Pvp        *pvp.Missed // the matches missed while away; nil for none
	Written    func()      // run once the Welcome is written to the socket, never if it isn't; nil for none
}
