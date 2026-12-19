package push

import (
	"runtime"
	"slices"
	"sync"
	"weak"

	"finga/internal/application/world"
	"finga/pkg/wsconn"
)

// Cache shares what the deliveries of one map event have in common among their recipients: each frame part's encoding, for as long as the frame lives, as several maps' frames interleave on a node's outboxes, and the message of an event raised to an audience, which is the same for each of its players.
type Cache struct {
	mu     sync.Mutex
	frames map[weak.Pointer[world.Frame]]*encoding
	frame  *world.Frame // the last one asked for, whose players come in a run
	last   *encoding
	events messages
}

// messages are the messages of recent events: those of the generation being filled, and of the one before it.
type messages struct {
	mu       sync.Mutex
	cur, old map[any]any
}

// eventsKept is how many messages a generation holds before the one before it is dropped.
const eventsKept = 1024

// encoding is a frame's parts as encoded, each made on its first use, and the last player's list of them, which the next sent the same share.
type encoding struct {
	parts []*wsconn.Shared
	last  []int
	out   []*wsconn.Shared
}

// NewCache makes the cache a node's players share.
func NewCache() *Cache { return &Cache{frames: map[weak.Pointer[world.Frame]]*encoding{}} }

func (f *Cache) shared(frame *world.Frame, parts []int) []*wsconn.Shared {
	f.mu.Lock()
	defer f.mu.Unlock()
	if frame != f.frame {
		key := weak.Make(frame)
		e, ok := f.frames[key]
		if !ok {
			e = &encoding{parts: make([]*wsconn.Shared, len(frame.Parts))}
			f.frames[key] = e
			runtime.AddCleanup(frame, f.forget, key)
		}
		f.frame, f.last = frame, e
	}
	e := f.last
	if e.last != nil && slices.Equal(parts, e.last) {
		return e.out
	}
	out := make([]*wsconn.Shared, len(parts))
	for i, k := range parts {
		if e.parts[k] == nil {
			p := frame.Parts[k]
			e.parts[k] = wsconn.NewShared(partDelta(p))
		}
		out[i] = e.parts[k]
	}
	e.last, e.out = parts, out
	return out
}

// forget drops a collected frame's encodings.
func (f *Cache) forget(key weak.Pointer[world.Frame]) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.frames, key)
}

// shared is the message of an event raised to an audience, made once for the players who hear it; an event is its message's whole input, so a message made for one is the message of any equal one.
func shared[E comparable, M any](c *Cache, e E, build func(E) *M) *M {
	m := &c.events
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.cur[e]; ok {
		return v.(*M)
	}
	if v, ok := m.old[e]; ok {
		m.keep(e, v)
		return v.(*M)
	}
	msg := build(e)
	m.keep(e, msg)
	return msg
}

func (m *messages) keep(e, msg any) {
	if len(m.cur) >= eventsKept || m.cur == nil {
		m.old, m.cur = m.cur, make(map[any]any, eventsKept)
	}
	m.cur[e] = msg
}
