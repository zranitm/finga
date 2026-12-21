package rest_test

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	"finga/internal/handler/transport/rest"
	"finga/internal/handler/transport/transporttest"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// statuses is every REST module's rows over the shared table, as the wiring builds them.
var statuses = sync.OnceValue(func() *rest.StatusTable {
	t, err := rest.NewStatusTable(
		transporttest.Errors(),
		handleraccount.StatusRows,
		handlercharacter.StatusRows,
		handleritem.StatusRows,
		handlerpvp.StatusRows,
	)
	if err != nil {
		panic(err)
	}
	return t
})

// A REST answer's status is its failure's own, the generic failures' fixed ones, or 409 for a failure a client caused that has none.
func TestAFailureAnswersItsRESTStatus(t *testing.T) {
	for name, tt := range map[string]struct {
		err  error
		want int
	}{
		"a module's own 404":          {kernel.ErrAccountNotFound, http.StatusNotFound},
		"a module's own 400":          {kernel.ErrBadUsername, http.StatusBadRequest},
		"a module's own 429":          {kernel.ErrLoginRateLimited, http.StatusTooManyRequests},
		"a reused failure's own":      {kernel.ErrUnauthenticated, http.StatusUnauthorized},
		"one with no status is 409":   {kernel.ErrUsernameTaken, http.StatusConflict},
		"a generic failure":           {kernel.ErrBadID, http.StatusBadRequest},
		"one a module only serves WS": {kernel.ErrNoParty, http.StatusConflict},
		"an unexpected error":         {errors.New("boom"), http.StatusInternalServerError},
		"a module down":               {transient.ErrUnavailable, http.StatusServiceUnavailable},
	} {
		if got := statuses().Of(transporttest.Public(tt.err)); got != tt.want {
			t.Errorf("%s: %v answers %d, want %d", name, tt.err, got, tt.want)
		}
	}
}

// A sentinel with no row, a generic failure, a failure with two statuses and a status that is no error's fail the table.
func TestAStatusTableRefusesBadRows(t *testing.T) {
	errs := transporttest.Errors()
	for name, rows := range map[string][]rest.StatusRow{
		"a sentinel with no error row": {rest.Status(kernel.NewRule("nobody"), 404)},
		"a generic failure":            {rest.Status(kernel.ErrBadID, 404)},
		"a failure twice":              {rest.Status(kernel.ErrAccountNotFound, 404), rest.Status(kernel.ErrAccountNotFound, 400)},
		"a success status":             {rest.Status(kernel.ErrAccountNotFound, 200)},
	} {
		if _, err := rest.NewStatusTable(errs, rows); err == nil {
			t.Errorf("%s: the table was built", name)
		}
	}
}
