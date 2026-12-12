package dbx_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"finga/pkg/configload"
	"finga/pkg/dbx"
)

// A database URL that isn't Postgres fails validation, so a binary pointed at another database stops at startup.
func TestTheURLMustBePostgres(t *testing.T) {
	t.Parallel()
	type binary struct {
		Database dbx.Config `mapstructure:"database"`
	}
	for url, valid := range map[string]bool{"postgres://finga@localhost:5432/finga": true, "mysql://finga@localhost/finga": false, "not a url": false} {
		t.Run(url, func(t *testing.T) {
			yaml := "database:\n  url: " + url + "\n  max_conns: 1\n"
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := configload.Load[binary](configload.Options{Path: path, EnvPrefix: "DBX_TEST", Strict: true})
			if (err == nil) != valid || !valid && !strings.Contains(err.Error(), "database.url") {
				t.Fatalf("url %q: %v", url, err)
			}
		})
	}
}
