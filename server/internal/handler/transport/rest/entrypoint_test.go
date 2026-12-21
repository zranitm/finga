package rest

import "testing"

// A trace starts at an /api route, and not at a command's span or a query's.
func TestEntryPointIsTheAPI(t *testing.T) {
	for span, want := range map[string]bool{
		"GET /api/characters":  true,
		"POST /api/auth/login": true,
		"ws.Hello":             false,
		"GET /readyz":          false,
		"Attack":               false,
		"shop.buy":             false,
		"INSERT item":          false,
	} {
		if got := EntryPoint(span); got != want {
			t.Errorf("EntryPoint(%q) = %v, want %v", span, got, want)
		}
	}
}
