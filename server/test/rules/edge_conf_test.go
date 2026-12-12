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

// The page's session token is only as safe as the scripts that run in it, so every response carries the security headers. nginx gives a location that sets its own add_header none of the server's, so each such location includes them again.
func TestEveryEdgeLocationThatSetsAHeaderIncludesTheSecurityHeaders(t *testing.T) {
	conf, err := os.ReadFile("../../../infra/nginx/finga.conf")
	if err != nil {
		t.Fatal(err)
	}
	const include = "include /etc/nginx/snippets/security-headers.conf;"
	if !strings.Contains(strings.Split(string(conf), "location")[0], include) {
		t.Errorf("the server block does not include the security headers")
	}
	blocks := regexp.MustCompile(`location [^{]*\{[^}]*\}`).FindAllString(string(conf), -1)
	checked := 0
	for _, block := range blocks {
		if strings.Contains(block, "add_header") {
			checked++
			if !strings.Contains(block, include) {
				t.Errorf("a location sets add_header without the security headers:\n%s", block)
			}
		}
	}
	if checked == 0 {
		t.Fatal("found no location with add_header: is the pattern broken?")
	}

	headers, err := os.ReadFile("../../../infra/nginx/security-headers.conf")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Referrer-Policy",
		`add_header Content-Security-Policy "`, // the enforcing header, not Report-Only
		"frame-ancestors 'none'",
		"object-src 'none'",
	} {
		if !strings.Contains(string(headers), want) {
			t.Errorf("security-headers.conf lacks %s", want)
		}
	}
	dockerfile, err := os.ReadFile("../../../web/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfile), "/etc/nginx/snippets/security-headers.conf") {
		t.Errorf("web/Dockerfile does not put security-headers.conf where finga.conf includes it")
	}
}
