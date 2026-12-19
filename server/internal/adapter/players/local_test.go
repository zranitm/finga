package players

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"
	"finga/pkg/transient"
)

// A module's failure reaches the use cases with the kind they act on, and keeps its cause.
func TestWrapNamesWhatTheUseCasesActOn(t *testing.T) {
	tests := []struct {
		name string
		err  error
		kind error // nil: none
	}{
		{"a final rule", fmt.Errorf("invite: %w", kernel.ErrPartyFull), nil},
		{"the world not holding the stream", kernel.ErrNotSubscribed, failure.ErrNotSubscribed},
		{"a module down for now", fmt.Errorf("%w: pool closed", transient.ErrUnavailable), failure.ErrUnavailable},
		{"a world too busy to take a join", kernel.ErrMapBusy, failure.ErrUnavailable},
		{"a world that is stopping", kernel.ErrWorldStopped, failure.ErrUnavailable},
		{"a module's own failure", kernel.ErrInternal, nil},
		{"a caller that gave up", context.Canceled, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := wrap(tt.err)
			for _, kind := range []error{failure.ErrNotSubscribed, failure.ErrUnavailable} {
				if errors.Is(err, kind) != errors.Is(tt.kind, kind) {
					t.Fatalf("errors.Is(%v) = %v", kind, errors.Is(err, kind))
				}
			}
			if !errors.Is(err, tt.err) {
				t.Fatal("the cause is lost")
			}
		})
	}
	if wrap(nil) != nil {
		t.Fatal("wrap(nil) is not nil")
	}
}
