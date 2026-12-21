package transport

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"golang.org/x/time/rate"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
)

// Context is a message on its way: who sent it, what it says, and the context its handler's calls run under.
type Context struct {
	Session *Connection
	Message wsconn.Message
	// Ctx is the connection's, which ends with it, and the chain adds the command's operation, trace and time.
	Ctx context.Context
}

// Limit names the token bucket each connection keeps per group: the messages of a group share it. How fast it fills is
// configuration, ws.limits, by the group's name.
type Limit struct{ group string }

// The limit groups, per connection; ws.limits in config.yaml holds each one's numbers and says why.
var (
	LimitInput     = Limit{group: "input"}
	LimitAttack    = Limit{group: "attack"}
	LimitSkill     = Limit{group: "skill"}
	LimitPortal    = Limit{group: "portal"}
	LimitTeleport  = Limit{group: "teleport"}
	LimitChannels  = Limit{group: "channels"}
	LimitBosses    = Limit{group: "bosses"}
	LimitPing      = Limit{group: "ping"}
	LimitChat      = Limit{group: "chat"}
	LimitInventory = Limit{group: "inventory"}
	LimitPotion    = Limit{group: "potion"}
	LimitParty     = Limit{group: "party"}
	LimitPoints    = Limit{group: "points"}
	LimitDialog    = Limit{group: "dialog"}
	LimitPvp       = Limit{group: "pvp"}
	LimitLoot      = Limit{group: "loot"}
)

// Rates is how fast a group's messages may come: PerSecond refilling up to Burst, or PerTick, the world's tick rate
// times it, for the group that follows the world's clock.
type Rates struct {
	PerSecond float64
	Burst     int
	PerTick   float64
}

// valid says whether the rates can make a bucket.
func (r Rates) valid() bool {
	if r.PerTick > 0 {
		return r.PerSecond == 0 && r.Burst == 0
	}
	return r.PerSecond > 0 && r.Burst >= 1
}

// assumedTickRate sizes a per-tick limit until a join reports the world's rate.
const assumedTickRate = 20

// at is the rate and burst of the bucket when the world ticks hz times a second.
func (r Rates) at(hz int) (rate.Limit, int) {
	if r.PerTick == 0 {
		return rate.Limit(r.PerSecond), r.Burst
	}
	if hz <= 0 {
		hz = assumedTickRate
	}
	n := r.PerTick * float64(hz)
	return rate.Limit(n), int(math.Ceil(n))
}

// WSRoutes registers a module's client messages on a Server, each by Handle.
type WSRoutes func(*Server)

// Queue is where a message waits for its turn: commands and actions each run in order on a goroutine of their own, so a command waiting on a module never holds an action.
type Queue int

// The queues; the zero value is none, so a route that names none is refused.
const (
	Commands Queue = iota + 1
	Actions
)

// Handler is a message's handler as the middleware see it: the answer to send, or the error that is answered instead.
type Handler func(*Context) (*clientv1.Response, error)

// Middleware wraps a Handler in a step that runs around it.
type Middleware func(Handler) Handler

// Stack is the middleware a route runs through; the first listed runs outermost.
type Stack []Middleware

// around is h wrapped in every step of s.
func (s Stack) around(h Handler) Handler {
	for _, m := range slices.Backward(s) {
		h = m(h)
	}
	return h
}

// Route is what a message's route says of how it is run: its queue, its limit group, and the stack its handler runs
// through (a hot action that only queues work, as an input or an attack, opens no trace, so it takes Server.Hot).
type Route struct {
	Queue Queue
	Limit Limit
	Use   Stack
}

// route is a registered message: its Route and the call of its typed handler, wrapped once in its stack.
type route struct {
	Route
	call Handler
}

// The messages the transport itself takes: Hello opens a connection, and Ping is answered by the read loop.
const (
	helloType = "Hello"
	pingType  = "Ping"
)

// Handle routes the message type msgType to fn as r says; a second route for a type, Ping, which the read loop answers,
// and a route with no queue, no stack or, but for Hello, no limit are recorded as errors, which NewServer returns.
func (h *Server) Handle[T any](msgType string, fn func(*Context, T) (*clientv1.Response, error), r Route) {
	switch {
	case msgType == pingType:
		h.errs = append(h.errs, errors.New("transport: the read loop answers Ping itself, so it takes no route"))
		return
	case h.routes[msgType].call != nil:
		h.errs = append(h.errs, fmt.Errorf("transport: a second route for the message %s", msgType))
		return
	case r.Queue != Commands && r.Queue != Actions:
		h.errs = append(h.errs, fmt.Errorf("transport: the route for %s names no queue", msgType))
		return
	case len(r.Use) == 0:
		h.errs = append(h.errs, fmt.Errorf("transport: the route for %s names no middleware stack", msgType))
		return
	case r.Limit == (Limit{}) && msgType != helloType:
		h.errs = append(h.errs, fmt.Errorf("transport: the route for %s names no limit", msgType))
		return
	}
	if r.Limit != (Limit{}) {
		h.needRates(r.Limit)
	}
	call := func(c *Context) (*clientv1.Response, error) {
		in, ok := c.Message.Data.(T)
		if !ok {
			var want T
			return nil, fmt.Errorf("transport: %s carries %T, want %T", msgType, c.Message.Data, want)
		}
		return fn(c, in)
	}
	h.routes[msgType] = route{r, r.Use.around(call)}
}

// spanPrefix starts the name of a command's span: ws.Hello.
const spanPrefix = "ws."

// EntryPoint reports whether a root span of this name starts a trace that is kept: any /api route's, and any command's
// ws.<Type>; the routes that open no trace open no such span.
func EntryPoint(span string) bool {
	if _, path, ok := strings.Cut(span, " "); ok && strings.HasPrefix(path, "/api/") {
		return true
	}
	return strings.HasPrefix(span, spanPrefix)
}
