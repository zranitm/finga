package kernel

import (
	"errors"
	"fmt"

	"finga/pkg/transient"
)

// Rule is a failure a caller gets back as it is: the request breaks a rule of the game or of the contract, or a limit.
// Most rules are final, and no retry passes; a retryable one, a module busy or stopping, is also transient.ErrUnavailable.
// What a client sees of a rule is the transport's to say.
type Rule struct {
	text      string
	retryable bool
}

// NewRule is the rule that reads as text.
func NewRule(text string) *Rule { return &Rule{text: text} }

// Retryable marks a rule a later try may pass, as it's declared, so a retry keyed on transient.ErrUnavailable retries it too.
func (r *Rule) Retryable() *Rule {
	r.retryable = true
	return r
}

func (r *Rule) Error() string { return r.text }

// Is finds transient.ErrUnavailable in a retryable rule.
func (r *Rule) Is(target error) bool { return r.retryable && target == transient.ErrUnavailable }

// The rules the transport itself enforces on a request.
var (
	ErrHelloRejected = NewRule("hello rejected") // a bad token, or a character that isn't the account's
	ErrBadAim        = NewRule("bad aim")        // an attack or a skill aimed along a yaw that isn't a finite number
	ErrTooManyPicks  = NewRule("too many picks") // a TakeLoot of more picks than any reach holds
)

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

// Internally is err as a failure inside a module: the caller learns only that, and the cause stays on the chain for the log.
func Internally(err error) error { return fmt.Errorf("%w: %w", ErrInternal, err) }
