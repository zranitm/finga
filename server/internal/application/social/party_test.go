package social_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	application "finga/internal/application/social"
	"finga/internal/model/kernel"
	model "finga/internal/model/social"
)

type recorder struct {
	mu      sync.Mutex
	states  []stateCall
	invites []model.Invite
	routes  map[kernel.CharacterID]string // the connection each member's deliveries go to
}

type stateCall struct {
	to    []kernel.CharacterID
	party *model.Party
}

func (r *recorder) PartyChanged(members []kernel.CharacterID, p *model.Party) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, stateCall{to: members, party: p})
}

func (r *recorder) Alone(id kernel.CharacterID) { r.PartyChanged([]kernel.CharacterID{id}, nil) }

func (r *recorder) Invited(_ kernel.CharacterID, inv model.Invite) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.invites = append(r.invites, inv)
}

func (r *recorder) Reachable(id kernel.CharacterID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routes == nil {
		r.routes = map[kernel.CharacterID]string{}
	}
	r.routes[id] = conn
}

func (r *recorder) Unreachable(id kernel.CharacterID, conn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routes[id] == conn {
		delete(r.routes, id)
	}
}

func (r *recorder) route(id kernel.CharacterID) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.routes[id]
}

func (r *recorder) last() stateCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.states[len(r.states)-1]
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states, r.invites = nil, nil
}

type fixture struct {
	ctx   context.Context
	store *fakeStore
	svc   *application.PartyCases
	rec   *recorder
	ids   map[string]kernel.CharacterID
	name  map[kernel.CharacterID]string
}

func newFixture(t *testing.T, names ...string) *fixture {
	t.Helper()
	f := &fixture{
		ctx:   t.Context(),
		store: newFakeStore(),
		rec:   &recorder{},
		ids:   map[string]kernel.CharacterID{},
		name:  map[kernel.CharacterID]string{},
	}
	f.svc = application.NewPartyCases(application.PartyCasesDeps{Store: f.store, Notifier: f.rec})
	for k, n := range names {
		id := kernel.NewCharacterID()
		f.ids[n] = id
		f.name[id] = n
		must(t, f.svc.Online(f.ctx, model.Member{ID: id, Name: n, Connection: "c-" + n}))
		must(
			t,
			f.svc.Update(f.ctx, application.MemberUpdate{ID: id, MapID: "forest", Level: 1 + k, HP: 100, MaxHP: 100}),
		) // the world's report, as its join makes it
	}
	return f
}

func (f *fixture) id(n string) kernel.CharacterID { return f.ids[n] }

func (f *fixture) of(t *testing.T, id kernel.CharacterID) (model.Party, bool) {
	t.Helper()
	p, ok, err := f.svc.Of(f.ctx, id)
	must(t, err)
	return p, ok
}

func (f *fixture) sameParty(t *testing.T, a, b kernel.CharacterID) bool {
	t.Helper()
	return slices.Contains(f.membersOf(t, a), b)
}

func (f *fixture) membersOf(t *testing.T, id kernel.CharacterID) []kernel.CharacterID {
	t.Helper()
	ids, err := f.svc.Members(f.ctx, id)
	must(t, err)
	return ids
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) invite(t *testing.T, from, to string) {
	t.Helper()
	inv, err := f.svc.Invite(f.ctx, f.id(from), f.id(to))
	if err != nil {
		t.Fatalf("%s invites %s: %v", from, to, err)
	}
	if err := f.svc.Respond(f.ctx, f.id(to), inv.ID, true); err != nil {
		t.Fatalf("%s accepts: %v", to, err)
	}
}

func (f *fixture) names(ids []kernel.CharacterID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, f.name[id])
	}
	return out
}

func (f *fixture) members(t *testing.T, of string) (leader string, members []string) {
	t.Helper()
	p, ok := f.of(t, f.id(of))
	if !ok {
		return "", nil
	}
	for _, m := range p.Members {
		members = append(members, m.Name)
	}
	return f.name[p.Leader], members
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}

