package social_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	application "finga/internal/application/social"
	"finga/internal/model/kernel"
	model "finga/internal/model/social"
)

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

// chatModule is a module over a fake store and a recording push port, in which Ayla and Robin are in a party and Cass is in none.
func chatModule(t *testing.T) (svc *application.Module, rec *recorder, ayla, robin, cass kernel.CharacterID) {
	t.Helper()
	ctx := t.Context()
	ayla, robin, cass = kernel.NewCharacterID(), kernel.NewCharacterID(), kernel.NewCharacterID()
	rec = &recorder{}
	svc = application.NewModuleOver(newFakeStore(), rec, 120)
	for _, id := range []kernel.CharacterID{ayla, robin} {
		must(t, svc.Online(ctx, application.Presence{ID: id, Name: "X", Connection: "c-" + id.String(), JoinSeq: 1}))
		must(t, svc.UpdateMember(ctx, application.MemberUpdate{ID: id, MapID: "forest", Level: 1, HP: 100, MaxHP: 100}))
	}
	inv, err := svc.Invite(ctx, ayla, robin)
	must(t, err)
	must(t, svc.Respond(ctx, robin, inv, true))
	rec.reset()
	return svc, rec, ayla, robin, cass
}

func TestSend(t *testing.T) {
	svc, rec, ayla, robin, cass := chatModule(t)
	ctx := t.Context()
	from := application.Line{From: ayla, FromName: "Ayla"}
	say := func(svc *application.Module, l application.Line, ch application.Channel, text string) (application.Message, error) {
		l.Channel, l.Text = ch, text
		return svc.Chat(ctx, l)
	}
	t.Run("a map line is cleaned and has no fixed recipients", func(t *testing.T) {
		msg, err := say(svc, from, application.ChannelMap, "  hi\nall ")
		if err != nil || msg.Text != "hiall" || msg.Channel != application.ChannelMap || msg.Sender != ayla ||
			msg.SenderName != "Ayla" {
			t.Fatalf("%+v %v", msg, err)
		}
		if n := len(rec.lines()); n != 0 {
			t.Fatalf("a map line was pushed to %d players", n)
		}
	})
	t.Run("a party line goes to every member, the sender included", func(t *testing.T) {
		_, err := say(svc, from, application.ChannelParty, "on me")
		if got := rec.lines(); err != nil || len(got) != 2 || got[0] != ayla || got[1] != robin {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("a party line without a party", func(t *testing.T) {
		_, err := say(svc, application.Line{From: cass, FromName: "Cass"}, application.ChannelParty, "anyone?")
		if !errors.Is(err, kernel.ErrChatNoParty) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("the fourth line inside a second is rate limited, and a second later one more fits", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, _, _, _ := chatModule(t)
			for _, line := range []string{"one", "two", "three"} { // the burst is three
				if _, err := say(svc, from, application.ChannelMap, line); err != nil {
					t.Fatalf("line %s: %v", line, err)
				}
			}
			_, err := say(svc, from, application.ChannelMap, "four")
			if !errors.Is(err, kernel.ErrChatRateLimited) {
				t.Fatalf("fourth line: %v", err)
			}
			time.Sleep(time.Second)
			if _, err := say(svc, from, application.ChannelMap, "five"); err != nil {
				t.Fatalf("after a second: %v", err)
			}
			if _, err := say(svc, from, application.ChannelMap, "six"); !errors.Is(err, kernel.ErrChatRateLimited) {
				t.Fatalf("sixth line: %v", err)
			}
			// Another sender has their own bucket.
			if _, err := say(
				svc,
				application.Line{From: robin, FromName: "Robin"},
				application.ChannelMap,
				"me too",
			); err != nil {
				t.Fatalf("another sender: %v", err)
			}
		})
	})
	t.Run("length and emptiness are checked after cleaning, and never charge the limit", func(t *testing.T) {
		svc, _, _, _, _ := chatModule(t)
		if _, err := say(svc, from, application.ChannelMap, strings.Repeat("é", 120)); err != nil {
			t.Fatalf("120 characters: %v", err)
		}
		if _, err := say(
			svc,
			from,
			application.ChannelMap,
			strings.Repeat("a", 121),
		); !errors.Is(
			err,
			kernel.ErrChatTooLong,
		) {
			t.Fatalf("121 characters: %v", err)
		}
		if _, err := say(svc, from, application.ChannelMap, " \n\t "); !errors.Is(err, kernel.ErrChatEmpty) {
			t.Fatalf("blank: %v", err)
		}
		if _, err := say(svc, from, application.Channel("global"), "hi"); !errors.Is(err, kernel.ErrBadChatChannel) {
			t.Fatalf("unknown channel: %v", err)
		}
		for range 2 { // the refused lines cost nothing: two more fit the burst
			if _, err := say(svc, from, application.ChannelMap, "ok"); err != nil {
				t.Fatalf("after refused lines: %v", err)
			}
		}
	})
	t.Run("a line that shows nothing is empty, and one rune that shows is enough", func(t *testing.T) {
		svc, _, _, _, _ := chatModule(t)
		for _, blank := range []string{"ㅤ", "ﾠ", "ᅟᅠ", "⠀⠀", "͏", "️", "ㅤ ⠀"} {
			if _, err := say(svc, from, application.ChannelMap, blank); !errors.Is(err, kernel.ErrChatEmpty) {
				t.Errorf("%+q: %v, want empty", blank, err)
			}
		}
		for _, line := range []string{"ㅤa", "\U0001F44D️", "⠀."} {
			if _, err := say(svc, from, application.ChannelMap, line); err != nil {
				t.Errorf("%+q: %v", line, err)
			}
		}
	})
}
