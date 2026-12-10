package transport

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// adminErrors are the package-level vars named ErrAdmin*, in a var block or standalone, with the reason each is made from.
func adminErrors(t *testing.T) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "http_admin.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR {
			continue
		}
		for _, spec := range decl.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "ErrAdmin") {
					continue
				}
				reason, ok := "", false
				if i < len(vs.Values) {
					reason, ok = errorsNewReason(vs.Values[i])
				}
				if !ok {
					t.Errorf("%s is not errors.New with a string literal, which is how its reason is read", name.Name)
				}
				found[name.Name] = reason
			}
		}
	}
	return found
}

// errorsNewReason is the literal of an errors.New("…") call.
func errorsNewReason(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || fn.Sel.Name != "New" {
		return "", false
	}
	if pkg, ok := fn.X.(*ast.Ident); !ok || pkg.Name != "errors" {
		return "", false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	reason, err := strconv.Unquote(lit.Value)
	return reason, err == nil
}

// An admin-only failure without a row in adminFailures would answer 500; the errors are found in the source, whatever form their declaration takes, so a new one can't pass by being left off a list.
func TestEveryAdminFailureHasAStatus(t *testing.T) {
	found := adminErrors(t)
	if len(found) == 0 {
		t.Fatal("no admin failures found in http_admin.go")
	}
	for name, reason := range found {
		row := false
		for _, f := range adminFailures {
			if f.own && f.err.Error() == reason && f.status >= 400 {
				row = true
			}
		}
		if !row {
			t.Errorf("%s (%q) has no status in adminFailures", name, reason)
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
