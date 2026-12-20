package social

import (
	"context"
	"unicode/utf8"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
)

// Chat cleans and rate-limits a line, and delivers a party line to every member; a map line goes back to the caller.
func (m *Module) Chat(ctx context.Context, l Line) (Message, error) {
	channel := model.Channel(l.Channel)
	if channel != model.ChannelMap && channel != model.ChannelParty {
		return Message{}, kernel.ErrBadChatChannel
	}
	text := model.CleanLine(l.Text)
	if model.Blank(text) {
		return Message{}, kernel.ErrChatEmpty
	}
	if utf8.RuneCountInString(text) > m.lineMax {
		return Message{}, kernel.ErrChatTooLong
	}
	if !m.limiter.Allow(l.From.String()) {
		return Message{}, kernel.ErrChatRateLimited
	}
	msg := model.Message{Channel: channel, Sender: l.From, SenderName: l.FromName, Text: text}
	if channel == model.ChannelParty {
		members, err := m.members(ctx, l.From)
		if err != nil {
			return Message{}, err
		}
		if len(members) == 0 {
			return Message{}, kernel.ErrChatNoParty
		}
		for _, id := range members {
			m.send(id, ChatLine{To: id, Sender: msg.Sender, SenderName: msg.SenderName, Text: msg.Text})
		}
	}
	return messageOf(msg), nil
}
