package social_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	application "finga/internal/application/social"
	model "finga/internal/model/social"
	"finga/internal/shared/kernel"
)

type fakeParties struct {
	members map[kernel.CharacterID][]kernel.CharacterID
}

func (f fakeParties) Members(_ context.Context, id kernel.CharacterID) ([]kernel.CharacterID, error) {
	return f.members[id], nil
}

func TestClean(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"hello there", "hello there"},
		{"  padded  ", "padded"},
		{"line\nbreak\ttab\x1b[31mred", "linebreaktab[31mred"}, // the escape goes; what follows is plain text
		{"<b>not html</b>", "<b>not html</b>"},                 // the client renders plain text; nothing to strip
		{"ünïcödé ✓", "ünïcödé ✓"},
		{"\x00\x7f", ""},
		{"left\u202Eright", "leftright"},       // a bidi override would turn what follows around
		{"zero\u200Bwidth\uFEFF", "zerowidth"}, // invisible characters hide what a line says
	} {
		if got := model.CleanLine(tt.in); got != tt.want {
			t.Errorf("Clean(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSend(t *testing.T) {
	ayla, robin, cass := kernel.NewCharacterID(), kernel.NewCharacterID(), kernel.NewCharacterID()
	parties := fakeParties{
		members: map[kernel.CharacterID][]kernel.CharacterID{ayla: {ayla, robin}, robin: {ayla, robin}},
	}
	svc := application.NewChatCases(application.ChatCasesDeps{Parties: parties, LineMax: 120})
	from := model.Sender{ID: ayla, Name: "Ayla"}
	ctx := t.Context()

	t.Run("a map line is cleaned and has no fixed recipients", func(t *testing.T) {
		msg, to, err := svc.Send(ctx, from, model.ChannelMap, "  hi\nall ")
		if err != nil || to != nil || msg.Text != "hiall" || msg.Channel != model.ChannelMap || msg.Sender != ayla ||
			msg.SenderName != "Ayla" {
			t.Fatalf("%+v %v %v", msg, to, err)
		}
	})
	t.Run("a party line goes to every member, the sender included", func(t *testing.T) {
		_, to, err := svc.Send(ctx, from, model.ChannelParty, "on me")
		if err != nil || len(to) != 2 || to[0] != ayla || to[1] != robin {
			t.Fatalf("%v %v", to, err)
		}
	})
	t.Run("a party line without a party", func(t *testing.T) {
		_, _, err := svc.Send(ctx, model.Sender{ID: cass, Name: "Cass"}, model.ChannelParty, "anyone?")
		if !errors.Is(err, kernel.ErrChatNoParty) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("the fourth line inside a second is rate limited, and a second later one more fits", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := application.NewChatCases(application.ChatCasesDeps{Parties: parties, LineMax: 120})
			for _, line := range []string{"one", "two", "three"} { // the burst is three
				if _, _, err := svc.Send(ctx, from, model.ChannelMap, line); err != nil {
					t.Fatalf("line %s: %v", line, err)
				}
			}
			_, _, err := svc.Send(ctx, from, model.ChannelMap, "four")
			if !errors.Is(err, kernel.ErrChatRateLimited) {
				t.Fatalf("fourth line: %v", err)
			}
			time.Sleep(time.Second)
			if _, _, err := svc.Send(ctx, from, model.ChannelMap, "five"); err != nil {
				t.Fatalf("after a second: %v", err)
			}
			if _, _, err := svc.Send(ctx, from, model.ChannelMap, "six"); !errors.Is(err, kernel.ErrChatRateLimited) {
				t.Fatalf("sixth line: %v", err)
			}
			// Another sender has their own bucket.
			if _, _, err := svc.Send(
				ctx,
				model.Sender{ID: robin, Name: "Robin"},
				model.ChannelMap,
				"me too",
			); err != nil {
				t.Fatalf("another sender: %v", err)
			}
		})
	})
	t.Run("length and emptiness are checked after cleaning, and never charge the limit", func(t *testing.T) {
		svc := application.NewChatCases(application.ChatCasesDeps{Parties: parties, LineMax: 120})
		if _, _, err := svc.Send(ctx, from, model.ChannelMap, strings.Repeat("é", 120)); err != nil {
			t.Fatalf("120 characters: %v", err)
		}
		if _, _, err := svc.Send(
			ctx,
			from,
			model.ChannelMap,
			strings.Repeat("a", 121),
		); !errors.Is(
			err,
			kernel.ErrChatTooLong,
		) {
			t.Fatalf("121 characters: %v", err)
		}
		if _, _, err := svc.Send(ctx, from, model.ChannelMap, " \n\t "); !errors.Is(err, kernel.ErrChatEmpty) {
			t.Fatalf("blank: %v", err)
		}
		if _, _, err := svc.Send(ctx, from, model.Channel("global"), "hi"); !errors.Is(err, kernel.ErrBadChatChannel) {
			t.Fatalf("unknown channel: %v", err)
		}
		for range 2 { // the refused lines cost nothing: two more fit the burst
			if _, _, err := svc.Send(ctx, from, model.ChannelMap, "ok"); err != nil {
				t.Fatalf("after refused lines: %v", err)
			}
		}
	})
	t.Run("a line that shows nothing is empty, and one rune that shows is enough", func(t *testing.T) {
		svc := application.NewChatCases(application.ChatCasesDeps{Parties: parties, LineMax: 120})
		for _, blank := range []string{"ㅤ", "ﾠ", "ᅟᅠ", "⠀⠀", "͏", "️", "ㅤ ⠀"} {
			if _, _, err := svc.Send(ctx, from, model.ChannelMap, blank); !errors.Is(err, kernel.ErrChatEmpty) {
				t.Errorf("%+q: %v, want empty", blank, err)
			}
		}
		for _, line := range []string{"ㅤa", "\U0001F44D️", "⠀."} {
			if _, _, err := svc.Send(ctx, from, model.ChannelMap, line); err != nil {
				t.Errorf("%+q: %v", line, err)
			}
		}
	})
}
