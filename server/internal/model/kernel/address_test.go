package kernel_test

import (
	"testing"

	"finga/internal/model/kernel"
)

// An address names what it was made for and nothing else.
func TestAnAddressNamesOnlyWhatItWasMadeFor(t *testing.T) {
	character, account, session := kernel.NewCharacterID(), kernel.NewAccountID(), kernel.NewSessionID()
	for name, tt := range map[string]struct {
		to   kernel.Address
		want [4]bool // character, connection, account, session
	}{
		"a character":  {kernel.ToCharacter(character), [4]bool{true, false, false, false}},
		"a connection": {kernel.ToConnection("c-1"), [4]bool{false, true, false, false}},
		"an account":   {kernel.ToAccount(account), [4]bool{false, false, true, false}},
		"a session":    {kernel.ToSession(session), [4]bool{false, false, false, true}},
	} {
		_, c := tt.to.Character()
		_, n := tt.to.Connection()
		_, a := tt.to.Account()
		_, s := tt.to.Session()
		if got := [4]bool{c, n, a, s}; got != tt.want {
			t.Errorf("%s names %v (character, connection, account, session), want %v", name, got, tt.want)
		}
	}
	if got, _ := kernel.ToCharacter(character).Character(); got != character {
		t.Errorf("the character's address names %v, want %v", got, character)
	}
	if got, _ := kernel.ToConnection("c-1").Connection(); got != "c-1" {
		t.Errorf("the connection's address names %q", got)
	}
	var zero kernel.Address
	if _, ok := zero.Character(); ok {
		t.Error("the zero address names a character")
	}
}