func TestPartyLifecycle(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin", "Cass", "Dinh", "Eve")

	t.Run("an invite reaches the target and nothing exists until it is accepted", func(t *testing.T) {
		before := time.Now()
		inv, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin"))
		if err != nil || inv.From != f.id("Ayla") || inv.To != f.id("Robin") || inv.FromName != "Ayla" ||
			inv.Expires.Before(before.Add(30*time.Second)) || inv.Expires.After(time.Now().Add(30*time.Second)) {
			t.Fatalf("invite %+v, %v", inv, err)
		}
		if len(f.rec.invites) != 1 || f.rec.invites[0].ID != inv.ID {
			t.Fatalf("notified invites %+v", f.rec.invites)
		}
		if _, ok := f.of(t, f.id("Ayla")); ok {
			t.Fatal("a party exists before anyone accepted")
		}
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin")); !errors.Is(err, kernel.ErrAlreadyInvited) {
			t.Fatalf("second invite: %v", err)
		}
		// Declining removes the invite; a later response finds nothing.
		if err := f.svc.Respond(f.ctx, f.id("Robin"), inv.ID, false); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Respond(f.ctx, f.id("Robin"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
			t.Fatalf("responding twice: %v", err)
		}
	})
	t.Run("accepting creates the party with the inviter as leader and tells both", func(t *testing.T) {
		f.rec.reset()
		f.invite(t, "Ayla", "Robin")
		leader, members := f.members(t, "Robin")
		if leader != "Ayla" || !equal(members, []string{"Ayla", "Robin"}) {
			t.Fatalf("leader %s members %v", leader, members)
		}
		last := f.rec.last()
		if !equal(f.names(last.to), []string{"Ayla", "Robin"}) || last.party == nil ||
			last.party.Leader != f.id("Ayla") ||
			last.party.Members[1].Level != 2 {
			t.Fatalf("notified %+v", last)
		}
	})
	t.Run("only the leader invites; a member of another party cannot be invited, nor join another", func(t *testing.T) {
		if _, err := f.svc.Invite(f.ctx, f.id("Robin"), f.id("Cass")); !errors.Is(err, kernel.ErrNotPartyLeader) {
			t.Fatalf("member invites: %v", err)
		}
		earlier, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Dinh"))
		if err != nil {
			t.Fatal(err)
		}
		f.invite(t, "Cass", "Dinh")
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Dinh")); !errors.Is(err, kernel.ErrTargetInParty) {
			t.Fatalf("inviting a member of another party: %v", err)
		}
		if err := f.svc.Respond(f.ctx, f.id("Dinh"), earlier.ID, true); !errors.Is(err, kernel.ErrAlreadyInParty) {
			t.Fatalf("accepting an earlier invite from another party: %v", err)
		}
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Ayla")); !errors.Is(err, kernel.ErrInviteSelf) {
			t.Fatalf("self invite: %v", err)
		}
	})
	t.Run("a fifth member is refused", func(t *testing.T) {
		if err := f.svc.Leave(f.ctx, f.id("Dinh")); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Leave(f.ctx, f.id("Cass")); err != nil {
			t.Fatal(err)
		}
		f.invite(t, "Ayla", "Cass")
		f.invite(t, "Ayla", "Dinh")
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Eve")); !errors.Is(err, kernel.ErrPartyFull) {
			t.Fatalf("fifth: %v", err)
		}
	})
	t.Run("kick: leader only, not themselves, only members", func(t *testing.T) {
		if err := f.svc.Kick(f.ctx, f.id("Robin"), f.id("Cass")); !errors.Is(err, kernel.ErrNotPartyLeader) {
			t.Fatalf("member kicks: %v", err)
		}
		if err := f.svc.Kick(f.ctx, f.id("Ayla"), f.id("Ayla")); !errors.Is(err, kernel.ErrNotPartyMember) {
			t.Fatalf("self kick: %v", err)
		}
		if err := f.svc.Kick(f.ctx, f.id("Ayla"), f.id("Eve")); !errors.Is(err, kernel.ErrNotPartyMember) {
			t.Fatalf("kicking a stranger: %v", err)
		}
		f.rec.reset()
		if err := f.svc.Kick(f.ctx, f.id("Ayla"), f.id("Dinh")); err != nil {
			t.Fatal(err)
		}
		if _, ok := f.of(t, f.id("Dinh")); ok {
			t.Fatal("Dinh still in a party")
		}
		if n := len(
			f.rec.states,
		); n != 2 || f.rec.states[0].party != nil || f.names(f.rec.states[0].to)[0] != "Dinh" ||
			!equal(f.names(f.rec.states[1].to), []string{"Ayla", "Robin", "Cass"}) {
			t.Fatalf("notifications %+v", f.rec.states)
		}
	})
	t.Run("promote hands the lead over", func(t *testing.T) {
		if err := f.svc.Promote(f.ctx, f.id("Robin"), f.id("Cass")); !errors.Is(err, kernel.ErrNotPartyLeader) {
			t.Fatalf("member promotes: %v", err)
		}
		if err := f.svc.Promote(f.ctx, f.id("Ayla"), f.id("Cass")); err != nil {
			t.Fatal(err)
		}
		if leader, _ := f.members(t, "Ayla"); leader != "Cass" {
			t.Fatalf("leader %s", leader)
		}
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Eve")); !errors.Is(err, kernel.ErrNotPartyLeader) {
			t.Fatal("the old leader can still invite")
		}
	})
	t.Run("when the leader leaves, the longest-standing member leads", func(t *testing.T) {
		if err := f.svc.Leave(f.ctx, f.id("Cass")); err != nil {
			t.Fatal(err)
		}
		leader, members := f.members(t, "Ayla")
		if leader != "Ayla" || !equal(members, []string{"Ayla", "Robin"}) {
			t.Fatalf("leader %s members %v", leader, members)
		}
		// Robin joined before Cass rejoined, so Robin leads when Ayla leaves.
		f.invite(t, "Ayla", "Cass")
		if err := f.svc.Leave(f.ctx, f.id("Ayla")); err != nil {
			t.Fatal(err)
		}
		if leader, members := f.members(t, "Cass"); leader != "Robin" || !equal(members, []string{"Robin", "Cass"}) {
			t.Fatalf("leader %s members %v", leader, members)
		}
	})
	t.Run("the party disbands when empty", func(t *testing.T) {
		if err := f.svc.Leave(f.ctx, f.id("Robin")); err != nil {
			t.Fatal(err)
		}
		if leader, members := f.members(t, "Cass"); leader != "Cass" || len(members) != 1 {
			t.Fatalf("leader %s members %v", leader, members)
		}
		f.rec.reset()
		if err := f.svc.Leave(f.ctx, f.id("Cass")); err != nil {
			t.Fatal(err)
		}
		if _, ok := f.of(t, f.id("Cass")); ok {
			t.Fatal("a party of nobody")
		}
		if err := f.svc.Leave(f.ctx, f.id("Cass")); !errors.Is(err, kernel.ErrNoParty) {
			t.Fatalf("leaving twice: %v", err)
		}
		if len(f.rec.states) != 1 || f.rec.states[0].party != nil {
			t.Fatalf("notifications %+v", f.rec.states)
		}
	})
}

func TestInvitesExpireAndNeedTheSameMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, "Ayla", "Robin", "Cass")
		inv, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin"))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		if err := f.svc.Respond(f.ctx, f.id("Robin"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
			t.Fatalf("after 30 s: %v", err)
		}
		inv, err = f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin"))
		if err != nil {
			t.Fatalf("a new invite after the old one expired: %v", err)
		}
		if err := f.svc.Respond(f.ctx, f.id("Cass"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
			t.Fatalf("someone else's invite: %v", err)
		}
		time.Sleep(29 * time.Second)
		if err := f.svc.Respond(f.ctx, f.id("Robin"), inv.ID, true); err != nil {
			t.Fatalf("at 29 s: %v", err)
		}
		// Cass is on another map: not invitable; back on the forest she is.
		must(
			t,
			f.svc.Update(
				f.ctx,
				application.MemberUpdate{
					ID:    f.id("Cass"),
					MapID: "town",
					Class: "warrior",
					Level: 3,
					HP:    50,
					MaxHP: 100,
				},
			),
		)
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Cass")); !errors.Is(err, kernel.ErrTargetNotOnMap) {
			t.Fatalf("another map: %v", err)
		}
		must(
			t,
			f.svc.Update(
				f.ctx,
				application.MemberUpdate{
					ID:    f.id("Cass"),
					MapID: "forest",
					Class: "warrior",
					Level: 3,
					HP:    50,
					MaxHP: 100,
				},
			),
		)
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Cass")); err != nil {
			t.Fatalf("same map: %v", err)
		}
		must(t, f.svc.Offline(f.ctx, f.id("Cass"), "c-Cass"))
		time.Sleep(time.Minute)
		if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Cass")); !errors.Is(err, kernel.ErrTargetNotOnMap) {
			t.Fatalf("offline: %v", err)
		}
		if _, err := f.svc.Invite(
			f.ctx,
			f.id("Ayla"),
			kernel.NewCharacterID(),
		); !errors.Is(
			err,
			kernel.ErrTargetNotOnMap,
		) {
			t.Fatalf("unknown: %v", err)
		}
	})
}

