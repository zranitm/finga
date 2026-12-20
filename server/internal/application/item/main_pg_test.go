package item_test

import (
	"fmt"
	"hash/fnv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"finga/internal/infra/repository/dbtest"
)

// TestMain gives the tests that run the use cases on Postgres their database, started when the first one asks.
func TestMain(m *testing.M) { dbtest.Main(m) }

// keyed is the idempotency key a test names: the same name is the same key, as the Module's calls take only a UUID.
func keyed(name string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return fmt.Sprintf("k-00000000-0000-4000-8000-%012x", h.Sum64()&0xffffffffffff)
}

// asKey is key as the Module's calls take it: a UUID stays as it is, and any other name becomes the one keyed(name) makes.
func asKey(key string) string {
	if id, ok := strings.CutPrefix(key, "k-"); ok {
		key = id
	}
	if _, err := uuid.Parse(key); err == nil && len(key) == 36 {
		return "k-" + key
	}
	return keyed(key)
}
