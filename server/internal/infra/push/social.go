// Package push turns what the modules tell a player into the client's messages, and hands them to the player's outbox: each module's events, the Welcome a join answers with and the Kicked that ends a session. It holds no state and starts no goroutine.
package push

import (
	"fmt"

	"finga/internal/application/online"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/social"
	model "finga/internal/model/players"
)

// Social tells the player one of the social module's deliveries, as its client message; an event that is none of them is an error and tells nothing.
func Social(o online.Queue, event any) error {
	msg, err := socialMessage(event)
	if err != nil {
		return err
	}
	o.Deliver(model.Delivery{Event: msg})
	return nil
}

func socialMessage(event any) (proto.Message, error) {
	d, ok := event.(social.Delivery)
	if !ok {
		return nil, fmt.Errorf("push: %T is no social delivery", event)
	}
	switch d := d.(type) {
	case social.PartyState:
		return partyState(d), nil
	case social.Invited:
		return invited(d), nil
	case social.ChatLine:
		return chatLine(d), nil
	}
	return nil, fmt.Errorf("push: the social delivery %T has no message", d)
}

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