func TestMembersStayThroughDisconnectsAndStateFollowsThem(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	f.rec.reset()
	must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin"))
	last := f.rec.last()
	if last.party == nil || last.party.Members[1].Online || !equal(f.names(last.to), []string{"Ayla", "Robin"}) {
		t.Fatalf("after Robin went offline: %+v", last)
	}
	if !f.sameParty(t, f.id("Ayla"), f.id("Robin")) || len(f.membersOf(t, f.id("Robin"))) != 2 {
		t.Fatal("Robin left the party by disconnecting")
	}
	// Reconnecting, then the world's report of another map and a new level: the row follows.
	must(t, f.svc.Online(f.ctx, model.Member{ID: f.id("Robin"), Name: "Robin", Connection: "c-Robin-2"}))
	must(
		t,
		f.svc.Update(f.ctx, application.MemberUpdate{ID: f.id("Robin"), MapID: "cave", Level: 5, HP: 10, MaxHP: 300}),
	)
	last = f.rec.last()
	if m := last.party.Members[1]; !m.Online || m.Level != 5 || m.MapID != "cave" || m.HP != 10 || m.MaxHP != 300 {
		t.Fatalf("after Robin came back: %+v", m)
	}
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: f.id("Ayla"), MapID: "cave", Class: "warrior", Level: 2, HP: 250, MaxHP: 250},
		),
	)
	if m := f.rec.last().party.Members[0]; m.Level != 2 || m.Class != "warrior" || m.MapID != "cave" || m.HP != 250 {
		t.Fatalf("after Ayla's update: %+v", m)
	}
	cass := kernel.NewCharacterID()
	if f.membersOf(t, cass) != nil || f.sameParty(t, f.id("Ayla"), cass) {
		t.Fatal("a stranger has a party")
	}
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: cass, MapID: "cave", Class: "warrior", Level: 1, HP: 1, MaxHP: 1},
		),
	) // unknown: ignored
	must(t, f.svc.Offline(f.ctx, cass, "c-cass"))
}

// A node registering a connection again says who is online through it; the party keeps what the world reported.
func TestRegisteringAgainKeepsWhatTheWorldReported(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: f.id("Robin"), MapID: "cave", Class: "magician", Level: 9, HP: 40, MaxHP: 300},
		),
	)
	atHello := model.Member{ID: f.id("Robin"), Name: "Robin", Connection: "c-Robin"}
	for _, step := range []struct {
		name    string
		offline bool // the server's stream stayed gone long enough for its players to be taken offline
	}{{"while online", false}, {"after going offline with the server", true}} {
		if step.offline {
			must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin"))
		}
		f.rec.reset()
		must(t, f.svc.Online(f.ctx, atHello))
		if m := f.rec.last().party.Members[1]; !m.Online || m.Class != "magician" || m.Level != 9 || m.HP != 40 ||
			m.MaxHP != 300 ||
			m.MapID != "cave" {
			t.Fatalf(
				"%s: Robin registered again as %+v, want online, a level 9 magician, 40/300 HP, in the cave",
				step.name,
				m,
			)
		}
	}
}

