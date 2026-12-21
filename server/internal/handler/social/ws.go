package social

import (
	"context"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/handler/transport/ws"
	"finga/internal/model/kernel"
)

// Social is the social module as the client's party messages call it.
type Social interface {
	Invite(ctx context.Context, from, to kernel.CharacterID) (social.InviteID, error)
	Respond(ctx context.Context, who kernel.CharacterID, invite social.InviteID, accept bool) error
	LeaveParty(ctx context.Context, who kernel.CharacterID) error
	Kick(ctx context.Context, leader, target kernel.CharacterID) error
	Promote(ctx context.Context, leader, target kernel.CharacterID) error
}

// Chat is the social module's chat: it cleans and rate-limits a line, and delivers a party line itself.
type Chat interface {
	Chat(ctx context.Context, l social.Line) (social.Message, error)
}

// Says is the world module's map chat: a cleaned map line goes to the player's map, fire and forget.
type Says interface {
	Say(ctx context.Context, p world.Presence, name, text string) error
}

// ws is the module's client messages: client to server.
type wsHandler struct {
	social Social
	chat   Chat
	says   Says
}

// WSRoutes adds the module's client messages to a Server.
func WSRoutes(s Social, chat Chat, says Says) ws.Routes {
	h := &wsHandler{social: s, chat: chat, says: says}
	return func(r *ws.Server) {
		r.Handle(
			"PartyInvite",
			h.partyInvite,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitParty, Use: r.Default()},
		)
		r.Handle(
			"PartyRespond",
			h.partyRespond,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitParty, Use: r.Default()},
		)
		r.Handle(
			"PartyLeave",
			h.partyLeave,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitParty, Use: r.Default()},
		)
		r.Handle(
			"PartyKick",
			h.partyKick,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitParty, Use: r.Default()},
		)
		r.Handle(
			"PartyPromote",
			h.partyPromote,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitParty, Use: r.Default()},
		)
		// The social module answers chat_rate_limited itself; the transport's limit, above its bucket, only bounds a flood before it fills the queue and the trace store.
		r.Handle(
			"ChatSend",
			h.chatSend,
			ws.Route{Queue: ws.Commands, Limit: ws.LimitChat, Use: r.Default()},
		)
	}
}

func (h *wsHandler) partyInvite(c *ws.Context, in *clientv1.PartyInvite) (*clientv1.Response, error) {
	to, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	_, err = h.social.Invite(c.Ctx, c.Session.Session().Character(), to)
	return nil, err
}

func (h *wsHandler) partyRespond(c *ws.Context, in *clientv1.PartyRespond) (*clientv1.Response, error) {
	invite, err := social.ParseInviteID(in.GetInviteId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Respond(c.Ctx, c.Session.Session().Character(), invite, in.GetAccept())
}

func (h *wsHandler) partyLeave(c *ws.Context, _ *clientv1.PartyLeave) (*clientv1.Response, error) {
	return nil, h.social.LeaveParty(c.Ctx, c.Session.Session().Character())
}

func (h *wsHandler) partyKick(c *ws.Context, in *clientv1.PartyKick) (*clientv1.Response, error) {
	target, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Kick(c.Ctx, c.Session.Session().Character(), target)
}

func (h *wsHandler) partyPromote(c *ws.Context, in *clientv1.PartyPromote) (*clientv1.Response, error) {
	target, err := kernel.ParseCharacterID(in.GetCharacterId())
	if err != nil {
		return nil, err
	}
	return nil, h.social.Promote(c.Ctx, c.Session.Session().Character(), target)
}

// chatSend cleans the line through the social module, which delivers a party line itself; a map line goes to the world.
func (h *wsHandler) chatSend(c *ws.Context, in *clientv1.ChatSend) (*clientv1.Response, error) {
	s := c.Session.Session()
	sender := s.Player()
	line := social.Line{
		From:     sender.ID,
		FromName: sender.Name,
		Channel:  channelsFromClient[in.GetChannel()],
		Text:     in.GetText(),
	}
	msg, err := h.chat.Chat(c.Ctx, line)
	if err != nil {
		return nil, err
	}
	if msg.Channel == social.ChannelMap {
		_ = h.says.Say(
			c.Ctx,
			world.Presence{Character: s.Character(), Conn: s.ConnID()},
			sender.Name,
			msg.Text,
		) // fire and forget, as every world command
	}
	return nil, nil
}

// channelsFromClient maps the client's channels to the server's; any other is no channel, which the social module refuses.
var channelsFromClient = map[clientv1.ChatChannel]social.Channel{
	clientv1.ChatChannel_CHAT_CHANNEL_MAP:   social.ChannelMap,
	clientv1.ChatChannel_CHAT_CHANNEL_PARTY: social.ChannelParty,
}
