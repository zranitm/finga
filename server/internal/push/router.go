package push

import (
	"context"
	"log/slog"
	"sync"

	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/panics"
)

// Endpoint is one connection as the router holds it: the outbox a push is written to, and how an end of its session reaches the player's session.
type Endpoint interface {
	Outbox() *Outbox
	// End ends the player's session for reason; the router never waits for it.
	End(reason model.EndReason)
	// Detached says the world holds the connection's character on no map any more: the server joins it again. It never waits for the join.
	Detached()
}

// Router is the address book of the connections on this server and the way out to them: a module's Push names a character, a connection, an account or a login session, and the router finds the connection and writes the event's message on its outbox. The players are the only writers of the book: they open a connection, claim a character and a login for it, and close it.
type Router struct {
	log    *slog.Logger
	panics *panics.Recorder
	cache  *Cache // what the world's events share between the connections they reach

	mu          sync.Mutex
	conns       map[string]Endpoint
	byCharacter map[kernel.CharacterID]string
	byAccount   map[kernel.AccountID]string
	bySession   map[kernel.SessionID]string
}

// NewRouter makes an empty address book; log hears a push that is no message, and rec a panic in the end of a session.
func NewRouter(log *slog.Logger, rec *panics.Recorder) *Router {
	return &Router{
		log:         log,
		panics:      rec,
		cache:       NewCache(),
		conns:       map[string]Endpoint{},
		byCharacter: map[kernel.CharacterID]string{},
		byAccount:   map[kernel.AccountID]string{},
		bySession:   map[kernel.SessionID]string{},
	}
}

// Open puts the connection named conn in the book.
func (r *Router) Open(conn string, e Endpoint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conns[conn] = e
}

// Close takes the connection and every name it holds out of the book.
func (r *Router) Close(conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.conns, conn)
	for id, c := range r.byCharacter {
		if c == conn {
			delete(r.byCharacter, id)
		}
	}
	for id, c := range r.byAccount {
		if c == conn {
			delete(r.byAccount, id)
		}
	}
	for id, c := range r.bySession {
		if c == conn {
			delete(r.bySession, id)
		}
	}
}

// Play makes conn the connection that plays the character, in the place of any other.
func (r *Router) Play(character kernel.CharacterID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byCharacter[character] = conn
}

// Unplay takes the character off conn, unless another connection plays them by now.
func (r *Router) Unplay(character kernel.CharacterID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byCharacter[character] == conn {
		delete(r.byCharacter, character)
	}
}

// Login makes conn the connection of the account's login session, in the place of any other.
func (r *Router) Login(account kernel.AccountID, session kernel.SessionID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byAccount[account] = conn
	r.bySession[session] = conn
}

// endpoint is the connection an address names, if the book has one.
func (r *Router) endpoint(to kernel.Address) (Endpoint, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	conn, ok := "", false
	switch {
	case isCharacter(to):
		id, _ := to.Character()
		conn, ok = r.byCharacter[id]
	case isAccount(to):
		id, _ := to.Account()
		conn, ok = r.byAccount[id]
	case isSession(to):
		id, _ := to.Session()
		conn, ok = r.bySession[id]
	default:
		conn, ok = to.Connection()
	}
	if !ok {
		return nil, false
	}
	e, ok := r.conns[conn]
	return e, ok
}

func isCharacter(a kernel.Address) bool { _, ok := a.Character(); return ok }
func isAccount(a kernel.Address) bool   { _, ok := a.Account(); return ok }
func isSession(a kernel.Address) bool   { _, ok := a.Session(); return ok }

// tell writes event on the outbox of the connection to names, as send makes its message; false when the book has none, or the event is no message.
func (r *Router) tell(to kernel.Address, event any, send func(*Outbox, any) error) bool {
	e, ok := r.endpoint(to)
	if !ok {
		return false
	}
	if err := send(e.Outbox(), event); err != nil {
		r.log.Error("a push is no message", "err", err)
		return false
	}
	return true
}

// ItemPort is the item module's way to tell a character.
type ItemPort struct{ r *Router }

// Push tells the character the item delivery; it reports whether they were connected.
func (p ItemPort) Push(to kernel.Address, d item.Delivery) bool { return p.r.tell(to, d, Item) }

// Item is the item module's Push port over the router.
func (r *Router) Item() ItemPort { return ItemPort{r} }

// PvpPort is the pvp module's way to tell a character.
type PvpPort struct{ r *Router }

// Push tells the character the pvp delivery; it reports whether they were connected.
func (p PvpPort) Push(to kernel.Address, d pvp.Delivery) bool { return p.r.tell(to, d, Pvp) }

// Pvp is the pvp module's Push port over the router.
func (r *Router) Pvp() PvpPort { return PvpPort{r} }

// SocialPort is the social module's way to tell a character.
type SocialPort struct{ r *Router }

// Push tells the character the social delivery; it reports whether they were connected.
func (p SocialPort) Push(to kernel.Address, d social.Delivery) bool { return p.r.tell(to, d, Social) }

// Social is the social module's Push port over the router.
func (r *Router) Social() SocialPort { return SocialPort{r} }

// AccountPort is the account module's way to end sessions.
type AccountPort struct{ r *Router }

// Push ends the session of the connection the address names, for the reason the event gives; it hands the end off, so the account module's revoke never waits for it, and reports whether the book had the connection.
func (p AccountPort) Push(to kernel.Address, e account.Event) bool {
	end, ok := p.r.endpoint(to)
	if !ok {
		return false
	}
	reason := model.EndSessionExpired
	if r, ok := e.(account.Revoked); ok && r.Reason == account.RevokeNewLogin {
		reason = model.EndLoggedInElsewhere
	}
	p.r.panics.Go(context.Background(), panics.FlowJob, func() { end.End(reason) }, "job", "end_session")
	return true
}

// Account is the account module's Push port over the router.
func (r *Router) Account() AccountPort { return AccountPort{r} }

// WorldPort is the world module's way to tell a connection.
type WorldPort struct{ r *Router }

// Push tells the connection a world delivery, or for a Detached says so to the player's session; it reports whether the book held the connection, and the map drops a player it did not. The delivery's event must not change after this call: the connection's writer reads it later.
func (p WorldPort) Push(to kernel.Address, d world.Delivery) bool {
	e, ok := p.r.endpoint(to)
	if !ok {
		return false
	}
	if _, detached := d.Event.(world.Detached); detached {
		e.Detached()
		return true
	}
	World(e.Outbox(), p.r.cache, model.Delivery{Tick: d.Tick, Event: d.Event, Starts: d.Starts, MapID: d.MapID})
	return true
}

// World is the world module's Push port over the router.
func (r *Router) World() WorldPort { return WorldPort{r} }
