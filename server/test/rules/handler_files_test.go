// The module handlers' file names, checked on disk: a file's prefix names its protocol, http_ or ws_, with push and receive only under ws_; errors.go holds the rows both protocols read, and handler.go the module's one Handler for the transport. The transport's ws and rest packages hold one protocol each, so their package names say it and their files carry no prefix.

package rules_test

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// supportDirs are the handler layer's libraries: the wire protocol, the admin API's contract, the test player's client and the transports' test support.
var supportDirs = map[string]bool{"protocol": true, "adminapi": true, "transporttest": true}

// oneProtocolDirs are the transport's packages that serve one protocol each, by the path under internal/handler.
var oneProtocolDirs = map[string]bool{"transport/ws": true, "transport/rest": true}

func TestEveryHandlerFileNamesItsProtocol(t *testing.T) {
	scanned := 0
	err := filepath.WalkDir("../../internal/handler", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() && supportDirs[name] {
			return fs.SkipDir // the wire protocol and the admin API are libraries of the handler layer, not a protocol's handler
		}
		if d.IsDir() && oneProtocolDirs[strings.TrimPrefix(filepath.ToSlash(path), "../../internal/handler/")] {
			return fs.SkipDir // a package of one protocol needs no prefix to say which
		}
		if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		scanned++
		if !strings.HasPrefix(name, "http_") && !strings.HasPrefix(name, "ws_") && name != "ws.go" &&
			name != "errors.go" && name != "handler.go" {
			t.Errorf("%s: a handler file starts with http_ or ws_ (push and receive only under ws_)", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned == 0 {
		t.Fatal("no handler files scanned")
	}
}
