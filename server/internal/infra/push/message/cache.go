package message

import (
	"runtime"
	"slices"
	"sync"
	"weak"

	lru "github.com/hashicorp/golang-lru/v2"

	"finga/internal/application/world"
	"finga/pkg/wsconn"
)

// Cache shares what the deliveries of one map event have in common among their recipients: each frame part's encoding, for as long as the frame lives, as several maps' frames interleave on the server's outboxes, and the message of an event raised to an audience, which is the same for each of its players.
type Cache struct {
	mu     sync.Mutex
	frames map[weak.Pointer[world.Frame]]*encoding
	frame  *world.Frame // the last one asked for, whose players come in a run
	last   *encoding
	events *lru.Cache[any, any]
}

// encoding is a frame's parts as encoded, each made on its first use, and the last player's list of them, which the next sent the same share.
type encoding struct {
	parts []*wsconn.Shared
	last  []int
	out   []*wsconn.Shared
}

// eventsKept is how many events' messages the server keeps, the least recently heard dropped first.
const eventsKept = 2048

// NewCache makes the cache the server's players share.
func NewCache() *Cache {
	events, err := lru.New[any, any](eventsKept)
	if err != nil {
		panic(err) // only a size below one fails
	}
	return &Cache{frames: map[weak.Pointer[world.Frame]]*encoding{}, events: events}
}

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
	if v, ok := c.events.Get(e); ok {
		return v.(*M)
	}
	msg := build(e)
	c.events.Add(e, msg)
	return msg
}
