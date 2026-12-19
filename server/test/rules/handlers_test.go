// What the module handlers register on the transport, checked in their source: every client message has exactly one route, so no module's registration can go missing without a test saying which.

package rules_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	clientv1 "finga/api/gen/client/v1"
)

// goFiles parses every non-test Go file of the directories' packages.
func goFiles(t *testing.T, dirs ...string) []*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	var out []*ast.File
	for _, dir := range dirs {
		paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			if strings.HasSuffix(p, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, f)
		}
	}
	return out
}

// handlerDirs are the module handlers' directories, with the transport's.
func handlerDirs(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob("../../internal/handler/*")
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

// A client message without a route is refused as not implemented, and a second route for one is refused at startup; Ping, which the read loop answers itself, has none.
func TestEveryClientMessageHasExactlyOneRoute(t *testing.T) {
	body := (&clientv1.ClientMessage{}).ProtoReflect().Descriptor().Oneofs().ByName("body").Fields()
	routes := map[string]int{}
	for i := range body.Len() {
		routes[string(body.Get(i).Message().Name())] = 0
	}
	extra := map[string]int{}
	for _, f := range goFiles(t, handlerDirs(t)...) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 3 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Handle" { // r.Handle("Name", …)
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			name, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			if _, known := routes[name]; known {
				routes[name]++
			} else {
				extra[name]++
			}
			return true
		})
	}
	names := make([]string, 0, len(routes))
	for name := range routes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if name == "Ping" { // the transport's read loop answers it, with no route
			continue
		}
		if routes[name] != 1 {
			t.Errorf("the client message %s has %d routes registered by Handle, want exactly 1", name, routes[name])
		}
	}
	for name := range extra {
		t.Errorf("Handle routes %q, which is no client message", name)
	}
}