// A login writes presence and nothing the world reports: every way in ends with the world's values on the row, never the login's.
func TestALoginLeavesWhatOnlyTheWorldReports(t *testing.T) {
	world := func(f *fixture, id kernel.CharacterID) { // the world's report, its join's
		must(
			t,
			f.svc.Update(
				f.ctx,
				application.MemberUpdate{
					ID:      id,
					MapID:   "test_region",
					Channel: 2,
					Class:   "magician",
					Level:   9,
					HP:      40,
					MaxHP:   300,
				},
			),
		)
	}
	login := func(f *fixture, id kernel.CharacterID, conn string, seq uint64) {
		must(t, f.svc.Online(f.ctx, model.Member{ID: id, Name: "Robin", Connection: conn, JoinSeq: seq}))
	}
	for name, enter := range map[string]func(f *fixture, id kernel.CharacterID){
		"a first login, the world's report first": func(f *fixture, id kernel.CharacterID) {
			world(f, id)
			login(f, id, "c-Robin-1", 1)
		},
		"a first login, the login first": func(f *fixture, id kernel.CharacterID) {
			login(f, id, "c-Robin-1", 1)
			world(f, id)
		},
		"a rejoin through a new connection": func(f *fixture, id kernel.CharacterID) {
			login(f, id, "c-Robin-1", 1)
			world(f, id)
			must(t, f.svc.Offline(f.ctx, id, "c-Robin-1"))
			login(f, id, "c-Robin-2", 2)
		},
		"a login after the world reported a channel (the channel is not reset)": func(f *fixture, id kernel.CharacterID) {
			login(f, id, "c-Robin-1", 1)
			must(t, f.svc.Offline(f.ctx, id, "c-Robin-1"))
			world(f, id) // the new login's join, ahead of its Online
			login(f, id, "c-Robin-2", 2)
		},
		"the same connection registered again": func(f *fixture, id kernel.CharacterID) {
			login(f, id, "c-Robin-1", 1)
			world(f, id)
			login(f, id, "c-Robin-1", 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := kernel.NewCharacterID()
			f.ids["Robin"], f.name[id] = id, "Robin"
			enter(f, id)
			m, ok := f.store.Member(id)
			if !ok {
				t.Fatal("Robin has no row")
			}
			if !m.Online || m.Class != "magician" || m.Level != 9 || m.HP != 40 || m.MaxHP != 300 ||
				m.MapID != "test_region" || m.Channel != 2 {
				t.Fatalf("Robin's row %+v; want online with the world's values", m)
			}
		})
	}
}

// After a match logout the world's report of the next login's join, on the return map, is what the row shows: the login never names a map, and the arena the member left from stands only until the join's report.
func TestTheNextLoginAfterAMatchShowsTheReturnMap(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	robin := f.id("Robin")
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: robin, MapID: "arena_1", Class: "magician", Level: 9, HP: 40, MaxHP: 300},
		),
	) // in the match
	must(t, f.svc.Offline(f.ctx, robin, "c-Robin"))
	must(t, f.svc.Online(f.ctx, model.Member{ID: robin, Name: "Robin", Connection: "c-Robin-2", JoinSeq: 2}))
	if m, _ := f.store.Member(robin); m.MapID != "arena_1" {
		t.Fatalf("the login set the map to %q; only the world does", m.MapID)
	}
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: robin, MapID: "forest", Class: "magician", Level: 9, HP: 300, MaxHP: 300},
		),
	) // the join, on the return map
	if m, _ := f.store.Member(robin); m.MapID != "forest" || !m.Online {
		t.Fatalf("after the join's report Robin's row is %+v; want online on the return map", m)
	}
}

// A report carries the member's map: an invite needs the inviter's to be known, so two members the world has not reported yet, both on no map, cannot party.
func TestTwoMembersTheWorldHasNotReportedCannotParty(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"Ayla", "Robin"} {
		id := kernel.NewCharacterID()
		f.ids[n], f.name[id] = id, n
		must(t, f.svc.Online(f.ctx, model.Member{ID: id, Name: n, Connection: "c-" + n}))
	}
	if _, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin")); !errors.Is(err, kernel.ErrTargetNotOnMap) {
		t.Fatalf("an invite between two unreported members: %v", err)
	}
}

// A connection that closes after the player reconnected through another one does not take them offline.
func TestAnOfflineFromAReplacedConnectionChangesNothing(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	must(
		t,
		f.svc.Online(f.ctx, model.Member{ID: f.id("Robin"), Name: "Robin", MapID: "forest", Connection: "c-Robin-2"}),
	)
	f.rec.reset()
	must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin"))
	if n := len(f.rec.states); n != 0 {
		t.Fatalf("the party was told of %d changes by a stale Offline", n)
	}
	must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin-2"))
	if last := f.rec.last(); last.party == nil || last.party.Members[1].Online {
		t.Fatalf("after the current connection closed: %+v", last)
	}
}

