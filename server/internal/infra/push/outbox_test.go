package push_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"finga/internal/infra/push/message"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/infra/push"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// The first end wins: racing ends (a session end and a newer Hello) send one Kicked, whose reason the close repeats.
func TestOnlyTheFirstEndIsSent(t *testing.T) {
	s := &socket{}
	o := push.NewOutbox(s, s, slog.New(slog.DiscardHandler))
	var wg sync.WaitGroup
	for _, r := range []model.EndReason{model.EndSessionExpired, model.EndLoggedInElsewhere, model.EndServerRestart, model.EndRejoinFailed} {
		wg.Go(func() { o.Finish(message.Ending(r)) })
	}
	wg.Go(func() { o.Finish(message.Kick(clientv1.KickReason_KICK_REASON_UNAUTHENTICATED)) })
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sent) > 1 {
		t.Fatalf("sent %d messages, want at most one Kicked: %+v", len(s.sent), s.sent)
	}
	if len(s.sent) == 1 {
		why := strings.ToLower(
			strings.TrimPrefix(s.sent[0].Data.(*clientv1.Kicked).GetReason().String(), "KICK_REASON_"),
		)
		if s.why != why {
			t.Fatalf("Kicked %s, but closed as %q", why, s.why)
		}
	}
}

// Once a connection ends nothing more is sent: its Kicked is the last message, whatever sends race it.
func TestNothingFollowsTheEnd(t *testing.T) {
	s := &socket{}
	o := push.NewOutbox(s, s, slog.New(slog.DiscardHandler))
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				o.Deliver(model.Delivery{Event: &clientv1.Pong{}})
				o.Reply("", &clientv1.Pong{})
			}
		})
	}
	o.Finish(message.Ending(model.EndServerRestart))
	close(stop)
	wg.Wait()
	o.Deliver(model.Delivery{Event: &clientv1.Pong{}})
	o.Reply("r-1", &clientv1.Response{Ok: true})
	o.Welcome(&clientv1.Welcome{}, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	if last := s.sent[len(s.sent)-1]; last.Type != "Kicked" {
		t.Fatalf("%s sent after Kicked", last.Type)
	}
}

// The wire forms of a sheet and a bow with every field set, which the world events' tests build their inputs for.
var (
	wireSheet = &clientv1.StatSheet{
		Primary:     &clientv1.Stats{Str: 5, Dex: 13, Int: 4, Agi: 10, Vit: 5},
		PrimaryWorn: &clientv1.Stats{Dex: 1},
		Derived: &clientv1.DerivedStats{
			PhysicalAttack:  41.5,
			MagicAttack:     8,
			PhysicalDefense: 3,
			MagicDefense:    4.5,
			Accuracy:        30,
			Evasion:         12.5,
			CritRate:        0.1,
			CritDamage:      1.5,
			Penetration:     0.05,
			HpRegen:         0.25,
			CooldownSpeed:   0.01,
			MoveSpeed:       0.014,
			MaxHp:           135,
		},
		DerivedWorn: &clientv1.DerivedStats{
			PhysicalAttack:  11.5,
			MagicAttack:     0.5,
			PhysicalDefense: 3,
			MagicDefense:    1,
			Accuracy:        2,
			Evasion:         0.5,
			CritRate:        0.01,
			CritDamage:      0.1,
			Penetration:     0.05,
			HpRegen:         0.1,
			CooldownSpeed:   0.005,
			MoveSpeed:       0.01,
			MaxHp:           30,
		},
		Points:            &clientv1.Points{Unspent: 2, Spent: &clientv1.Stats{Dex: 1, Agi: 2}, FreeResetLeft: true},
		AttackLengthTicks: 16,
		PrimarySkills:     &clientv1.Stats{Vit: 1},
		DerivedSkills:     &clientv1.DerivedStats{HpRegen: 0.6, MaxHp: 10},
		Skills:            &clientv1.SkillPoints{Unspent: 3, Invested: map[string]int32{"second_wind": 1, "strike": 4}},
		Buffs: []*clientv1.BuffView{
			{Skill: "iron_body", LeftMs: 12400, Points: 3},
			{Skill: "war_cry", LeftMs: 8250, Points: 4, From: "p-2"},
		},
	}
	wireBow = &clientv1.ItemView{ItemId: "i-2", Template: "short_bow", Quantity: 1, Stats: &clientv1.ItemStats{
		Str:             1,
		Dex:             2,
		Int:             3,
		Agi:             4,
		Vit:             5,
		PhysicalAttack:  6,
		MagicAttack:     7,
		PhysicalDefense: 8,
		MagicDefense:    9,
		MaxHp:           10,
		Accuracy:        11,
		Evasion:         12,
		CritRate:        13,
		CritDamage:      14,
		Penetration:     15,
		HpRegen:         16,
		CooldownSpeed:   17,
		MoveSpeed:       18,
	}}
)

