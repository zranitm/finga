package push

import (
	"context"
	"log/slog"
	"sync"

	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/online"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/infra/push/message"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/panics"
)

// Router is the address book of the connections on this server and the way out to them: a module's Push names a character, a connection, an account or a login session, and the router finds the connection and writes the event's message on its outbox. The players are the only writers of the book: they open a connection, claim a character and a login for it, and close it.
type Router struct {
	log    *slog.Logger
	panics *panics.Recorder

	mu          sync.RWMutex // pushes only read, so the maps' loops do not wait on each other
	conns       map[string]*entry
	byCharacter map[kernel.CharacterID]string
	byAccount   map[kernel.AccountID]string
	bySession   map[kernel.SessionID]string
}

// entry is a connection and the names it was given, so a close takes out those and scans no book.
type entry struct {
	end        online.Endpoint
	characters []kernel.CharacterID
	accounts   []kernel.AccountID
	sessions   []kernel.SessionID
}

// NewRouter makes an empty address book; log hears a push that is no message, and rec a panic in the end of a session.
func NewRouter(log *slog.Logger, rec *panics.Recorder) *Router {
	return &Router{
		log:         log,
		panics:      rec,
		conns:       map[string]*entry{},
		byCharacter: map[kernel.CharacterID]string{},
		byAccount:   map[kernel.AccountID]string{},
		bySession:   map[kernel.SessionID]string{},
	}
}

// Open puts the connection named conn in the book.
func (r *Router) Open(conn string, e online.Endpoint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conns[conn] = &entry{end: e}
}

// Close takes the connection and the names it holds out of the book; a name a newer connection took stays with it.
func (r *Router) Close(conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.conns[conn]
	if !ok {
		return
	}
	delete(r.conns, conn)
	for _, id := range e.characters {
		if r.byCharacter[id] == conn {
			delete(r.byCharacter, id)
		}
	}
	for _, id := range e.accounts {
		if r.byAccount[id] == conn {
			delete(r.byAccount, id)
		}
	}
	for _, id := range e.sessions {
		if r.bySession[id] == conn {
			delete(r.bySession, id)
		}
	}
}

// Play makes conn the connection that plays the character, in the place of any other.
func (r *Router) Play(character kernel.CharacterID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byCharacter[character] = conn
	if e, ok := r.conns[conn]; ok {
		e.characters = append(e.characters, character)
	}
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
	if e, ok := r.conns[conn]; ok {
		e.accounts = append(e.accounts, account)
		e.sessions = append(e.sessions, session)
	}
}

// endpoint is the connection an address names, if the book has one.
func (r *Router) endpoint(to kernel.Address) (online.Endpoint, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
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
	if !ok {
		return nil, false
	}
	return e.end, true
}

func isCharacter(a kernel.Address) bool { _, ok := a.Character(); return ok }
func isAccount(a kernel.Address) bool   { _, ok := a.Account(); return ok }
func isSession(a kernel.Address) bool   { _, ok := a.Session(); return ok }

// tell writes event on the outbox of the connection to names, as send makes its message; false when the book has none, or the event is no message.
func (r *Router) tell(to kernel.Address, event any, send func(online.Queue, any) error) bool {
	e, ok := r.endpoint(to)
	if !ok {
		return false
	}
	if err := send(e.Queue(), event); err != nil {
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

// WorldPort is the world module's way to tell a connection; its cache shares what a map event's deliveries have in common among the connections they reach.
type WorldPort struct {
	r     *Router
	cache *message.Cache
}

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
	World(e.Queue(), p.cache, model.Delivery{Tick: d.Tick, Event: d.Event, Starts: d.Starts, MapID: d.MapID})
	return true
}

// World is the world module's Push port over the router, sharing what a map event's deliveries have in common through cache: the one that builds the module owns it, so every connection a map's event reaches draws on the same.
func (r *Router) World(cache *message.Cache) WorldPort { return WorldPort{r: r, cache: cache} }
