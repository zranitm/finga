package social

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/social"
	"finga/pkg/copytest"
)

// A player's party reaches the client with every field of every member, and none when they have none.
func TestAPartyKeepsEveryField(t *testing.T) {
	m := copytest.Match{
		Renames: map[string]string{
			"Party.Members.ID":    "Party.Members.CharacterId",
			"Party.Members.HP":    "Party.Members.Hp",
			"Party.Members.MaxHP": "Party.Members.MaxHp",
			"Party.Members.MapID": "Party.Members.MapId",
		},
		Skip: map[string]string{"To": "the delivery names who gets it, not the message"},
	}
	if got := m.Diff(partyState); len(got) > 0 {
		t.Error(got)
	}
	if p := partyState(social.PartyState{}); p.Party != nil {
		t.Errorf("no party went out as %+v", p)
	}
}

// An invite and a party's line reach the client with every field; a line from the social module is a party's.
func TestAnInviteAndAPartyLineKeepEveryField(t *testing.T) {
	invite := copytest.Match{
		Renames: map[string]string{"Invite": "InviteId"},
		Skip:    map[string]string{"To": "the delivery names who gets it, not the message"},
	}
	if got := invite.Diff[social.Invited, *clientv1.PartyInvited](invited); len(got) > 0 {
		t.Errorf("invite: %v", got)
	}
	line := copytest.Match{
		Skip:     map[string]string{"To": "the delivery names who gets it, not the message"},
		Computed: map[string]string{"Channel": "the social module's lines are party lines, checked below"},
	}
	if got := line.Diff(chatLine); len(got) > 0 {
		t.Errorf("line: %v", got)
	}
	if got := chatLine(social.ChatLine{}); got.Channel != clientv1.ChatChannel_CHAT_CHANNEL_PARTY {
		t.Errorf("a party line went out as %v", got.Channel)
	}
}

// Every method of the Push makes a message a connection can send: the client's own, which a push the outbox could not send would never be. A zero input is enough to find one that returns anything else.
func TestEveryMethodOfThePushMakesAMessage(t *testing.T) {
	push := New()
	value := reflect.ValueOf(push)
	seen := 0
	for m := range reflect.TypeOf(push).Methods() {
		seen++
		args := make([]reflect.Value, 0, m.Type.NumIn()-1)
		for k := 1; k < m.Type.NumIn(); k++ {
			args = append(args, reflect.New(m.Type.In(k)).Elem())
		}

		got := func() (out any) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panicked on a zero input: %v", m.Name, r)
				}
			}()
			return value.MethodByName(m.Name).Call(args)[0].Interface()
		}()
		if _, ok := got.(proto.Message); !ok {

			t.Errorf("%s made a %T, which no connection can send", m.Name, got)
		}
	}
	if seen == 0 {
		t.Fatal("found no method of the Push: is the walk broken?")
	}
}
