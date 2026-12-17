package transport

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// The HTTP statuses a failure answers with, by net/http's names.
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

// NewPublic declares a failure no error of its own answers.
func NewPublic(code int, name string, status int, message string) Public {
	p := Public{Code: code, Name: name, Status: status, Message: message}
	publics = append(publics, p)
	return p
}

// Publics is every failure a client can receive, by code.
func Publics() []Public {
	return slices.SortedFunc(slices.Values(publics), func(a, b Public) int { return cmp.Compare(a.Code, b.Code) })
}

// The failures any module may answer with, and the transport's own, which no error of a module's answers.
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

// ErrorRow is what a sentinel error reads as: the failure a client sees, and the reason metrics tell it by.
type ErrorRow struct {
	Err    error
	Reason string // snake case, unique across rows; empty for an error that has none of its own
	Public Public
}

// Declare is the row of err that answers a failure of its own, declared here with its code, name, HTTP status and message.
// Its reason is the name in snake case.
func Declare(err error, code int, name string, status int, message string) ErrorRow {
	return ErrorRow{Err: err, Reason: strings.ToLower(name), Public: NewPublic(code, name, status, message)}
}

// Reuse is the row of err that answers a failure other rows answer too, told apart from them by its own reason.
func Reuse(err error, reason string, public Public) ErrorRow {
	return ErrorRow{Err: err, Reason: reason, Public: public}
}

// callCodes are the codes a facade call ends with besides a reason, so no row takes one.
var callCodes = []string{"ok", "unavailable", "canceled", "internal"}

var snakeCase = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// ErrorTable resolves an error to its row: the sentinels the handlers register, and a few the transport knows itself.
type ErrorTable struct {
	rows     map[error]ErrorRow
	fallback map[error]ErrorRow
}

// NewErrorTable is the table of the rows, which each handler declares for its module's sentinels.
// It fails on a sentinel with two rows, a reason taken twice or malformed, and a code or name that two failures share.
func NewErrorTable(sets ...[]ErrorRow) (*ErrorTable, error) {
	t := &ErrorTable{rows: map[error]ErrorRow{}, fallback: map[error]ErrorRow{
		kernel.ErrBadID:          {Err: kernel.ErrBadID, Reason: "bad_id", Public: BadID},
		transient.ErrUnavailable: {Err: transient.ErrUnavailable, Public: Unavailable},
		context.Canceled:         {Err: context.Canceled, Public: Unavailable},
		context.DeadlineExceeded: {Err: context.DeadlineExceeded, Public: Unavailable},
	}}
	reasons, codes, names := map[string]bool{"bad_id": true}, map[int]Public{}, map[string]Public{}
	rows := slices.Concat(slices.Concat(sets...), []ErrorRow{{Err: kernel.ErrInternal, Public: Internal}})
	var errs []error
	for _, r := range rows {
		switch {
		case r.Err == nil || !reflect.TypeOf(r.Err).Comparable():
			errs = append(errs, fmt.Errorf("error rows: %s (%q) is no sentinel", r.Public.Name, r.Reason))
			continue
		case t.rows[r.Err].Err != nil:
			errs = append(errs, fmt.Errorf("error rows: %w has two rows", r.Err))
			continue
		}
		t.rows[r.Err] = r
		if r.Reason != "" {
			switch {
			case !snakeCase.MatchString(r.Reason) || slices.Contains(callCodes, r.Reason):
				errs = append(
					errs,
					fmt.Errorf("error rows: %w: %q is not a snake-case reason of its own", r.Err, r.Reason),
				)
			case reasons[r.Reason]:
				errs = append(errs, fmt.Errorf("error rows: %q is the reason of two rows", r.Reason))
			}
			reasons[r.Reason] = true
		}
		if p, taken := codes[r.Public.Code]; taken && p != r.Public {
			errs = append(errs, fmt.Errorf("error rows: code %d is %s and %s", p.Code, p.Name, r.Public.Name))
		}
		if p, taken := names[r.Public.Name]; taken && p != r.Public {
			errs = append(
				errs,
				fmt.Errorf("error rows: name %s has two codes, %d and %d", p.Name, p.Code, r.Public.Code),
			)
		}
		codes[r.Public.Code], names[r.Public.Name] = r.Public, r.Public
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return t, nil
}

// find is the row of the first sentinel on err's chain, outermost first, so a retryable sentinel that wraps transient.ErrUnavailable answers as itself; failing that, the first of the generic ones.
func (t *ErrorTable) find(err error) (ErrorRow, bool) {
	var generic *ErrorRow
	var hit ErrorRow
	var walk func(error) bool
	walk = func(e error) bool {
		if e == nil {
			return false
		}
		if reflect.TypeOf(e).Comparable() {
			if r, ok := t.rows[e]; ok {
				hit = r
				return true
			}
			if r, ok := t.fallback[e]; ok && generic == nil {
				generic = &r
			}
		}
		switch u := e.(type) { //nolint:errorlint // the chain is walked here, outermost first
		case interface{ Unwrap() error }:
			return walk(u.Unwrap())
		case interface{ Unwrap() []error }:
			return slices.ContainsFunc(u.Unwrap(), walk)
		}
		return false
	}
	switch {
	case walk(err):
		return hit, true
	case generic != nil:
		return *generic, true
	}
	return ErrorRow{}, false
}

// PublicOf is err as a client sees it: Internal for anything unexpected, the zero Public for nil.
func (t *ErrorTable) PublicOf(err error) Public {
	if err == nil {
		return Public{}
	}
	if r, ok := t.find(err); ok {
		return r.Public
	}
	return Internal
}

// ReasonOf is the reason of the sentinel err breaks, if it breaks one that has a reason.
func (t *ErrorTable) ReasonOf(err error) (string, bool) {
	r, ok := t.find(err)
	return r.Reason, ok && r.Reason != ""
}

// IsInternal reports whether p answers an unexpected error, which the caller should log.
func IsInternal(p Public) bool { return p.Code == Internal.Code }