// A late Online from a join older than the member's current one, such as an ended tab's re-registration, takes nothing back, deliveries included.
func TestALateOnlineFromAnOlderJoinChangesNothing(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	must(
		t,
		f.svc.Online(
			f.ctx,
			model.Member{ID: f.id("Robin"), Name: "Robin", MapID: "forest", Connection: "c-Robin-2", JoinSeq: 2},
		),
	)
	must(
		t,
		f.svc.Online(
			f.ctx,
			model.Member{ID: f.id("Robin"), Name: "Robin", MapID: "town", Connection: "c-Robin", JoinSeq: 1},
		),
	)
	must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin"))
	p, ok := f.of(t, f.id("Ayla"))
	if !ok {
		t.Fatal("the party is gone")
	}
	for _, m := range p.Members {
		if m.ID == f.id("Robin") && (!m.Online || m.MapID != "forest") {
			t.Fatalf("Robin %+v; want online in the forest, through the newer connection", m)
		}
	}
	if conn := f.rec.route(f.id("Robin")); conn != "c-Robin-2" {
		t.Fatalf("Robin's deliveries go to %q; want the newer connection", conn)
	}
}

// What the world reports of a player social does not know yet, as after a restart, is kept for their login, whose own values are older.
func TestWhatTheWorldReportsBeforeALoginLandsIsKept(t *testing.T) {
	f := newFixture(t, "Ayla")
	id := kernel.NewCharacterID()
	f.ids["Bruno"], f.name[id] = id, "Bruno"
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: id, MapID: "forest", Class: "bowman", Level: 7, HP: 120, MaxHP: 300},
		),
	)
	must(
		t,
		f.svc.Online(
			f.ctx,
			model.Member{
				ID:         id,
				Name:       "Bruno",
				Class:      "beginner",
				Level:      5,
				HP:         300,
				MaxHP:      300,
				MapID:      "town",
				Connection: "c-Bruno",
			},
		),
	)
	f.invite(t, "Ayla", "Bruno") // on Ayla's map, the forest, as the world reported
	if m := f.rec.last().party.Members[1]; !m.Online || m.Class != "bowman" || m.Level != 7 || m.HP != 120 ||
		m.MapID != "forest" ||
		m.Name != "Bruno" {
		t.Fatalf("member %+v; want online with what the world reported", m)
	}
}

// One the world reported, as after a restart, but whose login has not landed is no inviter yet: social has no name to send.
func TestAnInviteFromAPlayerNotYetRegisteredIsRefused(t *testing.T) {
	f := newFixture(t, "Ayla")
	bruno := kernel.NewCharacterID()
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: bruno, MapID: "forest", Class: "warrior", Level: 7, HP: 120, MaxHP: 300},
		),
	)
	if _, err := f.svc.Invite(f.ctx, bruno, f.id("Ayla")); !errors.Is(err, kernel.ErrTargetNotOnMap) {
		t.Fatalf("invite from a reported player not registered yet: %v", err)
	}
	if len(f.rec.invites) != 0 {
		t.Fatalf("Ayla was sent %+v", f.rec.invites)
	}
}

func TestMembershipsVisitsEveryPartyOnce(t *testing.T) {
	f := newFixture(t, "ann", "bo", "cy", "di", "ed")
	f.invite(t, "ann", "bo")
	f.invite(t, "cy", "di")
	var seen [][]kernel.CharacterID
	parties := map[model.PartyID]bool{}
	must(t, f.svc.Memberships(f.ctx, func(party model.PartyID, members []kernel.CharacterID) {
		seen = append(seen, members)
		parties[party] = true
	}))
	if len(seen) != 2 || len(parties) != 2 || parties[model.PartyID{}] {
		t.Fatalf("visited %d parties under IDs %v, want 2 under their own", len(seen), parties)
	}
	got := map[kernel.CharacterID]int{}
	for _, members := range seen {
		if len(members) != 2 {
			t.Fatalf("members %v", members)
		}
		for _, id := range members {
			got[id]++
		}
	}
	for _, n := range []string{"ann", "bo", "cy", "di"} {
		if got[f.id(n)] != 1 {
			t.Fatalf("%s visited %d times", n, got[f.id(n)])
		}
	}
	if got[f.id("ed")] != 0 {
		t.Fatal("a character with no party was visited")
	}
}

