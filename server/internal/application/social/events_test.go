package social

import (
	"reflect"
	"testing"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/hub"
)

// drain is every event queued on sub, in order.
func drain[E any](sub *hub.Sub[E]) []E {
	var out []E
	for {
		select {
		case e := <-sub.C():
			out = append(out, e)
		default:
			return out
		}
	}
}

// Each of the party module's notes is pushed to the character it is for, as the facade's events, and to every world as a membership.
func TestTheModulesNotesAreHandedOn(t *testing.T) {
	m := newModule(t, &fakeParties{}, &fakeChat{})
	n := m.notes
	h := heard(m)
	worlds := []*hub.Sub[MembershipEvent]{m.SubscribeMemberships("world-1"), m.SubscribeMemberships("world-2")}
	cy := kernel.NewCharacterID() // whom no connection holds
	h.offline = map[kernel.CharacterID]bool{cy: true}

	p := &model.Party{ID: party, Leader: ann, Members: []model.Member{
		{
			ID:         ann,
			Name:       "Ann",
			Class:      "mage",
			Level:      3,
			HP:         90,
			MaxHP:      100,
			MapID:      "forest",
			Online:     true,
			Connection: "conn-ann",
			JoinSeq:    4,
		},
		{ID: bo, Name: "Bo", Class: "warrior", Level: 5, HP: 10, MaxHP: 120, MapID: "cave"},
	}}
	n.PartyChanged([]kernel.CharacterID{ann, bo, cy}, p)
	n.Invited(ann, model.Invite{ID: invite, From: bo, FromName: "Bo", To: ann})
	n.PartyChanged([]kernel.CharacterID{bo}, nil)
	n.Alone(bo)

	state := &Party{Leader: ann, Members: []PartyMember{
		{ID: ann, Name: "Ann", Class: "mage", Level: 3, HP: 90, MaxHP: 100, MapID: "forest", Online: true},
		{ID: bo, Name: "Bo", Class: "warrior", Level: 5, HP: 10, MaxHP: 120, MapID: "cave"},
	}}
	wantPushed := []told{
		{kernel.ToCharacter(ann), PartyState{To: ann, Party: state}},
		{kernel.ToCharacter(bo), PartyState{To: bo, Party: state}},
		{kernel.ToCharacter(cy), PartyState{To: cy, Party: state}},
		{kernel.ToCharacter(ann), Invited{To: ann, Invite: invite, From: bo, FromName: "Bo"}},
		{kernel.ToCharacter(bo), PartyState{To: bo}},
		{kernel.ToCharacter(bo), PartyState{To: bo}},
	}
	if got := h.taken(); !reflect.DeepEqual(got, wantPushed) {
		t.Fatalf("pushed %+v, want %+v", got, wantPushed)
	}
	want := []MembershipEvent{
		Membership{Characters: []kernel.CharacterID{ann, bo, cy}, Members: []kernel.CharacterID{ann, bo}, Party: party},
		Membership{Characters: []kernel.CharacterID{bo}},
	}
	for _, w := range worlds {
		if got := drain(w); !reflect.DeepEqual(got, want) {
			t.Fatalf("a world heard %+v, want %+v", got, want)
		}
	}
}

// A party line is pushed to each member it is for; a map line, and a refused one, reach nobody.
func TestAPartyLineIsPushedToEachMember(t *testing.T) {
	c := &fakeChat{}
	m := newModule(t, &fakeParties{}, c)
	h := heard(m)
	if _, err := m.Chat(t.Context(), Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Chat(t.Context(), Line{From: ann, FromName: "Ann", Channel: ChannelMap, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	c.err = kernel.ErrChatRateLimited
	if _, err := m.Chat(t.Context(), Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: "hi"}); err == nil {
		t.Fatal("a line past the rate was taken")
	}
	got := map[kernel.Address]Delivery{}
	for _, p := range h.taken() {
		got[p.To] = p.Delivery
	}
	if len(got) != 2 {
		t.Fatalf("pushed %+v, want one line for Ann and one for Bo", got)
	}
	for _, id := range []kernel.CharacterID{ann, bo} {
		want := ChatLine{To: id, Sender: ann, SenderName: "Ann", Text: "hi"}
		if line := got[kernel.ToCharacter(id)]; !reflect.DeepEqual(line, want) {
			t.Fatalf("%v was pushed %+v, want %+v", id, line, want)
		}
	}
}
