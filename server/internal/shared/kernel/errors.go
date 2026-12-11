package kernel

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"finga/pkg/transient"
)

// The HTTP statuses a failure answers with, by net/http's names: the kernel knows no transport, so it holds the numbers.
const (
	StatusBadRequest            = 400
	StatusUnauthorized          = 401
	StatusNotFound              = 404
	StatusMethodNotAllowed      = 405
	StatusRequestTimeout        = 408
	StatusConflict              = 409
	StatusUnprocessableEntity   = 422
	StatusRequestEntityTooLarge = 413
	StatusTooManyRequests       = 429
	StatusInternalServerError   = 500
	StatusNotImplemented        = 501
	StatusServiceUnavailable    = 503
)

// Public is a failure as a client sees it; Message is the server's own, never an error's text, so causes never leak.
type Public struct {
	Code    int    // six digits: the area, then the case, never reused
	Name    string // EQUIP_TAB_FULL: the code in source and in logs
	Status  int    // the HTTP status its REST answer carries
	Message string
}

// publics is every Public declared, for the catalog the client words its codes from.
var publics []Public

// NewPublic declares a failure no rule of its own answers.
func NewPublic(code int, name string, status int, message string) Public {
	p := Public{Code: code, Name: name, Status: status, Message: message}
	publics = append(publics, p)
	return p
}

// Publics is every failure a client can receive, by code.
func Publics() []Public {
	return slices.SortedFunc(slices.Values(publics), func(a, b Public) int { return cmp.Compare(a.Code, b.Code) })
}

// The failures any module may answer with, and the transport's own, which no rule of a module's answers.
var (
	MalformedBody    = NewPublic(100001, "MALFORMED_BODY", StatusBadRequest, "malformed request body")
	MissingField     = NewPublic(100002, "MISSING_FIELD", StatusBadRequest, "missing a required field")
	BodyTooLarge     = NewPublic(100003, "BODY_TOO_LARGE", StatusRequestEntityTooLarge, "request body too large")
	BodyTimeout      = NewPublic(100004, "BODY_TIMEOUT", StatusRequestTimeout, "request body not received in time")
	NoSuchEndpoint   = NewPublic(100005, "NO_SUCH_ENDPOINT", StatusNotFound, "no such endpoint")
	MethodNotAllowed = NewPublic(100006, "METHOD_NOT_ALLOWED", StatusMethodNotAllowed, "method not allowed")
	RateLimited      = NewPublic(100007, "RATE_LIMITED", StatusTooManyRequests, "slow down")
	NotImplemented   = NewPublic(100008, "NOT_IMPLEMENTED", StatusNotImplemented, "not available yet")
	BadID            = NewPublic(100009, "BAD_ID", StatusBadRequest, "malformed ID")
	Internal         = NewPublic(100010, "INTERNAL", StatusInternalServerError, "something went wrong")
	Unavailable      = NewPublic(100011, "UNAVAILABLE", StatusServiceUnavailable, "the server is busy; try again")
)

// Rule is a failure a caller gets back as it is: the request breaks a rule of the game or of the contract, or a limit.
// Most rules are final, and no retry passes; a retryable one, a module busy or stopping, is also transient.ErrUnavailable.
type Rule struct {
	reason    string
	retryable bool
	public    Public
}

// NewRule is the rule named reason, in snake case and unique across modules: metrics tell failures apart by it.
// A client meets public, which other rules answer too; Internal is for a rule it never meets.
func NewRule(reason string, public Public) *Rule { return &Rule{reason: reason, public: public} }

// Declare is the rule a client meets as a failure of its own, declared once here with its code, name, HTTP status and message.
// Its reason is the name in snake case.
func Declare(code int, name string, status int, message string) *Rule {
	return &Rule{reason: strings.ToLower(name), public: NewPublic(code, name, status, message)}
}

// Public is the failure a client sees for the rule.
func (r *Rule) Public() Public { return r.public }

// Retryable marks a rule a later try may pass, as it's declared, so a retry keyed on transient.ErrUnavailable retries it too.
func (r *Rule) Retryable() *Rule {
	r.retryable = true
	return r
}

func (r *Rule) Error() string { return r.reason }

// Is finds transient.ErrUnavailable in a retryable rule.
func (r *Rule) Is(target error) bool { return r.retryable && target == transient.ErrUnavailable }

// The rules the transport itself enforces on a request.
var (
	ErrHelloRejected = NewRule("hello_rejected", ErrUnauthenticated.Public()) // a bad token, or a character that isn't the account's
	ErrBadAim        = NewRule("bad_aim", MalformedBody)                      // an attack or a skill aimed along a yaw that isn't a finite number
	ErrTooManyPicks  = NewRule("too_many_picks", MalformedBody)               // a TakeLoot of more picks than any reach holds
)

// badID is the rule ErrBadID breaks; ErrBadID stays typedid's error, so an ID decoded from JSON matches it.
var badID = NewRule("bad_id", BadID)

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
