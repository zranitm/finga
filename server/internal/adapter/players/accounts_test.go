package players

import (
	"context"
	"errors"
	"testing"

	"finga/internal/application/account"
	accountmodel "finga/internal/model/account"
	"finga/internal/model/kernel"
	"finga/pkg/copytest"
)

// accountModule records what it was asked and answers with its fields.
type accountModule struct {
	token     string
	principal account.Principal
}

func (m *accountModule) Validate(_ context.Context, token string) (account.Principal, error) {
	m.token = token
	return m.principal, nil
}

func (m *accountModule) Rotate(context.Context, kernel.SessionID) (string, error) { return "", nil }

func (m *accountModule) Check(context.Context, kernel.SessionID) error { return nil }

// A validated token reaches the module, and its principal reaches the guard with every field.
func TestEachGuardCallKeepsItsFields(t *testing.T) {
	m := &accountModule{}
	g := NewGuard(m)
	ctx := t.Context()
	type validate struct {
		Token     string
		Principal account.Principal
	}
	type got struct {
		Token     string
		Principal accountmodel.Principal
	}
	diff := (copytest.Match{}).Diff(func(v validate) got {
		m.principal = v.Principal
		out, _ := g.Validate(ctx, v.Token)
		return got{m.token, out}
	})
	if len(diff) > 0 {
		t.Errorf("Validate: %v", diff)
	}
}

// A refused token reaches the guard as the failure a client sees, of the kind the use cases act on.
func TestAGuardNamesAFailedValidate(t *testing.T) {
	m := &accountFailing{err: kernel.ErrUnauthenticated}
	_, err := NewGuard(m).Validate(t.Context(), "tok")
	if !errors.Is(err, kernel.ErrUnauthenticated) {
		t.Fatalf("validate failed as %v, want %v", err, kernel.ErrUnauthenticated)
	}
}

// accountFailing is an account module whose Validate fails.
type accountFailing struct {
	accountModule
	err error
}

func (m *accountFailing) Validate(context.Context, string) (account.Principal, error) {
	return account.Principal{}, m.err
}
