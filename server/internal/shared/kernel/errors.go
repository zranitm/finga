package kernel

import (
	"errors"

	"finga/pkg/transient"
)

// Rule is a failure a caller gets back as it is: the request breaks a rule of the game or of the contract, or a limit.
// Most rules are final, and no retry passes; a retryable one, a module busy or stopping, is also transient.ErrUnavailable.
type Rule struct {
	reason    string
	retryable bool
}

// NewRule is the rule named reason, in snake case and unique across modules: metrics and clients tell failures apart by it.
func NewRule(reason string) *Rule { return &Rule{reason: reason} }

// Retryable marks a rule a later try may pass, as it's declared, so a retry keyed on transient.ErrUnavailable retries it too.
func (r *Rule) Retryable() *Rule {
	r.retryable = true
	return r
}

func (r *Rule) Error() string { return r.reason }

// Is finds transient.ErrUnavailable in a retryable rule.
func (r *Rule) Is(target error) bool { return r.retryable && target == transient.ErrUnavailable }

// badID is the rule ErrBadID breaks; ErrBadID stays typedid's error, so an ID decoded from JSON matches it.
var badID = NewRule("bad_id")

// ReasonOf is the reason of the rule err breaks, if it breaks one.
func ReasonOf(err error) (string, bool) {
	var r *Rule
	switch {
	case errors.As(err, &r):
		return r.reason, true
	case errors.Is(err, ErrBadID):
		return badID.reason, true
	}
	return "", false
}

// Lacks is a refusal that names the character it is the problem of: a trade's swap refused for one side's full tab or empty wallet. It keeps the refusal it wraps, which errors.Is still finds.
type Lacks struct {
	Character CharacterID
	Err       error
}

func (l *Lacks) Error() string { return l.Err.Error() }
func (l *Lacks) Unwrap() error { return l.Err }

// IsRule reports whether err breaks a rule no retry passes; a retryable one, a module busy or stopping, may pass later.
func IsRule(err error) bool {
	if r, ok := errors.AsType[*Rule](err); ok {
		return !r.retryable
	}
	return errors.Is(err, ErrBadID)
}

// ErrInternal is a failure inside a module, a recovered panic among them; the caller learns no more, and the module logs the cause.
var ErrInternal = errors.New("internal error")
