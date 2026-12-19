package transport

import (
	"errors"
	"strings"
	"sync"
)

// spanPrefix starts the name of a command's span: ws.Hello.
const spanPrefix = "ws."

// lane is how a message reaches its handler: the goroutine it runs on and what runs before it.
type lane int

// The lanes; the zero value is none, so a route without a policy is refused.
const (
	laneCommand lane = iota + 1 // limited, then the command goroutine
	laneAction                  // limited, then the action goroutine
	laneOpening                 // the command goroutine, not limited, not joined: Hello
	laneDirect                  // limited and answered by the read loop itself: Ping
)

// Answer is how a message's handler answers: with a response always, only on failure, or never.
type Answer int

// The answer styles; the zero value is none, so a policy that names none is refused.
const (
	Responds        Answer = iota + 1 // Respond: the result, or the failure
	RespondsOnError                   // RespondOnError: only a failure; a success needs no answer
	Logs                              // Logged: nothing is answered; a failure is logged
)

// Sampling is whether a command's traces are kept: each answers after calls across modules; the rest only queue work.
type Sampling bool

// Whether a command's trace is kept.
const (
	Sampled   Sampling = true
	Unsampled Sampling = false
)

// Policy is what a message's route says of how it is run: its lane, its limit group, how it answers and whether its
// traces are kept. A module's handler gives each of its routes one, beside the route; the zero Policy is refused.
type Policy struct {
	lane     lane
	limit    Limit
	answer   Answer
	sampling Sampling
}

// Command is a rate-limited command's policy; the limit runs on the read loop so a flood never fills the queue.
func Command(l Limit, a Answer, s Sampling) Policy {
	return Policy{lane: laneCommand, limit: l, answer: a, sampling: s}
}

// Action is a rate-limited action's policy: a command's, on the action goroutine.
func Action(l Limit, a Answer, s Sampling) Policy {
	return Policy{lane: laneAction, limit: l, answer: a, sampling: s}
}

// Opening is the policy of Hello, the first message, which is queued and answers itself.
func Opening(s Sampling) Policy { return Policy{lane: laneOpening, sampling: s} }

// Direct is the policy of a message the read loop answers itself, behind its limit.
func Direct(l Limit) Policy { return Policy{lane: laneDirect, limit: l} }

// chain is the steps of a message under p, in the order its lane has always run them. A group no ws.limits row names,
// the empty one of a policy built with no limit among them, fails the build in limited.
func (h *Receiver) chain(p Policy) ([]Step, error) {
	switch p.lane {
	case laneOpening:
		return []Step{h.Queued, h.Measured, h.Traced}, nil
	case laneDirect:
		return []Step{h.limited(p.limit)}, nil
	case laneCommand, laneAction:
	default:
		return nil, errors.New("no policy")
	}
	var answer Step
	switch p.answer {
	case Responds:
		answer = h.Respond
	case RespondsOnError:
		answer = h.RespondOnError
	case Logs:
		answer = h.Logged
	default:
		return nil, errors.New("a policy with no answer")
	}
	run := h.Queued
	if p.lane == laneAction {
		run = h.acted
	}
	return []Step{h.limited(p.limit), run, h.Measured, h.Traced, h.Joined, h.Within, answer}, nil
}

// Entries are the commands whose traces are kept, as the routes name them; the tracer asks it which root spans start
// one.
type Entries struct {
	mu    sync.RWMutex
	names map[string]bool
}

// NewEntries is an empty set, which the receiver fills as its routes register.
func NewEntries() *Entries { return &Entries{names: map[string]bool{}} }

func (e *Entries) add(command string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.names[command] = true
}

// Point reports whether a root span of this name starts a trace that is kept.
func (e *Entries) Point(span string) bool {
	command, ok := strings.CutPrefix(span, spanPrefix)
	if !ok {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.names[command]
}
