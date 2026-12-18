package pvp

import (
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
	"finga/pkg/copytest"

	"google.golang.org/protobuf/proto"
)

// A queue's push reaches the client with every field the wire has for it, as the client's own message.
func TestQueuedKeepsItsFields(t *testing.T) {
	if got := (copytest.Match{Renames: map[string]string{"Since": "SinceMs"}}).Diff[pvp.Queued, *clientv1.PvpQueued](
		queued,
	); len(got) > 0 {
		t.Errorf("Queued: %v", got)
	}
	if _, ok := New().Queued(pvp.Queued{}).(*clientv1.PvpQueued); !ok {
		t.Errorf("Queued sent %T", New().Queued(pvp.Queued{}))
	}
}

// A queue's push is the client's message, the wait in milliseconds and the members by their IDs.
func TestQueuedIsTheMessageTheClientReads(t *testing.T) {
	p1, p2 := kernel.NewCharacterID(), kernel.NewCharacterID()
	for _, c := range []struct {
		in   pvp.Queued
		want *clientv1.PvpQueued
	}{
		{
			pvp.Queued{Mode: "team", Since: 2 * time.Second, Members: []kernel.CharacterID{p1, p2}},
			&clientv1.PvpQueued{Mode: "team", SinceMs: 2000, Members: []string{p1.String(), p2.String()}},
		},
		{
			pvp.Queued{Mode: "duel", Since: 20 * time.Second, Members: []kernel.CharacterID{p1}, WaitingRoom: true},
			&clientv1.PvpQueued{Mode: "duel", SinceMs: 20000, Members: []string{p1.String()}, WaitingRoom: true},
		},
	} {
		if m, ok := New().Queued(c.in).(proto.Message); !ok || !proto.Equal(m, c.want) {
			t.Errorf("%+v sent %v, want %v", c.in, m, c.want)
		}
	}
}
