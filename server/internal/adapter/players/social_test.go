package players

import (
	"context"

	"testing"

	"finga/internal/application/social"

	"finga/internal/model/kernel"

	"finga/pkg/copytest"
)

// socialModule records Online's presence.
type socialModule struct {
	presence social.Presence
}

func (m *socialModule) Online(_ context.Context, p social.Presence) error {
	m.presence = p
	return nil
}

func (m *socialModule) Offline(context.Context, kernel.CharacterID, string) error { return nil }

// A player online reaches the social module with its presence: who, through which connection, behind which join.
func TestOnlineKeepsItsFields(t *testing.T) {
	m := &socialModule{}
	s := NewSocial(m)
	type online struct {
		Conn    string
		JoinSeq uint64
		ID      kernel.CharacterID
		Name    string
	}
	match := copytest.Match{Renames: map[string]string{"Conn": "Connection"}}
	got := match.Diff(func(o online) social.Presence {
		if err := s.Online(t.Context(), o.Conn, o.JoinSeq, o.ID, o.Name); err != nil {
			t.Fatal(err)
		}
		return m.presence
	})
	if len(got) > 0 {
		t.Fatal(got)
	}
}
