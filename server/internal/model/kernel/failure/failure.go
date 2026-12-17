// Package failure is what a module's failure carries across a port: the kind the server acts on, and the cause.
package failure

import "errors"

// MaxPicks is the most items one TakeLoot may name.
const MaxPicks = 64

// The kinds of module failure the server acts on itself.
var (
	ErrUnavailable   = errors.New("failure: module unavailable")
	ErrNotSubscribed = errors.New("failure: the world does not hold this node's stream")
)

// ServiceError is a module's failure: the kind the server acts on (or nil), and the cause, which the transport reads for what a client sees.
type ServiceError struct {
	Kind error
	Err  error
}

func (e *ServiceError) Error() string { return e.Err.Error() }

// Unwrap exposes the kind and the cause to errors.Is and errors.As.
func (e *ServiceError) Unwrap() []error {
	if e.Kind != nil {
		return []error{e.Err, e.Kind}
	}
	return []error{e.Err}
}
