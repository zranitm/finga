// Package social turns what the social module tells a player into the client's messages.
package social

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/social"
)

// Push is the social module's Push.
type Push struct{}

var _ social.Push = Push{}

// New is the social module's Push.
func New() Push { return Push{} }

// ChatLine is a party's line.
func (Push) ChatLine(p social.ChatLine) any { return chatLine(p) }

// Invited is an invite to a party.
func (Push) Invited(p social.Invited) any { return invited(p) }

// PartyState is the player's party, none when they have none.
func (Push) PartyState(p social.PartyState) any { return partyState(p) }

// chatLine is a party's line: the social module delivers those, and the world a map's.
func chatLine(p social.ChatLine) *clientv1.ChatMessage {
	return &clientv1.ChatMessage{
		Channel:    clientv1.ChatChannel_CHAT_CHANNEL_PARTY,
		Sender:     p.Sender.String(),
		SenderName: p.SenderName,
		Text:       p.Text,
	}
}

func invited(p social.Invited) *clientv1.PartyInvited {
	return &clientv1.PartyInvited{InviteId: p.Invite.String(), From: p.From.String(), FromName: p.FromName}
}

// partyState is the player's party, none when they have none.
func partyState(p social.PartyState) *clientv1.PartyState {
	return &clientv1.PartyState{Party: partyView(p.Party)}
}

func partyView(p *social.Party) *clientv1.PartyView {
	if p == nil {
		return nil
	}
	v := &clientv1.PartyView{Leader: p.Leader.String(), Members: make([]*clientv1.PartyMember, 0, len(p.Members))}
	for _, m := range p.Members {
		v.Members = append(v.Members, &clientv1.PartyMember{
			CharacterId: m.ID.String(),
			Name:        m.Name,
			Class:       m.Class.String(),
			Level:       int32(m.Level),
			Hp:          int32(m.HP),
			MaxHp:       int32(m.MaxHP),
			MapId:       m.MapID,
			Channel:     uint32(m.Channel),
			Online:      m.Online, //nolint:gosec // small
		})
	}
	return v
}