// A message a module made goes out as it is, with its tick, and nothing else is built for it.
func TestAMessageTheModuleMadeIsSentAsItIs(t *testing.T) {
	s := &socket{}
	msg := &clientv1.Damage{Source: "m:7", Target: "p:" + id(1).String(), Amount: 4}
	push.NewOutbox(s, s, slog.New(slog.DiscardHandler)).
		Deliver(model.Delivery{Tick: 9, Event: msg})
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sent) != 1 || s.sent[0].Data != msg || s.sent[0].Tick != 9 || s.sent[0].Type != "Damage" {
		t.Fatalf("sent %+v, want the Damage as it was made, at tick 9", s.sent)
	}
	if s.counted[0] != "Damage" {
		t.Fatalf("counted %v, want the Damage", s.counted)
	}
}

// The players sent a frame's part share one encoding of it; each message adds only its player's own fields.
func TestAFramesPlayersShareEachPartsEncoding(t *testing.T) {
	frames := message.NewCache()
	frame := &world.Frame{
		Parts: []world.Part{{Players: []world.PlayerView{{ID: id(1)}}}, {Mobs: []world.MobView{{ID: 2}}}},
	}
	next := &world.Frame{Parts: []world.Part{{}}}
	shared := func(f *world.Frame, parts []int, ack uint32) []*wsconn.Shared {
		t.Helper()
		s := &socket{}
		framed := model.Delivery{Tick: 9, Event: world.Framed{Frame: f, To: world.Recipient{Parts: parts, AckSeq: ack}}}
		push.World(push.NewOutbox(s, s, slog.New(slog.DiscardHandler)), frames, framed)
		sp, ok := s.sent[0].Data.(wsconn.Spliced)
		if !ok || !proto.Equal(sp.Own, &clientv1.Delta{AckSeq: ack}) || len(sp.Shared) != len(parts) {
			t.Fatalf("sent %+v", s.sent[0].Data)
		}
		return sp.Shared
	}
	a, c, b := shared(frame, []int{0}, 1), shared(frame, []int{1}, 2), shared(frame, []int{1, 0}, 3)
	if a[0] != b[1] || b[0] == b[1] || c[0] != b[0] {
		t.Fatal("two players sent one part got two encodings of it, or two parts shared one")
	}
	if shared(next, []int{0}, 1)[0] == a[0] {
		t.Fatal("another frame reused this one's encoding")
	}
	if shared(frame, []int{0}, 4)[0] != a[0] {
		t.Fatal("a frame's encoding was lost to another map's frame sent between its players")
	}
}

func TestAWelcomeWithNoTokenIsMeasuredAsARejoins(t *testing.T) {
	s := &socket{}
	o := push.NewOutbox(s, s, slog.New(slog.DiscardHandler))
	o.Welcome(&clientv1.Welcome{Token: "t-1", MapId: "town"}, nil)
	o.Welcome(&clientv1.Welcome{MapId: "town"}, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.welcomes) != 2 || !strings.HasPrefix(s.welcomes[0], "login ") ||
		!strings.HasPrefix(s.welcomes[1], "rejoin ") {
		t.Fatalf("welcomes measured %v", s.welcomes)
	}
}

type socket struct {
	mu       sync.Mutex
	sent     []wsconn.Message
	counted  []string
	welcomes []string // "<kind> <bytes>", one a Welcome
	code     int
	why      string
}

func (s *socket) MessageOut(msgType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counted = append(s.counted, msgType)
}

func (s *socket) WelcomeSent(kind string, bytes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.welcomes = append(s.welcomes, fmt.Sprintf("%s %d", kind, bytes))
}

func (s *socket) ID() string { return "c-1" }

// Send keeps m as the connection's writer would make it: a deferred message is resolved, or skipped when it cannot be made.
func (s *socket) Send(m wsconn.Message) error {
	if d, ok := m.Data.(wsconn.Deferred); ok {
		data, ok := d.Resolve()
		if !ok {
			return nil
		}
		m.Data = data
		switch msg := data.(type) {
		case proto.Message:
			m.Type = string(msg.ProtoReflect().Descriptor().Name())
		case wsconn.Spliced:
			m.Type = string(msg.Own.ProtoReflect().Descriptor().Name())
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	return nil
}

func (s *socket) Close(code int, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == 0 {
		s.code, s.why = code, why
	}
}

// A push that is no message is a bug in its module's Push: nothing is sent for it, and it is logged with its type, never dropped silently.
func TestAPushThatIsNoMessageIsLoggedWithItsType(t *testing.T) {
	type notAMessage struct{}
	for name, event := range map[string]any{"a value of no message type": notAMessage{}, "nothing": nil} {
		s, logs := &socket{}, &bytes.Buffer{}
		push.NewOutbox(s, s, slog.New(slog.NewJSONHandler(logs, nil))).
			Deliver(model.Delivery{Tick: 9, Event: event})
		s.mu.Lock()
		sent := len(s.sent)
		s.mu.Unlock()
		if sent != 0 || !strings.Contains(logs.String(), `"level":"ERROR"`) ||
			!strings.Contains(logs.String(), `"push":`) {
			t.Errorf(
				"%s: sent %d and logged %q; want nothing sent and an error naming the push's type",
				name,
				sent,
				logs,
			)
		}
	}
}
