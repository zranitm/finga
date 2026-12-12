// Package failure is what a client meets when a call fails: the transport's own failures, and the failure a module's error reads as.
package failure

import (
	"context"
	"errors"

	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// MaxPicks is the most items one TakeLoot may name.
const MaxPicks = 64

// The kinds of module failure the server acts on itself.
var (
	ErrUnavailable   = errors.New("failure: module unavailable")
	ErrNotSubscribed = errors.New("failure: the world does not hold this node's stream")
)

// ServiceError is a module's failure: what the client sees, the kind the server acts on (or nil), and the cause.
type ServiceError struct {
	Public kernel.Public
	Kind   error
	Err    error
}

func (e *ServiceError) Error() string { return e.Err.Error() }

// Unwrap exposes the kind and the cause to errors.Is and errors.As.
func (e *ServiceError) Unwrap() []error {
	if e.Kind != nil {
		return []error{e.Kind, e.Err}
	}
	return []error{e.Err}
}

// PublicOf is err as a client sees it: Internal for anything unexpected, the zero Public for nil.
func PublicOf(err error) kernel.Public {
	if err == nil {
		return kernel.Public{}
	}
	if se, ok := errors.AsType[*ServiceError](err); ok {
		return se.Public
	}
	if r, ok := errors.AsType[*kernel.Rule](err); ok {
		return r.Public()
	}
	switch {
	case errors.Is(err, kernel.ErrBadID):
		return kernel.BadID
	case errors.Is(err, transient.ErrUnavailable),
		errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return kernel.Unavailable // a module down or busy for now, or a call its caller abandoned or that ran out of time
	}
	return kernel.Internal
}

// IsInternal reports whether p answers an unexpected error, which the caller should log.
func IsInternal(p kernel.Public) bool { return p.Code == kernel.Internal.Code }
