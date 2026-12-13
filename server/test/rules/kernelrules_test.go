// Every kernel rule has exactly one row, in a handler: what a client reads it as.

package rules_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// rowProblems lists each exported rule of home (a *Rule) with no row, or with more than one, in the packages loaded, and each row that names no rule of home: a row is a call to rowsPkg's Declare or Reuse, whose first argument is the rule.
// home must declare a rule and a row must be found, so a renamed package can't pass with nothing checked.
func rowProblems(pkgs []*packages.Package, home, rowsPkg string) ([]string, error) {
	var out []string
	rules := map[string]bool{} // the exported rules home declares
	rowsAt := map[string]int{} // rule name: how many rows name it
	found := 0
	for _, p := range pkgs {
		if p.PkgPath == home {
			for _, name := range p.Types.Scope().Names() {
				v, ok := p.Types.Scope().Lookup(name).(*types.Var)
				if !ok || !token.IsExported(name) {
					continue
				}
				if ptr, ok := v.Type().(*types.Pointer); ok {
					if n, ok := ptr.Elem().(*types.Named); ok && n.Obj().Name() == "Rule" &&
						n.Obj().Pkg().Path() == home {
						rules[name] = true
					}
				}
			}
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok ||
					!calls(p.TypesInfo, call.Fun, rowsPkg+".Declare") &&
						!calls(p.TypesInfo, call.Fun, rowsPkg+".Reuse") {
					return true
				}
				found++
				at := p.Fset.Position(call.Pos())
				where := fmt.Sprintf("%s:%d", at.Filename[strings.LastIndex(at.Filename, "/")+1:], at.Line)
				sel, ok := call.Args[0].(*ast.SelectorExpr)
				var v *types.Var
				if ok {
					v, _ = p.TypesInfo.Uses[sel.Sel].(*types.Var)
				}
				if v == nil || v.Pkg() == nil || v.Pkg().Path() != home {
					out = append(out, where+": a row names no rule of "+home)
					return true
				}
				rowsAt[v.Name()]++
				return true
			})
		}
	}
	switch {
	case len(rules) == 0:
		return nil, fmt.Errorf("%s declares no rule: was it renamed?", home)
	case found == 0:
		return nil, fmt.Errorf("no row calls %s.Declare or Reuse: were they renamed?", rowsPkg)
	}
	for name := range rules {
		switch n := rowsAt[name]; {
		case n == 0:
			out = append(out, name+" has no row: the transport would answer it as internal")
		case n > 1:
			out = append(out, fmt.Sprintf("%s has %d rows: a rule has exactly one", name, n))
		}
	}
	slices.Sort(out)
	return out, nil
}

// calls reports whether fun names the function fullName.
func calls(info *types.Info, fun ast.Expr, fullName string) bool {
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return false
	}
	fn, ok := info.Uses[id].(*types.Func)
	return ok && fn.FullName() == fullName
}

// The check reports a rule with no row, a rule with two, and a row that names no rule.
func TestTheCheckFindsEveryBadRow(t *testing.T) {
	pkgs, err := load(".", false, "./testdata/errorrows/...")
	if err != nil {
		t.Fatal(err)
	}
	got, err := rowProblems(pkgs, "finga/test/rules/testdata/errorrows/k", "finga/test/rules/testdata/errorrows/rows")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"ErrMissing has no row: the transport would answer it as internal",
		"ErrTwice has 2 rows: a rule has exactly one",
		"handler.go:18: a row names no rule of finga/test/rules/testdata/errorrows/k",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A load that misses the rules' package or the rows, or finds none, fails rather than passing with nothing checked.
func TestTheCheckFailsOnAnEmptyLoad(t *testing.T) {
	const k, rows = "finga/test/rules/testdata/errorrows/k", "finga/test/rules/testdata/errorrows/rows"
	for name, tt := range map[string]struct {
		patterns   []string
		home, rows string
	}{
		"home not loaded": {[]string{"./testdata/errorrows/handler"}, k + "x", rows},
		"rows renamed":    {[]string{"./testdata/errorrows/..."}, k, rows + "x"},
	} {
		pkgs, err := load(".", false, tt.patterns...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rowProblems(pkgs, tt.home, tt.rows); err == nil {
			t.Errorf("%s: the check passed", name)
		}
	}
}

func TestEachRuleHasOneRow(t *testing.T) {
	t.Parallel()
	pkgs, err := wholeModule()
	if err != nil {
		t.Fatal(err)
	}
	got, err := rowProblems(built(pkgs), "finga/internal/model/kernel", "finga/internal/handler/transport")
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range got {
		t.Error(problem)
	}
}

// retryableRules are the kernel's rules declared Retryable, each with the file declaring it.
func retryableRules(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	files, err := filepath.Glob("../../internal/model/kernel/*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for k, v := range vs.Values {
				if call, ok := v.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Retryable" {
						out[vs.Names[k].Name] = filepath.Base(file)
					}
				}
			}
			return true
		})
	}
	if len(out) == 0 {
		t.Fatal("found no retryable rule: is the check broken?")
	}
	return out
}

// A retryable item or character rule would be retried forever by world's loot and character's starter grant, which retry anything but kernel.IsRule, and would not refuse world's saves, refused by it; each module means its rules as a final answer.
func TestItemAndCharacterDeclareNoRetryableRule(t *testing.T) {
	for name, file := range retryableRules(t) {
		if file == "errors_item.go" || file == "errors_character.go" {
			t.Errorf(
				"%s (%s) is retryable: revisit world's Loot.Retryable and Saver.Refused and character's Starter.Retryable first",
				name,
				file,
			)
		}
	}
}
