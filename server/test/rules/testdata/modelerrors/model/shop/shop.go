// Package shop declares errors in a model, which the check reports: every exported one, whatever its name.
package shop

import "errors"

var (
	ErrSoldOut = errors.New("sold out")
	Closed     = errors.New("closed")
	errHidden  = errors.New("unexported, so never sent")
	ErrCount   = 3 // not an error
)
