package social

import (
	"context"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/social"
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/players"
)

// Social is the social module as the client's party messages call it.
type Social interface {
	Invite(ctx context.Context, from, to kernel.CharacterID) (social.InviteID, error)
	Respond(ctx context.Context, who kernel.CharacterID, invite social.InviteID, accept bool) error
	LeaveParty(ctx context.Context, who kernel.CharacterID) error
	Kick(ctx context.Context, leader, target kernel.CharacterID) error
	Promote(ctx context.Context, leader, target kernel.CharacterID) error
}

// Chat cleans a line through the social module and hands a map line to the world, which takes two modules, so the account's flow does it.
type Chat interface {
	Chat(ctx context.Context, s *players.Connection, channel model.ChatChannel, text string) error
}

// ws is the module's client messages: client to server.
type ws struct {
	social Social
	chat   Chat
}

// WSRoutes adds the module's client messages to a Receiver.
func WSRoutes(s Social, chat Chat) transport.Routes {
	h := &ws{social: s, chat: chat}
	return func(r *transport.Receiver) {
		r.Handle(
			"PartyInvite",
			h.partyInvite,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitParty, Traces: true},
		)
		r.Handle(
			"PartyRespond",
			h.partyRespond,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitParty, Traces: true},
		)
		r.Handle(
			"PartyLeave",
			h.partyLeave,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitParty, Traces: true},
		)
		r.Handle(
			"PartyKick",
			h.partyKick,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitParty, Traces: true},
		)
		r.Handle(
			"PartyPromote",
			h.partyPromote,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitParty, Traces: true},
		)
		// The social module answers chat_rate_limited itself; the transport's limit, above its bucket, only bounds a flood before it fills the queue and the trace store.
		r.Handle(
			"ChatSend",
			h.chatSend,
			transport.Route{Queue: transport.Commands, Limit: transport.LimitChat, Traces: true},
		)
	}
}

func (h *ws) partyInvite(c *transport.Context, in *clientv1.PartyInvite) (any, error) {
	to, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	_, err = h.social.Invite(c.Ctx, c.Session.Session().Character(), to)
	return nil, err
}

func (h *ws) partyRespond(c *transport.Context, in *clientv1.PartyRespond) (any, error) {
	invite, err := social.ParseInviteID(in.GetInviteId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Respond(c.Ctx, c.Session.Session().Character(), invite, in.GetAccept())
}

func (h *ws) partyLeave(c *transport.Context, _ *clientv1.PartyLeave) (any, error) {
	return nil, h.social.LeaveParty(c.Ctx, c.Session.Session().Character())
}

func (h *ws) partyKick(c *transport.Context, in *clientv1.PartyKick) (any, error) {
	target, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Kick(c.Ctx, c.Session.Session().Character(), target)
}

func (h *ws) partyPromote(c *transport.Context, in *clientv1.PartyPromote) (any, error) {
	target, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Promote(c.Ctx, c.Session.Session().Character(), target)
}

func (h *ws) chatSend(c *transport.Context, in *clientv1.ChatSend) (any, error) {
	return nil, h.chat.Chat(c.Ctx, c.Session.Session(), channelsFromClient[in.GetChannel()], in.GetText())
}

// channelsFromClient maps the client's channels to the server's; any other is no channel, which the social module refuses.
var channelsFromClient = map[clientv1.ChatChannel]model.ChatChannel{
	clientv1.ChatChannel_CHAT_CHANNEL_MAP:   model.ChatMap,
	clientv1.ChatChannel_CHAT_CHANNEL_PARTY: model.ChatParty,
}
