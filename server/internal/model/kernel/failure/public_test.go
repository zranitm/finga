package failure_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"
)

func TestPublicOf(t *testing.T) {
	refused := &failure.ServiceError{Public: kernel.ErrPartyFull.Public(), Err: errors.New("rpc error")}
	tests := []struct {
		name string
		err  error
		want kernel.Public
	}{
		{"nil is the zero value", nil, kernel.Public{}},
		{"a module's failure is what its adapter named", fmt.Errorf("invite: %w", refused), refused.Public},
		{"a malformed ID from the server's own parsing", fmt.Errorf("item: %w", kernel.ErrBadID), kernel.BadID},
		{"an unknown class from the server's own parsing", kernel.ErrUnknownClass, kernel.ErrUnknownClass.Public()},
		{
			"a Hello whose token or character is not the account's",
			fmt.Errorf("hello: %w", kernel.ErrHelloRejected),
			kernel.ErrUnauthenticated.Public(),
		},
		{"a call the caller abandoned", fmt.Errorf("list: %w", context.Canceled), kernel.Unavailable},
		{"a call that ran out of time", fmt.Errorf("list: %w", context.DeadlineExceeded), kernel.Unavailable},
		{"anything else is internal", errors.New("dial tcp: connection refused"), kernel.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := failure.PublicOf(tt.err); got != tt.want {
				t.Fatalf("PublicOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A ServiceError reports its kind and its cause to errors.Is.
func TestAServiceErrorUnwrapsToItsKindAndCause(t *testing.T) {
	cause := errors.New("rpc error: unavailable")
	err := fmt.Errorf(
		"join: %w",
		&failure.ServiceError{Public: kernel.Internal, Kind: failure.ErrUnavailable, Err: cause},
	)
	if !errors.Is(err, failure.ErrUnavailable) || !errors.Is(err, cause) || errors.Is(err, failure.ErrNotSubscribed) {
		t.Fatal("the kind or the cause is lost")
	}
	if err.Error() != "join: rpc error: unavailable" {
		t.Fatalf("message %q", err.Error())
	}
}
