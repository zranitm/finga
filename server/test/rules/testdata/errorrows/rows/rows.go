// Package rows is the table's row constructors, as the transport has them.
package rows

// Row is what a sentinel reads as.
type Row struct{ Err error }

// Declare is the row of err that answers a failure of its own.
func Declare(err error, code int) Row { return Row{Err: err} }

// Reuse is the row of err that answers a failure other rows answer too.
func Reuse(err error, reason string) Row { return Row{Err: err} }
