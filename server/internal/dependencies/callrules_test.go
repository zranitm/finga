package dependencies

import (
	"errors"
	"fmt"
	"testing"

	"finga/internal/model/kernel"
)

// The rules the wiring gives the facades' calls read the handlers' rows: a rule's reason, and the kernel's internal error for a panic.
func TestCallRulesReadTheHandlersRows(t *testing.T) {
	errs, err := ErrorTable()
	if err != nil {
		t.Fatal(err)
	}
	callRules := CallRules(errs)
	for _, tt := range []struct {
		err    error
		reason string
	}{
		{fmt.Errorf("equipping: %w", kernel.ErrUnknownClass), "unknown_class"},
		{fmt.Errorf("%w: %q", kernel.ErrBadID, "x"), "bad_id"},
	} {
		if reason, ok := callRules.ReasonOf(tt.err); !ok || reason != tt.reason {
			t.Errorf("%v read as %q, %v; want %q", tt.err, reason, ok, tt.reason)
		}
	}
	if _, ok := callRules.ReasonOf(errors.New("disk on fire")); ok {
		t.Error("an error that breaks no rule has a reason")
	}
	if !errors.Is(callRules.Internal, kernel.ErrInternal) {
		t.Error("a panic doesn't become the kernel's internal error")
	}
}
