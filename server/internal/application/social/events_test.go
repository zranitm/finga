package social

import (
	"reflect"
	"testing"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/hub"
)

// told is a player's address with what was pushed to it.
type told struct {
	To       kernel.Address
	Delivery Delivery
}

var (
	ann, bo = kernel.NewCharacterID(), kernel.NewCharacterID()
	invite  = model.NewInviteID()
	party   = model.NewPartyID()
)

// heardPush is the module's push port: it keeps every push in order, and reports each player but the ones made offline reached.
type heardPush struct {
	got     []told
	offline map[kernel.CharacterID]bool
}

func (h *heardPush) Push(to kernel.Address, d Delivery) bool {
	h.got = append(h.got, told{to, d})
	id, _ := to.Character()
	return !h.offline[id]
}

// taken is what was pushed since the last call.
func (h *heardPush) taken() []told {
	out := h.got
	h.got = nil
	return out
}

// newHeard is a module over the repository's party store, and the push port it tells.
func newHeard() (*Module, *heardPush) {
	h := &heardPush{}
	return NewModuleOver(memory(), h, 120), h
}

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
	m, h := newHeard()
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
		{ID: cy, Name: "Cy", Class: "thief", Level: 2, HP: 50, MaxHP: 50, MapID: "town"},
	}}
	m.tellParty(*p)
	m.tellInvited(ann, model.Invite{ID: invite, From: bo, FromName: "Bo", To: ann})
	m.tellLeft(bo)
	m.tellAlone(bo)

	state := &Party{Leader: ann, Members: []PartyMember{
		{ID: ann, Name: "Ann", Class: "mage", Level: 3, HP: 90, MaxHP: 100, MapID: "forest", Online: true},
		{ID: bo, Name: "Bo", Class: "warrior", Level: 5, HP: 10, MaxHP: 120, MapID: "cave"},
		{ID: cy, Name: "Cy", Class: "thief", Level: 2, HP: 50, MaxHP: 50, MapID: "town"},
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
		PartyChanged{Party: party, Members: []kernel.CharacterID{ann, bo, cy}},
		PartyLeft{Character: bo},
	}
	for _, w := range worlds {
		if got := drain(w); !reflect.DeepEqual(got, want) {
			t.Fatalf("a world heard %+v, want %+v", got, want)
		}
	}
}

// A party line is pushed to each member it is for; a map line, and a refused one, reach nobody.
func TestAPartyLineIsPushedToEachMember(t *testing.T) {
	ctx := t.Context()
	m, h := newHeard()
	for _, id := range []kernel.CharacterID{ann, bo} {
		if err := m.Online(ctx, Presence{ID: id, Name: "X", Connection: "c-" + id.String(), JoinSeq: 1}); err != nil {
			t.Fatal(err)
		}
		if err := m.UpdateMember(
			ctx,
			MemberUpdate{ID: id, MapID: "forest", Level: 1, HP: 100, MaxHP: 100},
		); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := m.Invite(ctx, ann, bo)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Respond(ctx, bo, inv, true); err != nil {
		t.Fatal(err)
	}
	h.taken()
	if _, err := m.Chat(ctx, Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Chat(ctx, Line{From: ann, FromName: "Ann", Channel: ChannelMap, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	pushed := h.taken()
	if len(pushed) != 2 {
		t.Fatalf("pushed %+v, want one line for Ann and one for Bo", pushed)
	}
	got := map[kernel.Address]Delivery{}
	for _, p := range pushed {
		got[p.To] = p.Delivery
	}
	for _, id := range []kernel.CharacterID{ann, bo} {
		want := ChatLine{To: id, Sender: ann, SenderName: "Ann", Text: "hi"}
		if line := got[kernel.ToCharacter(id)]; !reflect.DeepEqual(line, want) {
			t.Fatalf("%v was pushed %+v, want %+v", id, line, want)
		}
	}
	if _, err := m.Chat(ctx, Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: "one more"}); err != nil {
		t.Fatal(err)
	}
	h.taken()
	if _, err := m.Chat(
		ctx,
		Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: "past the burst"},
	); err == nil {
		t.Fatal("a line past the rate was taken")
	}
	if left := h.taken(); len(left) != 0 {
		t.Fatalf("a refused line pushed %+v", left)
	}
}
