package push

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// socket records what a connection sends and how it first closes.
type socket struct {
	mu   sync.Mutex
	sent []wsconn.Message
	code int
	why  string
}

func (s *socket) ID() string              { return "c-1" }
func (s *socket) MessageOut(string)       {}
func (s *socket) WelcomeSent(string, int) {}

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

// outboxOver is an outbox over a socket that keeps what it is given to send.
func outboxOver() (*Outbox, *socket) {
	s := &socket{}
	return NewOutbox(s, s, slog.New(slog.DiscardHandler)), s
}

// id is the character whose ID ends in n.
func id(n int) kernel.CharacterID {
	c, err := kernel.ParseCharacterID(fmt.Sprintf("00000000-0000-7000-8000-%012x", n))
	if err != nil {
		panic(err)
	}
	return c
}

// The reasons a session ends with are told as the protocol has them: three send Kicked and the close repeats its reason, any other closes as internal and sends nothing, so the client reconnects.
func TestEndingTellsTheClientWhyWhenTheProtocolHasAReason(t *testing.T) {
	tests := []struct {
		reason model.EndReason
		kicked clientv1.KickReason // unspecified: no Kicked, the client reconnects
		code   int
		why    string
	}{
		{
			model.EndLoggedInElsewhere,
			clientv1.KickReason_KICK_REASON_LOGGED_IN_ELSEWHERE,
			wsconn.CloseKicked,
			"logged_in_elsewhere",
		},
		{
			model.EndSessionExpired,
			clientv1.KickReason_KICK_REASON_SESSION_EXPIRED,
			wsconn.CloseKicked,
			"session_expired",
		},
		{model.EndServerRestart, clientv1.KickReason_KICK_REASON_SERVER_RESTART, wsconn.CloseKicked, "server_restart"},
		{
			model.EndDeliveryBacklog,
			clientv1.KickReason_KICK_REASON_UNSPECIFIED,
			wsconn.CloseInternal,
			"delivery_backlog",
		},
		{model.EndRejoinFailed, clientv1.KickReason_KICK_REASON_UNSPECIFIED, wsconn.CloseInternal, "rejoin_failed"},
		{model.EndWelcomeFailed, clientv1.KickReason_KICK_REASON_UNSPECIFIED, wsconn.CloseInternal, "welcome_failed"},
	}
	for _, tt := range tests {
		t.Run(string(tt.reason), func(t *testing.T) {
			o, s := outboxOver()
			o.Finish(Ending(tt.reason))
			s.mu.Lock()
			defer s.mu.Unlock()
			switch {
			case tt.kicked == clientv1.KickReason_KICK_REASON_UNSPECIFIED && len(s.sent) != 0:
				t.Fatalf("sent %+v before closing", s.sent)
			case tt.kicked != clientv1.KickReason_KICK_REASON_UNSPECIFIED &&
				(len(s.sent) != 1 || s.sent[0].Data.(*clientv1.Kicked).GetReason() != tt.kicked):
				t.Fatalf("sent %+v, want Kicked %s", s.sent, tt.kicked)
			}
			if s.code != tt.code || s.why != tt.why {
				t.Fatalf("closed %d %q, want %d %q", s.code, s.why, tt.code, tt.why)
			}
		})
	}
}

// A kick the handlers choose is Kicked with the reason, and the close is named for it in short.
func TestAKickIsNamedForItsReason(t *testing.T) {
	last, code, why := Kick(clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL)
	if k, ok := last.(*clientv1.Kicked); !ok || k.GetReason() != clientv1.KickReason_KICK_REASON_OUTDATED_PROTOCOL ||
		code != wsconn.CloseKicked || why != strings.ToLower("OUTDATED_PROTOCOL") {
		t.Fatalf("kicked %v closed %d %q", last, code, why)
	}
}

