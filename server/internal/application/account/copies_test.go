package account

import (
	"testing"

	model "finga/internal/model/account"
	"finga/pkg/copytest"
)

// Each conversion between the facade's types and the model's keeps every field.
func TestEveryConversionKeepsEveryField(t *testing.T) {
	f := &fakeCases{}
	m := newModule(t, f)
	for name, got := range map[string][]string{
		"accountOf":      (copytest.Match{}).Diff(accountOf),
		"settingsOf":     (copytest.Match{}).Diff(settingsOf),
		"Settings.model": (copytest.Match{}).Diff(Settings.model),
		"Principal":      (copytest.Match{}).Diff(func(p model.Principal) Principal { return Principal(p) }),
		"Register": (copytest.Match{}).Diff(func(c Credentials) RegisterInput {
			_, _ = m.Register(t.Context(), c)
			return f.in.(RegisterInput)
		}),
		"Login": (copytest.Match{}).Diff(func(c Credentials) LoginInput {
			_, _ = m.Login(t.Context(), c)
			return f.in.(LoginInput)
		}),
	} {
		if len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}