func TestAnInviteRefusedForAFullPartyIsSpent(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin", "Cass", "Dinh", "Eve")
	f.invite(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Cass")
	inv, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Eve"))
	must(t, err)
	f.invite(t, "Ayla", "Dinh")
	if err := f.svc.Respond(f.ctx, f.id("Eve"), inv.ID, true); !errors.Is(err, kernel.ErrPartyFull) {
		t.Fatalf("joining a full party: %v", err)
	}
	if err := f.svc.Respond(f.ctx, f.id("Eve"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
		t.Fatalf("the refused invite again: %v", err)
	}
}

func TestAStoreFailureIsReturnedAndNobodyIsTold(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.rec.reset()
	broken := errors.New("store unavailable")
	f.store.fail = broken
	_, invErr := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Robin"))
	_, _, ofErr := f.svc.Of(f.ctx, f.id("Ayla"))
	for name, err := range map[string]error{
		"Online":      f.svc.Online(f.ctx, model.Member{ID: f.id("Ayla"), Name: "Ayla"}),
		"Invite":      invErr,
		"Leave":       f.svc.Leave(f.ctx, f.id("Ayla")),
		"Of":          ofErr,
		"Memberships": f.svc.Memberships(f.ctx, func(model.PartyID, []kernel.CharacterID) {}),
	} {
		if !errors.Is(err, broken) {
			t.Errorf("%s: %v, want the store's error", name, err)
		}
	}
	if len(f.rec.states) != 0 || len(f.rec.invites) != 0 {
		t.Fatalf("notified %+v %+v", f.rec.states, f.rec.invites)
	}
}

// An invite holds only while its inviter leads the party it would join, or still leads none.
func TestAnInviteNeedsItsInviterToStillLead(t *testing.T) {
	t.Run("the inviter handed the lead on", func(t *testing.T) {
		f := newFixture(t, "Ayla", "Robin", "Cass")
		f.invite(t, "Ayla", "Robin")
		inv, err := f.svc.Invite(f.ctx, f.id("Ayla"), f.id("Cass"))
		must(t, err)
		must(t, f.svc.Promote(f.ctx, f.id("Ayla"), f.id("Robin")))
		if err := f.svc.Respond(f.ctx, f.id("Cass"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
			t.Fatalf("accepting after the promotion: %v", err)
		}
		if _, ok := f.of(t, f.id("Cass")); ok {
			t.Fatal("Cass joined a party whose leader never invited her")
		}
	})
	t.Run("the inviter joined someone else's party", func(t *testing.T) {
		f := newFixture(t, "Dana", "Eli", "Ayla")
		inv, err := f.svc.Invite(f.ctx, f.id("Dana"), f.id("Eli"))
		must(t, err)
		f.invite(t, "Ayla", "Dana")
		if err := f.svc.Respond(f.ctx, f.id("Eli"), inv.ID, true); !errors.Is(err, kernel.ErrInviteExpired) {
			t.Fatalf("accepting after the inviter joined Ayla: %v", err)
		}
		if _, ok := f.of(t, f.id("Eli")); ok {
			t.Fatal("Eli joined Ayla's party, which Ayla never invited him to")
		}
	})
}

// Registering tells the member their party, or that they have none, so a login never shows a party lost while away.
func TestRegisteringTellsTheMemberTheirParty(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	must(t, f.svc.Offline(f.ctx, f.id("Robin"), "c-Robin"))
	must(t, f.svc.Kick(f.ctx, f.id("Ayla"), f.id("Robin"))) // the empty party sent to Robin finds no connection
	f.rec.reset()
	must(
		t,
		f.svc.Online(f.ctx, model.Member{ID: f.id("Robin"), Name: "Robin", MapID: "forest", Connection: "c-Robin-2"}),
	)
	if last := f.rec.last(); last.party != nil || !equal(f.names(last.to), []string{"Robin"}) {
		t.Fatalf("Robin, kicked while away, was told %+v", last)
	}
	f.rec.reset()
	must(t, f.svc.Online(f.ctx, model.Member{ID: f.id("Ayla"), Name: "Ayla", MapID: "forest", Connection: "c-Ayla-2"}))
	if last := f.rec.last(); last.party == nil || !equal(f.names(last.to), []string{"Ayla"}) ||
		last.party.Leader != f.id("Ayla") {
		t.Fatalf("Ayla, leading a party of one, was told %+v", last)
	}
}

// Every character ever seen online would stay in memory; one offline and without a party is forgotten once it has been long enough.
func TestMembersOfflineWithoutAPartyAreForgotten(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin", "Cass", "Dee")
	f.invite(t, "Ayla", "Robin")
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: f.id("Cass"), MapID: "forest", Class: "warrior", Level: 9, HP: 50, MaxHP: 300},
		),
	)
	for _, n := range []string{"Robin", "Cass", "Dee"} {
		must(t, f.svc.Offline(f.ctx, f.id(n), "c-"+n))
	}
	must(t, f.svc.Online(f.ctx, model.Member{ID: f.id("Dee"), Name: "Dee", Connection: "c-Dee-2"})) // back since
	if n, err := f.svc.PruneMembers(f.ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("pruned %d (%v) before anyone was offline that long", n, err)
	}
	// Only Cass: Ayla and Dee are online, and Robin's party still lists him.
	if n, err := f.svc.PruneMembers(f.ctx, time.Now().Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("pruned %d (%v), want Cass alone", n, err)
	}
	if !f.sameParty(t, f.id("Ayla"), f.id("Robin")) {
		t.Fatal("Robin left his party by being forgotten")
	}
	if n, err := f.svc.PruneMembers(f.ctx, time.Now().Add(1000*time.Hour)); err != nil || n != 0 {
		t.Fatalf("pruned %d (%v) a thousand hours on; Robin, offline in a party, is never forgotten", n, err)
	}
	// Forgotten, Cass registering through the same connection starts afresh, not from what the world reported.
	must(t, f.svc.Online(f.ctx, model.Member{ID: f.id("Cass"), Name: "Cass", Connection: "c-Cass"}))
	must(
		t,
		f.svc.Update(f.ctx, application.MemberUpdate{ID: f.id("Cass"), MapID: "forest", Level: 2, HP: 100, MaxHP: 100}),
	)
	f.invite(t, "Ayla", "Cass")
	if m := f.rec.last().party.Members[2]; m.ID != f.id("Cass") || m.Level != 2 {
		t.Fatalf("Cass joined as %+v, want level 2", m)
	}
	if n, err := f.svc.PruneMembers(f.ctx, time.Now().Add(time.Second)); err != nil || n != 0 {
		t.Fatalf("pruned %d (%v) on the second pass", n, err)
	}
}

