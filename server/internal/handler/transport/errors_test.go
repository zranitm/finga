package transport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"

	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// table is every handler's rows, as the wiring builds them; building it checks each sentinel has one row and each reason and code is used once.
func table(t testing.TB) *transport.ErrorTable {
	t.Helper()
	return mustTable()
}

func mustTable() *transport.ErrorTable {
	errs, err := transport.NewErrorTable(
		handleraccount.ErrorRows,
		handlercharacter.ErrorRows,
		handleritem.ErrorRows,
		handlerpvp.ErrorRows,
		handlersocial.ErrorRows,
		handlerworld.ErrorRows,
	)
	if err != nil {
		panic(err)
	}
	return errs
}

var update = flag.Bool("update", false, "rewrite testdata/errors/codes.json")

// codesFile is the catalog the client words its codes from.
var codesFile = filepath.Join("..", "..", "..", "testdata", "errors", "codes.json")

// codeRow is one failure as codes.json writes it.
type codeRow struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Message string `json:"message"`
}

func everyCode() []codeRow {
	var out []codeRow
	for _, p := range transport.Publics() {
		out = append(out, codeRow{Code: p.Code, Name: p.Name, Message: p.Message})
	}
	return out
}

func TestCodesAreUniqueAndNamedAndMatchTheGoldenList(t *testing.T) {
	codes := everyCode()
	upper := regexp.MustCompile(`^[A-Z]+(_[A-Z]+)*$`)
	seen, names := map[int]bool{}, map[string]bool{}
	for _, p := range codes {
		if !upper.MatchString(p.Name) {
			t.Errorf("%d's name %q is not UPPER_SNAKE_CASE", p.Code, p.Name)
		}
		if seen[p.Code] || names[p.Name] {
			t.Errorf("%d %s is used twice; every failure gets its own code and name", p.Code, p.Name)
		}
		seen[p.Code], names[p.Name] = true, true
		if p.Message == "" {
			t.Errorf("%+v needs a message", p)
		}
	}
	got, err := json.MarshalIndent(codes, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	committed, err := os.ReadFile(codesFile)
	if err != nil && !*update {
		t.Fatalf("%v (run go test ./internal/handler/transport -run Codes -update)", err)
	}
	var before []codeRow
	if err := json.Unmarshal(committed, &before); err != nil && !*update {
		t.Fatalf("%s: %v", codesFile, err)
	}
	now := map[int]string{}
	for _, p := range codes {
		now[p.Code] = p.Name
	}
	for _, p := range before {
		if now[p.Code] != p.Name {
			t.Errorf(
				"%d was %s: a code is never dropped or reused; keep it declared, as a retired public",
				p.Code,
				p.Name,
			)
		}
	}
	if *update {
		if err := os.MkdirAll(filepath.Dir(codesFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(codesFile, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(bytes.ReplaceAll(committed, []byte("\r\n"), []byte("\n")), got) {
		t.Fatalf("%s is stale; run go test ./internal/handler/transport -run Codes -update", codesFile)
	}
}

// An area's codes count up from 0001 with no gap.
func TestEachCodeIsNumberedInItsArea(t *testing.T) {
	last := map[int]int{}
	for _, p := range transport.Publics() {
		area := p.Code / 10000
		if p.Code%10000 != last[area]+1 {
			t.Errorf("%d %s follows %d%04d: an area's codes count up from 0001", p.Code, p.Name, area, last[area])
		}
		last[area] = p.Code % 10000
	}
}

// What an error reads as to a client, by the first sentinel on its chain, outermost first.
func TestAnErrorReadsAsItsFirstSentinel(t *testing.T) {
	errs := table(t)
	_, parseErr := kernel.ParseItemID("nope")
	for _, tt := range []struct {
		name string
		err  error
		want transport.Public
	}{
		{"nil is the zero value", nil, transport.Public{}},
		{"a rule, wrapped", fmt.Errorf("invite: %w", kernel.ErrPartyFull), errs.PublicOf(kernel.ErrPartyFull)},
		{"a malformed ID", parseErr, transport.BadID},
		{"a malformed ID from the server's own parsing", fmt.Errorf("item: %w", kernel.ErrBadID), transport.BadID},
		{"a Hello whose token or character is not the account's", fmt.Errorf("hello: %w", kernel.ErrHelloRejected), errs.PublicOf(kernel.ErrUnauthenticated)},
		{"a world too busy, a retryable rule", kernel.ErrMapBusy, transport.Unavailable},
		{"a busy account, a retryable rule of its own", kernel.ErrBusy, transport.RateLimited},
		{"a call the caller abandoned", fmt.Errorf("list: %w", context.Canceled), transport.Unavailable},
		{"a call that ran out of time", fmt.Errorf("list: %w", context.DeadlineExceeded), transport.Unavailable},
		{"a module down for now", fmt.Errorf("%w: pool closed", transient.ErrUnavailable), transport.Unavailable},
		{"a rule an internal error wraps", fmt.Errorf("%w: %w", kernel.ErrInternal, kernel.ErrClassUnavailable), transport.Internal},
		{"anything else is internal", errors.New("dial tcp: connection refused"), transport.Internal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := errs.PublicOf(tt.err); got != tt.want {
				t.Fatalf("PublicOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A rule keeps its reason through any wrapping, a malformed ID is the rule bad_id, and nothing else has one.
func TestReasonOf(t *testing.T) {
	errs := table(t)
	_, parseErr := kernel.ParseItemID("nope")
	for _, tt := range []struct {
		name   string
		err    error
		reason string
	}{
		{"a rule", kernel.ErrAccountNotFound, "account_not_found"},
		{"a wrapped rule", fmt.Errorf("login: %w", fmt.Errorf("%w: %w", kernel.ErrUnauthenticated, errors.New("account: wrong password"))), "unauthenticated"},
		{"a rule that wraps the transient kind", fmt.Errorf("%w: %w", kernel.ErrMapBusy, errors.New("inbox full")), "map_busy"},
		{"an unknown class", kernel.ErrUnknownClass, "unknown_class"},
		{"a malformed ID", parseErr, "bad_id"},
		{"an internal error", kernel.ErrInternal, ""},
		{"a plain error", errors.New("disk on fire"), ""},
		{"no error", nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reason, ok := errs.ReasonOf(tt.err)
			if reason != tt.reason || ok != (tt.reason != "") {
				t.Fatalf("got %q, %v; want %q", reason, ok, tt.reason)
			}
		})
	}
}

// A sentinel with two rows, or a reason or a code two failures share, fails the table.
func TestATableRefusesAmbiguousRows(t *testing.T) {
	a, b := kernel.NewRule("a"), kernel.NewRule("b")
	pa := transport.Public{Code: 900001, Name: "A", Message: "a"}
	pb := transport.Public{Code: 900002, Name: "B", Message: "b"}
	for name, rows := range map[string][]transport.ErrorRow{
		"a sentinel twice":     {transport.Reuse(a, "a", pa), transport.Reuse(a, "b", pb)},
		"a reason twice":       {transport.Reuse(a, "same", pa), transport.Reuse(b, "same", pb)},
		"a code for two names": {transport.Reuse(a, "a", pa), transport.Reuse(b, "b", transport.Public{Code: 900001, Name: "C", Message: "c"})},
		"a call code":          {transport.Reuse(a, "internal", pa)},
		"not snake case":       {transport.Reuse(a, "Not Snake", pa)},
	} {
		if _, err := transport.NewErrorTable(rows); err == nil {
			t.Errorf("%s: the table was built", name)
		}
	}
}

var shared = sync.OnceValue(mustTable)

// pubOf is err as a client sees it, by every handler's rows.
func pubOf(err error) transport.Public { return shared().PublicOf(err) }

// statuses is every REST module's rows over the shared table, as the wiring builds them.
var statuses = sync.OnceValue(func() *transport.StatusTable {
	t, err := transport.NewStatusTable(
		shared(),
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
		if got := statuses().Of(pubOf(tt.err)); got != tt.want {
			t.Errorf("%s: %v answers %d, want %d", name, tt.err, got, tt.want)
		}
	}
}

// A sentinel with no row, a generic failure, a failure with two statuses and a status that is no error's fail the table.
func TestAStatusTableRefusesBadRows(t *testing.T) {
	errs := shared()
	for name, rows := range map[string][]transport.StatusRow{
		"a sentinel with no error row": {transport.Status(kernel.NewRule("nobody"), 404)},
		"a generic failure":            {transport.Status(kernel.ErrBadID, 404)},
		"a failure twice":              {transport.Status(kernel.ErrAccountNotFound, 404), transport.Status(kernel.ErrAccountNotFound, 400)},
		"a success status":             {transport.Status(kernel.ErrAccountNotFound, 200)},
	} {
		if _, err := transport.NewStatusTable(errs, rows); err == nil {
			t.Errorf("%s: the table was built", name)
		}
	}
}