// Each delivery of the social and pvp modules reaches the client as its message, whole, with no tick; the players' own IDs are the wire's strings.
func TestEachDeliveryReachesTheClientAsItsMessage(t *testing.T) {
	p1, p2, to := id(1), id(2), id(3)
	party := &social.Party{
		Leader: p1,
		Members: []social.PartyMember{
			{
				ID:     p1,
				Name:   "Robin",
				Class:  "bowman",
				Level:  3,
				HP:     50,
				MaxHP:  105,
				MapID:  "forest",
				Online: true,
			},
		},
	}
	wireParty := &clientv1.PartyView{
		Leader: p1.String(),
		Members: []*clientv1.PartyMember{
			{
				CharacterId: p1.String(),
				Name:        "Robin",
				Class:       "bowman",
				Level:       3,
				Hp:          50,
				MaxHp:       105,
				MapId:       "forest",
				Online:      true,
			},
		},
	}
	invite, _ := social.ParseInviteID("00000000-0000-7000-8000-0000000000b1")
	tests := []struct {
		event any
		send  func(*Outbox, any) error
		want  proto.Message
	}{
		{
			social.ChatLine{To: to, Sender: p1, SenderName: "Robin", Text: "psst"},
			Social,
			&clientv1.ChatMessage{
				Channel:    clientv1.ChatChannel_CHAT_CHANNEL_PARTY,
				Sender:     p1.String(),
				SenderName: "Robin",
				Text:       "psst",
			},
		},
		{social.PartyState{To: to, Party: party}, Social, &clientv1.PartyState{Party: wireParty}},
		{social.PartyState{To: to}, Social, &clientv1.PartyState{}},
		{
			social.Invited{To: to, Invite: invite, From: p1, FromName: "Robin"},
			Social,
			&clientv1.PartyInvited{InviteId: invite.String(), From: p1.String(), FromName: "Robin"},
		},
		{
			pvp.PiecesAdded{
				Pieces: []pvp.RankPiece{{Piece: "helm_silver"}, {Piece: "helm_gold"}},
				Feats:  []pvp.FeatPiece{{Piece: "victors_horns"}},
			},
			Pvp,
			&clientv1.PiecesAdded{Pieces: []*clientv1.AddedPiece{
				{Id: "helm_silver", Cause: "rank"},
				{Id: "helm_gold", Cause: "rank"},
				{Id: "victors_horns", Cause: "feat"},
			}},
		},
		{
			pvp.Unqueued{Reason: pvp.UnqueueLapsed, By: []kernel.CharacterID{p2}},
			Pvp,
			&clientv1.PvpUnqueued{
				Reason: clientv1.PvpUnqueueReason_PVP_UNQUEUE_REASON_LAPSED,
				By:     []string{p2.String()},
			},
		},
		{
			pvp.Offered{Offer: "of-1", Mode: "team", Bots: 2, Until: 10 * time.Second},
			Pvp,
			&clientv1.PvpOffer{Offer: "of-1", Mode: "team", Bots: 2, UntilMs: 10000},
		},
		{
			pvp.OfferGone{Offer: "of-1", Reason: pvp.GoneLapsed, Requeued: true},
			Pvp,
			&clientv1.PvpOfferGone{
				Offer:    "of-1",
				Reason:   clientv1.PvpOfferGoneReason_PVP_OFFER_GONE_REASON_LAPSED,
				Requeued: true,
			},
		},
		{
			pvp.Ended{
				Mode:    "team",
				Outcome: pvp.Loss,
				Wins:    [2]int{2, 1},
				Rating: &pvp.RatingChange{
					Before:        1000,
					After:         968,
					RankBefore:    "bronze",
					RankAfter:     "iron",
					PlacementLeft: 4,
				},
				Left: true,
			},
			Pvp,
			&clientv1.MatchEnded{
				Mode:   "team",
				Result: clientv1.MatchOutcome_MATCH_OUTCOME_LOSS,
				Wins:   []int32{2, 1},
				Rating: &clientv1.PvpRatingChange{
					Before:        1000,
					After:         968,
					RankBefore:    "bronze",
					RankAfter:     "iron",
					PlacementLeft: 4,
				},
				Left: true,
			},
		},
		{ // a battle's score, and no rounds
			pvp.Ended{Mode: "battle", Outcome: pvp.Win, Battle: true, Wins: [2]int{1, 0}, Score: [2]int{1000, 640}},
			Pvp,
			&clientv1.MatchEnded{
				Mode:   "battle",
				Result: clientv1.MatchOutcome_MATCH_OUTCOME_WIN,
				Score:  []int32{1000, 640},
			},
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%T", tt.event), func(t *testing.T) {
			o, s := outboxOver()
			if err := tt.send(o, tt.event); err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if len(s.sent) != 1 {
				t.Fatalf("sent %d messages", len(s.sent))
			}
			m := s.sent[0]
			if name := string(tt.want.ProtoReflect().Descriptor().Name()); m.Type != name || m.Tick != 0 ||
				!proto.Equal(m.Data.(proto.Message), tt.want) {
				t.Fatalf("sent %s at tick %d: %v, want %s: %v", m.Type, m.Tick, m.Data, name, tt.want)
			}
		})
	}
}

// An event that is no delivery of the module is an error and sends nothing, never a silent drop.
func TestAnEventNoModuleDeliversIsAnErrorAndSendsNothing(t *testing.T) {
	for name, send := range map[string]func(*Outbox, any) error{"social": Social, "pvp": Pvp, "item": Item} {
		o, s := outboxOver()
		if err := send(o, struct{}{}); err == nil {
			t.Errorf("%s: an event of no module was sent", name)
		}
		s.mu.Lock()
		sent := len(s.sent)
		s.mu.Unlock()
		if sent != 0 {
			t.Errorf("%s: sent %d messages for it", name, sent)
		}
	}
}

// A Welcome without the world's or the item module's part is not built: the connection ends rather than the player seeing a screen with a module's part missing; the pvp part is optional, and a wrong one is an error.
func TestAWelcomeMissingAModulesPartIsNotBuilt(t *testing.T) {
	if _, err := Welcome(model.Welcome{World: world.View{}}); err == nil {
		t.Error("a Welcome with no inventory was built")
	}
	if _, err := Welcome(model.Welcome{Items: struct{}{}}); err == nil {
		t.Error("a Welcome with no world view was built")
	}
	if _, err := Welcome(model.Welcome{World: world.View{}, Items: struct{}{}}); err == nil {
		t.Error("a Welcome with a wrong inventory was built")
	}
}
