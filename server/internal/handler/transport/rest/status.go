package rest

import (
	"errors"
	"fmt"
	"net/http"

	"finga/internal/handler/transport"
)

// StatusRow is the HTTP status a REST answer carries for the failure err reads as; a failure with no row answers 409.
type StatusRow struct {
	Err    error
	Status int
}

// Status is the row that gives the failure err reads as the HTTP status status.
func Status(err error, status int) StatusRow { return StatusRow{Err: err, Status: status} }

// genericStatuses are the statuses of the failures any module may answer with, by code.
var genericStatuses = map[int]int{
	transport.MalformedBody.Code:    http.StatusBadRequest,
	transport.MissingField.Code:     http.StatusBadRequest,
	transport.BodyTooLarge.Code:     http.StatusRequestEntityTooLarge,
	transport.BodyTimeout.Code:      http.StatusRequestTimeout,
	transport.NoSuchEndpoint.Code:   http.StatusNotFound,
	transport.MethodNotAllowed.Code: http.StatusMethodNotAllowed,
	transport.RateLimited.Code:      http.StatusTooManyRequests,
	transport.NotImplemented.Code:   http.StatusNotImplemented,
	transport.BadID.Code:            http.StatusBadRequest,
	transport.Internal.Code:         http.StatusInternalServerError,
	transport.Unavailable.Code:      http.StatusServiceUnavailable,
}

// StatusTable is the HTTP status of each failure a REST route answers: the generic ones', the REST modules' own, and 409 for any other a client caused.
type StatusTable struct {
	byCode map[int]int
}

// NewStatusTable is the table of the rows, which each REST module declares for its own failures, over errs.
// It fails on a sentinel errs has no row for, a failure that two rows or the generic failures give a status, and a status that is no error's.
func NewStatusTable(errs *transport.ErrorTable, sets ...[]StatusRow) (*StatusTable, error) {
	t := &StatusTable{byCode: map[int]int{}}
	var failures []error
	for _, set := range sets {
		for _, r := range set {
			code, ok := errs.Code(r.Err)
			switch {
			case !ok:
				failures = append(failures, fmt.Errorf("status rows: %w has no error row", r.Err))
			case r.Status < http.StatusBadRequest || r.Status > 599:
				failures = append(failures, fmt.Errorf("status rows: %w: %d is no error status", r.Err, r.Status))
			case genericStatuses[code] != 0:
				failures = append(
					failures,
					fmt.Errorf("status rows: %w answers a generic failure, whose status is the transport's", r.Err),
				)
			case t.byCode[code] != 0:
				failures = append(failures, fmt.Errorf("status rows: the failure %d has two statuses", code))
			default:
				t.byCode[code] = r.Status
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	return t, nil
}

// Of is the status of p's REST answer; a nil table knows the generic failures only.
func (t *StatusTable) Of(p transport.Public) int {
	if s, ok := genericStatuses[p.Code]; ok {
		return s
	}
	if t != nil {
		if s, ok := t.byCode[p.Code]; ok {
			return s
		}
	}
	return http.StatusConflict
}
