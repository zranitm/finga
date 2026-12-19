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

// Each of the party module's notes reaches the server its player is online through, and every world, as the facade's events.
func TestTheModulesNotesReachTheirSubscribers(t *testing.T) {
	m := newModule(t, &fakeParties{}, &fakeChat{})
	n := m.notes
	server := m.Subscribe()
	worlds := []*hub.Sub[MembershipEvent]{m.SubscribeMemberships("world-1"), m.SubscribeMemberships("world-2")}
	cy := kernel.NewCharacterID() // online through no connection
	n.Reachable(ann, "conn-ann")
	n.Reachable(bo, "conn-bo")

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
	n.Unreachable(bo, "conn-old") // an older connection's, which keeps Bo's deliveries
	n.PartyChanged([]kernel.CharacterID{bo}, nil)
	n.Unreachable(bo, "conn-bo")
	n.Alone(bo) // through no connection now

	state := &Party{Leader: ann, Members: []PartyMember{
		{ID: ann, Name: "Ann", Class: "mage", Level: 3, HP: 90, MaxHP: 100, MapID: "forest", Online: true},
		{ID: bo, Name: "Bo", Class: "warrior", Level: 5, HP: 10, MaxHP: 120, MapID: "cave"},
	}}
	if got, want := drain(
		server,
	), []Told{
		{To: ann, Delivery: PartyState{To: ann, Party: state}},
		{To: bo, Delivery: PartyState{To: bo, Party: state}},
		{To: ann, Delivery: Invited{To: ann, Invite: invite, From: bo, FromName: "Bo"}},
		{To: bo, Delivery: PartyState{To: bo}},
	}; !reflect.DeepEqual(
		got,
		want,
	) {
		t.Fatalf("the server heard %+v, want %+v", got, want)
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

// A newer subscription replaces the older, which ends.
func TestANewerSubscriptionReplacesTheOlder(t *testing.T) {
	m := newModule(t, &fakeParties{}, &fakeChat{})
	older := m.Subscribe()
	if m.Subscribe() == older {
		t.Fatal("a second subscription is the first")
	}
	select {
	case <-older.Done():
	default:
		t.Fatal("subscribing again left the older subscription open")
	}
}

// A party line reaches each member online; a map line, and a refused one, reach nobody.
func TestAPartyLineReachesEachMember(t *testing.T) {
	c := &fakeChat{}
	m := newModule(t, &fakeParties{}, c)
	server := m.Subscribe()
	m.notes.Reachable(ann, "conn-ann")
	m.notes.Reachable(bo, "conn-bo")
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
	got := map[kernel.CharacterID]Delivery{}
	for _, told := range drain(server) {
		got[told.To] = told.Delivery
	}
	if len(got) != 2 {
		t.Fatalf("heard %+v, want one line for Ann and one for Bo", got)
	}
	for to, line := range got {
		if want := (ChatLine{To: to, Sender: ann, SenderName: "Ann", Text: "hi"}); !reflect.DeepEqual(line, want) {
			t.Fatalf("%v heard %+v, want %+v", to, line, want)
		}
	}
}
