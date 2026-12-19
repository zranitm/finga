package push

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"finga/internal/application/world"
)

// A frame's encodings go once the frame does, and only its own: a node keeps those of the frames still being sent.
func TestAFramesEncodingsGoWithIt(t *testing.T) {
	f := NewCache()
	frame := func() *world.Frame { return &world.Frame{Parts: []world.Part{{RemovedMobs: []uint64{1}}}} }
	kept := frame()
	first := f.shared(kept, []int{0})[0]
	for range 3 {
		f.shared(frame(), []int{0})
	}
	f.shared(kept, []int{0})
	held := func() (int, *encoding) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.frames), f.frames[weak.Make(kept)]
	}
	left, e := held()
	for deadline := time.Now().Add(10 * time.Second); left > 1 && time.Now().Before(deadline); left, e = held() {
		runtime.GC() // the cleanups run on a goroutine of their own after it
		time.Sleep(time.Millisecond)
	}
	if left != 1 {
		t.Fatalf("%d frames' encodings kept; want the one frame still sent", left)
	}
	if e == nil || e.parts[0] != first {
		t.Fatal("another frame's going took the encoding of one still sent")
	}
	runtime.KeepAlive(kept)
}

// The players who hear an event raised to an audience are sent one message, and an event unlike it is its own.
func TestAnEventsPlayersShareItsMessage(t *testing.T) {
	c := NewCache()
	hit := world.Damage{Source: world.EntityRef{Mob: 7}, Amount: 21}
	first, err := worldMessage(c, hit)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := worldMessage(c, world.Damage{Source: world.EntityRef{Mob: 7}, Amount: 21})
	other, _ := worldMessage(c, world.Damage{Source: world.EntityRef{Mob: 7}, Amount: 22})
	if again != first || other == first {
		t.Fatal("equal events made two messages, or unequal ones shared one")
	}
}

// What a node keeps of its events' messages is bounded: a flood of unlike events leaves no more than two generations, and an event still heard is kept across them.
func TestTheMessagesKeptAreBounded(t *testing.T) {
	c := NewCache()
	heard := world.Damage{Amount: -1}
	first, _ := worldMessage(c, heard)
	for i := range 3 * eventsKept {
		_, _ = worldMessage(c, world.Damage{Amount: i})
		if i%100 == 0 {
			if again, _ := worldMessage(c, heard); again != first {
				t.Fatal("an event still heard was made again")
			}
		}
	}
	if kept := len(c.events.cur) + len(c.events.old); kept > 2*eventsKept {
		t.Fatalf("%d messages kept; want at most %d", kept, 2*eventsKept)
	}
}
