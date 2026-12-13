package kernel_test

import (
	"errors"
	"fmt"
	"testing"

	"finga/internal/shared/kernel"
)

// The rules the wiring gives the facades' calls read the kernel's own: a rule's reason, and an internal error for a panic.
func TestCallRulesReadTheKernelsRules(t *testing.T) {
	for _, tt := range []struct {
		err    error
		reason string
	}{
		{fmt.Errorf("equipping: %w", kernel.ErrUnknownClass), "unknown_class"},
		{fmt.Errorf("%w: %q", kernel.ErrBadID, "x"), "bad_id"},
	} {
		if reason, ok := kernel.CallRules.ReasonOf(tt.err); !ok || reason != tt.reason {
			t.Errorf("%v read as %q, %v; want %q", tt.err, reason, ok, tt.reason)
		}
	}
	if _, ok := kernel.CallRules.ReasonOf(errors.New("disk on fire")); ok {
		t.Error("an error that breaks no rule has a reason")
	}
	if !errors.Is(kernel.CallRules.Internal, kernel.ErrInternal) {
		t.Error("a panic doesn't become the kernel's internal error")
	}
}
