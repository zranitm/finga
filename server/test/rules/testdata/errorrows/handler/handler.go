// Package handler declares the rows of the rules, once each but for the ones the check reports.
package handler

import (
	"errors"

	"finga/test/rules/testdata/errorrows/k"
	"finga/test/rules/testdata/errorrows/rows"
)

var stray = errors.New("stray")

// Rows are the handler's rows.
var Rows = []rows.Row{
	rows.Declare(k.ErrFine, 1),
	rows.Declare(k.ErrTwice, 2),
	rows.Reuse(k.ErrTwice, "twice_again"),
	rows.Reuse(stray, "stray"),
}
