package social

import (
	"context"
	"reflect"
	"testing"
	"time"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
)

// fakeParties records what the facade passed in and answers err when set.
type fakeParties struct {
	got []any
	err error
}

var (
	ann, bo = kernel.NewCharacterID(), kernel.NewCharacterID()
	invite  = model.NewInviteID()
	party   = model.NewPartyID()
)

func (f *fakeParties) record(args ...any) error { f.got = args; return f.err }

func (f *fakeParties) Online(_ context.Context, m model.Member) error { return f.record(m) }
func (f *fakeParties) Offline(_ context.Context, id kernel.CharacterID, conn string) error {
	return f.record(id, conn)
}

func (f *fakeParties) Invite(_ context.Context, from, to kernel.CharacterID) (model.Invite, error) {
	return model.Invite{ID: invite, From: from, To: to}, f.record(from, to)
}

func (f *fakeParties) Respond(_ context.Context, who kernel.CharacterID, id model.InviteID, accept bool) error {
	return f.record(who, id, accept)
}
func (f *fakeParties) Leave(_ context.Context, who kernel.CharacterID) error { return f.record(who) }
func (f *fakeParties) Kick(_ context.Context, leader, target kernel.CharacterID) error {
	return f.record(leader, target)
}

func (f *fakeParties) Promote(_ context.Context, leader, target kernel.CharacterID) error {
	return f.record(leader, target)
}

func (f *fakeParties) Update(_ context.Context, u MemberUpdate) error { return f.record(u) }

func (f *fakeParties) Memberships(_ context.Context, visit func(model.PartyID, []kernel.CharacterID)) error {
	visit(party, []kernel.CharacterID{ann, bo})
	return f.record()
}

func (f *fakeParties) PruneMembers(context.Context, time.Time) (int64, error) { return 0, nil }

func (f *fakeParties) Of(_ context.Context, id kernel.CharacterID) (model.Party, bool, error) {
	if id != ann {
		return model.Party{}, false, f.record(id)
	}
	return model.Party{
		ID:      party,
		Leader:  ann,
		Members: []model.Member{{ID: ann, Name: "Ann", Class: "mage", Online: true}, {ID: bo, Name: "Bo"}},
	}, true, f.record(
		id,
	)
}

// fakeChat records the line it was sent and answers it back, cleaned; a party line goes to Ann and Bo.
type fakeChat struct {
	got []any
	err error
}

func (f *fakeChat) Send(
	_ context.Context,
	from model.Sender,
	channel model.Channel,
	text string,
) (model.Message, []kernel.CharacterID, error) {
	f.got = []any{from, channel, text}
	var to []kernel.CharacterID
	if channel == model.ChannelParty {
		to = []kernel.CharacterID{ann, bo}
	}
	return model.Message{Channel: channel, Sender: from.ID, SenderName: from.Name, Text: "hi"}, to, f.err
}

// told is a push the module made, and where.
type told struct {
	To       kernel.Address
	Delivery Delivery
}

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

func newModule(t *testing.T, p parties, c chat) *Module {
	t.Helper()
	return build(t, p, c, newNotifier(&heardPush{}))
}

// build is the module over p and c, telling notes.
func build(t *testing.T, p parties, c chat, notes *notifier) *Module {
	t.Helper()
	return &Module{parties: p, chat: c, notes: notes}
}

// heard is what the module over notes pushed.
func heard(m *Module) *heardPush { return m.notes.push.(*heardPush) }

func TestEachCallConvertsToAndFromTheModel(t *testing.T) {
	ctx := t.Context()
	p, c := &fakeParties{}, &fakeChat{}
	m := newModule(t, p, c)
	same := func(t *testing.T, err error, got, want []any) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v, err %v", got, want, err)
		}
	}
	t.Run("Online", func(t *testing.T) {
		err := m.Online(
			ctx,
			Presence{
				ID:         ann,
				Name:       "Ann",
				Connection: "conn-1",
				JoinSeq:    7,
			},
		)
		want := model.Member{
			ID:         ann,
			Name:       "Ann",
			Connection: "conn-1",
			JoinSeq:    7,
		}
		same(t, err, p.got, []any{want})
	})
	t.Run("Offline", func(t *testing.T) { same(t, m.Offline(ctx, ann, "conn-1"), p.got, []any{ann, "conn-1"}) })
	t.Run("Invite", func(t *testing.T) {
		id, err := m.Invite(ctx, ann, bo)
		same(t, err, append(p.got, id), []any{ann, bo, invite})
	})
	t.Run("Respond", func(t *testing.T) { same(t, m.Respond(ctx, bo, invite, true), p.got, []any{bo, invite, true}) })
	t.Run("LeaveParty", func(t *testing.T) { same(t, m.LeaveParty(ctx, bo), p.got, []any{bo}) })
	t.Run("Kick", func(t *testing.T) { same(t, m.Kick(ctx, ann, bo), p.got, []any{ann, bo}) })
	t.Run("Promote", func(t *testing.T) { same(t, m.Promote(ctx, ann, bo), p.got, []any{ann, bo}) })
	t.Run("UpdateMember", func(t *testing.T) {
		u := MemberUpdate{ID: ann, MapID: "town", Channel: 2, Class: "mage", Level: 4, HP: 80, MaxHP: 110}
		same(t, m.UpdateMember(ctx, u), p.got, []any{u})
	})
	t.Run("Memberships", func(t *testing.T) {
		var got []any
		err := m.Memberships(ctx, func(id PartyID, members []kernel.CharacterID) { got = append(got, id, members) })
		same(t, err, got, []any{party, []kernel.CharacterID{ann, bo}})
	})
	t.Run("PartyOf", func(t *testing.T) {
		got, err := m.PartyOf(ctx, ann)
		want := &Party{
			Leader:  ann,
			Members: []PartyMember{{ID: ann, Name: "Ann", Class: "mage", Online: true}, {ID: bo, Name: "Bo"}},
		}
		same(t, err, []any{got}, []any{want})
		if none, err := m.PartyOf(ctx, bo); none != nil || err != nil {
			t.Fatalf("a character in no party got %+v, %v; want none", none, err)
		}
	})
	t.Run("Chat", func(t *testing.T) {
		msg, err := m.Chat(ctx, Line{From: ann, FromName: "Ann", Channel: ChannelParty, Text: " hi "})
		want := Message{Channel: ChannelParty, Sender: ann, SenderName: "Ann", Text: "hi"}
		same(t, err, append(c.got, msg), []any{model.Sender{ID: ann, Name: "Ann"}, model.ChannelParty, " hi ", want})
	})
}
