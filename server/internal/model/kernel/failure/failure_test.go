package failure_test

import (
	"errors"
	"fmt"
	"testing"

	"finga/internal/model/kernel/failure"
)

// A ServiceError reports its kind and its cause to errors.Is.
func TestAServiceErrorUnwrapsToItsKindAndCause(t *testing.T) {
	cause := errors.New("rpc error: unavailable")
	err := fmt.Errorf(
		"join: %w",
		&failure.ServiceError{Kind: failure.ErrUnavailable, Err: cause},
	)
	if !errors.Is(err, failure.ErrUnavailable) || !errors.Is(err, cause) || errors.Is(err, failure.ErrNotSubscribed) {
		t.Fatal("the kind or the cause is lost")
	}
	if err.Error() != "join: rpc error: unavailable" {
		t.Fatalf("message %q", err.Error())
	}
}
