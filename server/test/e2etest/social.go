package e2etest

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/pkg/wsconn"
)

// Take removes and returns the first recorded element matching ok, waiting up to d; others are kept.
func Take[T any](t *testing.T, l *Looter, what string, recorded *[]T, d time.Duration, ok func(T) bool) T {
	t.Helper()
	var got T
	found := l.Until(d, func() bool {
		for k, v := range *recorded {
			if ok == nil || ok(v) {
				got = v
				*recorded = append((*recorded)[:k], (*recorded)[k+1:]...)
				return true
			}
		}
		return false
	})
	if !found {
		t.Fatalf("%s: no %s within %s (recorded %+v)", l.ID, what, d, *recorded)
	}
	return got
}

// PartyState waits for a PartyState with n members (0: no party).
func (l *Looter) PartyState(t *testing.T, n int) *clientv1.PartyState {
	t.Helper()
	return Take(t, l, "PartyState", &l.PartyStates, 5*time.Second, func(ps *clientv1.PartyState) bool {
		if n == 0 {
			return ps.Party == nil
		}
		return ps.Party != nil && len(ps.GetParty().GetMembers()) == n
	})
}

// Command sends d under the request id req and waits for its Response.
func (l *Looter) Command(t *testing.T, req string, d proto.Message) *clientv1.Response {
	t.Helper()
	if err := l.trySend(wsconn.Message{ReqID: req, Data: d}); err != nil {
		t.Fatal(err)
	}
	return Take(t, l, "Response "+req, &l.Responses, 5*time.Second, func(r Reply) bool { return r.Req == req }).R
}

// inviteWait is how long, in the world's ticks at its rate, an invite waits for its target to be known to the party.
const inviteWait = 5 * time.Second

// targetNotOnMap is the code of the answer that says the invited is not known on the inviter's map yet.
const targetNotOnMap = 440007

// Invite invites target to a party and returns the answer. A fresh login is known to the party only once the player's registration with social and the world's report of its map have landed, both after the join; until then the answer is TARGET_NOT_ON_MAP, and Invite waits for the next server tick and asks again under a new request ID, for up to inviteWait of ticks.
func (l *Looter) Invite(t *testing.T, req, target string) *clientv1.Response {
	t.Helper()
	start, budget := l.elapsed, l.ticksIn(inviteWait)
	for try := 0; ; try++ {
		id := req
		if try > 0 {
			id = fmt.Sprintf("%s-again-%d", req, try)
		}
		r := l.Command(t, id, &clientv1.PartyInvite{CharacterId: target})
		if r.GetOk() || r.GetCode() != targetNotOnMap {
			return r
		}
		waited := l.elapsed - start
		if waited >= budget {
			t.Fatalf(
				"%s: %s still not on the map after %d ticks of %d; last answer %+v",
				l.ID,
				target,
				waited,
				budget,
				r,
			)
		}
		t.Logf("%s: %s not on the map yet after %d ticks; asking again", l.ID, target, waited)
		l.Reach(l.Tick() + 1)
	}
}

// Response waits for the Response to the last line said, as a refused one answers it.
func (l *Looter) Response(t *testing.T) *clientv1.Response {
	t.Helper()
	line := l.lastSay
	return Take(t, l, "Response "+line, &l.Responses, 5*time.Second, func(r Reply) bool { return r.Req == line }).R
}

// ChatRequest is the request ID of the line numbered n that Say sent.
func ChatRequest(n int) string { return fmt.Sprintf("chat-%d", n) }

// Say sends text on channel as a request, as a client does, numbering the line for its Response.
func (l *Looter) Say(t *testing.T, channel clientv1.ChatChannel, text string) {
	t.Helper()
	l.says++
	l.lastSay = ChatRequest(l.says)
	if err := l.trySend(
		wsconn.Message{ReqID: l.lastSay, Data: &clientv1.ChatSend{Channel: channel, Text: text}},
	); err != nil {
		t.Fatal(err)
	}
}

// Hears waits up to 5 s for a chat line of text.
func (l *Looter) Hears(t *testing.T, text string) *clientv1.ChatMessage {
	t.Helper()
	return Take(
		t,
		l,
		"ChatMessage "+text,
		&l.ChatLines,
		5*time.Second,
		func(cm *clientv1.ChatMessage) bool { return cm.Text == text },
	)
}

// DoesNotHear is whether no chat line of text comes within d.
func (l *Looter) DoesNotHear(text string, d time.Duration) bool {
	return !l.Until(d, func() bool {
		for _, cm := range l.ChatLines {
			if cm.Text == text {
				return true
			}
		}
		return false
	})
}
