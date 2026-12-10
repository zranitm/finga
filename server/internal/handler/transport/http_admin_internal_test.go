package transport

import (
	"os"
	"regexp"
	"testing"
)

var adminError = regexp.MustCompile(`(?m)^\s+(ErrAdmin\w+)\s+= errors\.New\("([a-z_]+)"\)`)

// An admin-only failure without a row in adminFailures would answer 500; the errors are found in the source, so a new one can't pass by being left off a list.
func TestEveryAdminFailureHasAStatus(t *testing.T) {
	src, err := os.ReadFile("http_admin.go")
	if err != nil {
		t.Fatal(err)
	}
	found := adminError.FindAllStringSubmatch(string(src), -1)
	if len(found) == 0 {
		t.Fatal("no admin failures found in http_admin.go")
	}
	for _, m := range found {
		row := false
		for _, f := range adminFailures {
			if f.own && f.err.Error() == m[2] && f.status >= 400 {
				row = true
			}
		}
		if !row {
			t.Errorf("%s (%q) has no status in adminFailures", m[1], m[2])
		}
	}
	for _, f := range adminFailures {
		if f.own {
			continue
		}
		if f.status < 400 {
			t.Errorf("%v has status %d", f.err, f.status)
		}
	}
}
