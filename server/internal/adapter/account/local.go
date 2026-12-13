// Package account adapts the account, item, world, social and pvp modules, in the same process, to the ports of the account's connection flows, one file per module.
package account

import (
	"errors"
	"finga/internal/model/kernel/failure"

	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// wrap names a module's failure as the client sees it, with the kind the use cases act on; nil stays nil.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	e := &failure.ServiceError{Public: failure.PublicOf(err), Err: err}
	switch {
	case errors.Is(err, kernel.ErrNotSubscribed):
		e.Kind = failure.ErrNotSubscribed
	case errors.Is(err, transient.ErrUnavailable):
		e.Kind = failure.ErrUnavailable // with a rule too: a busy or stopping world is worth waiting for
	}
	return e
}