// A world's report that changes nothing a party frame shows tells nobody, as a join's after its login does; one that does tells every member once. A login always tells, as its new connection hears its party only so.
func TestAnUnchangedReportSendsNoPartyState(t *testing.T) {
	f := newFixture(t, "Ayla", "Robin")
	f.invite(t, "Ayla", "Robin")
	robin := f.id("Robin")
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: robin, MapID: "cave", Class: "magician", Level: 9, HP: 40, MaxHP: 300},
		),
	)
	f.rec.reset()
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: robin, MapID: "cave", Class: "magician", Level: 9, HP: 40, MaxHP: 300},
		),
	)
	if n := len(f.rec.states); n != 0 {
		t.Fatalf("%d party states for a report that changed nothing; want none", n)
	}
	must(
		t,
		f.svc.Update(
			f.ctx,
			application.MemberUpdate{ID: robin, MapID: "cave", Class: "magician", Level: 9, HP: 39, MaxHP: 300},
		),
	)
	if n := len(f.rec.states); n != 1 || f.rec.last().party.Members[1].HP != 39 {
		t.Fatalf("party states %+v for a lost HP point; want one saying 39", f.rec.states)
	}
	f.rec.reset()
	must(
		t,
		f.svc.Online(
			f.ctx,
			model.Member{
				ID:         robin,
				Name:       "Robin",
				Class:      "magician",
				Level:      9,
				HP:         39,
				MaxHP:      300,
				MapID:      "cave",
				Connection: "c-Robin",
				JoinSeq:    1,
			},
		),
	)
	if n := len(f.rec.states); n != 1 {
		t.Fatalf("%d party states for a login changing nothing shown; want one, for its connection", n)
	}
}
