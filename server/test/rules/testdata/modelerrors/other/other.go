// Package other is no model, so its errors are its own.
package other

import "errors"

// ErrElsewhere is an error outside a model.
var ErrElsewhere = errors.New("elsewhere")
