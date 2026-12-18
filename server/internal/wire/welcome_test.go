package wire

import (
	"testing"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/account"
)

// A server with no section of the Welcome could not answer a Hello, so it does not start.
func TestNoWelcomeSectionIsRefused(t *testing.T) {
	if err := NewWelcomes().Complete(); err == nil {
		t.Fatal("no section of the Welcome was complete")
	}
	ws := NewWelcomes()
	ws.Fields(func(model.Welcome, *clientv1.Welcome) {})
	if err := ws.Complete(); err != nil {
		t.Fatalf("a Welcome with a section was refused: %v", err)
	}
}

type part struct{ n int }

// A section that needs its part is an error when the Welcome has none, which is not sent; an optional one leaves its fields empty.
func TestASectionNeedsItsPartUnlessOptional(t *testing.T) {
	ws := NewWelcomes()
	ws.Fields(func(_ model.Welcome, out *clientv1.Welcome) { out.Token = "first" })
	ws.OptionalSection(func(_ model.Welcome, p part, out *clientv1.Welcome) { out.Gold = int64(p.n) })
	if out, err := ws.Of(model.Welcome{}); err != nil || out.Token != "first" || out.Gold != 0 {
		t.Fatalf("a Welcome without the optional part: %+v, %v", out, err)
	}
	ws.Section(func(_ model.Welcome, p part, out *clientv1.Welcome) { out.Token += "-" + string(rune('0'+p.n)) })
	if _, err := ws.Of(model.Welcome{}); err == nil {
		t.Fatal("a Welcome without a part a section needs was built")
	}
}
