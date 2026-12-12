package kernel_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"finga/internal/shared/kernel"
)

var update = flag.Bool("update", false, "rewrite testdata/errors/codes.json")

// codesFile is the catalog the client words its codes from.
var codesFile = filepath.Join("..", "..", "..", "testdata", "errors", "codes.json")

// codeRow is one failure as codes.json writes it.
type codeRow struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Status  int    `json:"status"`
	Message string `json:"message"`
}

func everyCode() []codeRow {
	var out []codeRow
	for _, p := range kernel.Publics() {
		out = append(out, codeRow{Code: p.Code, Name: p.Name, Status: p.Status, Message: p.Message})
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
		if p.Status < 400 || p.Status > 599 || p.Message == "" {
			t.Errorf("%+v needs an error status and a message", p)
		}
	}
	got, err := json.MarshalIndent(codes, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	committed, err := os.ReadFile(codesFile)
	if err != nil && !*update {
		t.Fatalf("%v (run go test ./internal/shared/kernel -update)", err)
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
		t.Fatalf("%s is stale; run go test ./internal/shared/kernel -update", codesFile)
	}
}

// An area's codes count up from 0001 with no gap.
func TestEachCodeIsNumberedInItsArea(t *testing.T) {
	last := map[int]int{}
	for _, p := range kernel.Publics() {
		area := p.Code / 10000
		if p.Code%10000 != last[area]+1 {
			t.Errorf("%d %s follows %d%04d: an area's codes count up from 0001", p.Code, p.Name, area, last[area])
		}
		last[area] = p.Code % 10000
	}
}

// The rules a caller's retry passes are the three that mean a module is busy or stopping.
func TestOnlyABusyOrStoppingRuleIsRetryable(t *testing.T) {
	retryable := map[error]bool{kernel.ErrBusy: true, kernel.ErrMapBusy: true, kernel.ErrWorldStopped: true}
	for _, err := range []error{kernel.ErrBusy, kernel.ErrMapBusy, kernel.ErrWorldStopped, kernel.ErrNotSubscribed, kernel.ErrNoMap} {
		if kernel.IsRule(err) == retryable[err] {
			t.Errorf("%v: IsRule %v, want %v", err, kernel.IsRule(err), !retryable[err])
		}
	}
}
