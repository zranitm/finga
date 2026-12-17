package main

import (
	"strings"
	"testing"
)

func TestTheReportNamesOnlyThePublicPassword(t *testing.T) {
	if got := shown("testers-only"); !strings.Contains(got, `"testers-only"`) {
		t.Fatalf("shown %q, want the committed password named", got)
	}
	t.Setenv("FINGA_PASSWORD", "s3cret-from-ssm")
	if got := shown("s3cret-from-ssm"); strings.Contains(got, "s3cret") {
		t.Fatalf("shown %q, want a password from FINGA_PASSWORD kept out of the output", got)
	}
}
