package rules_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Registration hashes a password through the same few slots a login does, so nginx counts it against the login zone too, and refuses it as the generic rate limit: a sign-up flood must not starve logins.
func TestTheEdgeCountsRegistrationAgainstTheLoginZone(t *testing.T) {
	conf, err := os.ReadFile("../../../infra/nginx/finga.conf")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/sessions", "/api/accounts"} {
		block := regexp.MustCompile(`location = ` + regexp.QuoteMeta(path) + ` \{[^}]*\}`).FindString(string(conf))
		if block == "" {
			t.Fatalf("finga.conf has no exact location for %s", path)
		}
		if !strings.Contains(block, "limit_req zone=login") || !strings.Contains(block, "limit_req zone=game") {
			t.Errorf("%s is not under both the game and the login zone:\n%s", path, block)
		}
	}
}
