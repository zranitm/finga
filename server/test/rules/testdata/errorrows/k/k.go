// Package k declares rules for the error-row check: one with its row, one with none and one with two.
package k

// Rule is a failure a caller gets back as it is.
type Rule struct{ text string }

// NewRule is the rule that reads as text.
func NewRule(text string) *Rule { return &Rule{text: text} }

func (r *Rule) Error() string { return r.text }

var (
	ErrFine    = NewRule("fine")
	ErrMissing = NewRule("missing")
	ErrTwice   = NewRule("twice")
	errPrivate = NewRule("private")
)
