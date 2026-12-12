// Every exported method of a module's facade runs under its calls: a method that forgets calls.Start is missing from the module's spans, metrics and panic recovery, silently.

package rules_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

// startsNoCall lists each exported method of a Module type, in the packages whose path matches modules, whose body never reaches the function start, directly or through the package's own functions and methods, as "pkg.Method"; exempt are skipped.
// It errors when no package has a Module, so a changed layout can't pass with nothing checked.
func startsNoCall(
	pkgs []*packages.Package,
	modules *regexp.Regexp,
	start string,
	exempt map[string]string,
) ([]string, error) {
	var out []string
	seen := false
	for _, p := range pkgs {
		if !modules.MatchString(p.PkgPath) {
			continue
		}
		obj, ok := p.Types.Scope().Lookup("Module").(*types.TypeName)
		if !ok {
			continue
		}
		seen = true
		decls := map[*types.Func]*ast.FuncDecl{}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
					if def, ok := p.TypesInfo.Defs[fn.Name].(*types.Func); ok {
						decls[def] = fn
					}
				}
			}
		}
		reaches := map[*types.Func]bool{}
		var reach func(fn *types.Func, path map[*types.Func]bool) bool
		reach = func(fn *types.Func, path map[*types.Func]bool) bool {
			fn = fn.Origin()
			if fn.FullName() == start {
				return true
			}
			d, ok := decls[fn]
			if !ok || path[fn] {
				return false
			}
			if got, known := reaches[fn]; known {
				return got
			}
			path[fn] = true
			found := false
			ast.Inspect(d.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || found {
					return !found
				}
				var id *ast.Ident
				switch f := call.Fun.(type) {
				case *ast.Ident:
					id = f
				case *ast.SelectorExpr:
					id = f.Sel
				case *ast.IndexExpr: // a generic function called with its type argument given
					if x, ok := f.X.(*ast.Ident); ok {
						id = x
					}
				}
				if id != nil {
					if callee, ok := p.TypesInfo.Uses[id].(*types.Func); ok && reach(callee, path) {
						found = true
					}
				}
				return !found
			})
			delete(path, fn)
			reaches[fn] = found
			return found
		}
		methods := types.NewMethodSet(types.NewPointer(obj.Type()))
		for sel := range methods.Methods() {
			fn, ok := sel.Obj().(*types.Func)
			if !ok || !token.IsExported(fn.Name()) || fn.Pkg() != p.Types {
				continue
			}
			name := p.Name + "." + fn.Name()
			if _, skip := exempt[name]; skip {
				continue
			}
			if !reach(fn, map[*types.Func]bool{}) {
				out = append(
					out,
					fmt.Sprintf(
						"%s never starts a call: run its body under calls.Start, or give it a reason in the exemptions",
						name,
					),
				)
			}
		}
	}
	if !seen {
		return nil, fmt.Errorf("no package matches %s with a Module: is the load broken?", modules)
	}
	slices.Sort(out)
	return out, nil
}

// The check finds a method that never starts a call, follows the package's own helpers to one that does, and passes over an exempt method and an unexported one.
func TestTheCheckFindsEveryMethodWithoutACall(t *testing.T) {
	pkgs, err := load(".", false, "./testdata/facadecalls/...")
	if err != nil {
		t.Fatal(err)
	}
	const start = "(*finga/test/rules/testdata/facadecalls/calls.Calls).Start"
	got, err := startsNoCall(
		pkgs,
		regexp.MustCompile(`/testdata/facadecalls/shop$`),
		start,
		map[string]string{"shop.Subscribe": "a subscription is no call"},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"shop.Forgot never starts a call: run its body under calls.Start, or give it a reason in the exemptions",
		"shop.ForgotThroughHelper never starts a call: run its body under calls.Start, or give it a reason in the exemptions",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A load with no module fails rather than passing with nothing checked.
func TestTheCheckFailsWhenNoModuleLoads(t *testing.T) {
	pkgs, err := load(".", false, "./testdata/facadecalls/calls")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := startsNoCall(pkgs, regexp.MustCompile(`/testdata/facadecalls/shop$`), "x", nil); err == nil {
		t.Fatal("the check passed")
	}
}

// facadeExemptions are the exported methods of a Module that start no call, each with why.
var facadeExemptions = map[string]string{
	"account.Subscribe":           "opens a stream, which is no call",
	"pvp.Subscribe":               "opens a stream, which is no call",
	"social.Subscribe":            "opens a stream, which is no call",
	"social.SubscribeMemberships": "opens a stream, which is no call",
	"world.Subscribe":             "opens a stream, which is no call",
	"social.NodeLeft":             "a node's departure the host tells, answered by no one",
	"world.FollowResults":         "a stream of the matches' results, which is no call",
	"world.Bots":                  "a count of the bots in the matches running, which asks no module",
	"world.Held":                  "a read of the module's own holds, which asks no module",
}

func TestEveryFacadeMethodStartsACall(t *testing.T) {
	t.Parallel()
	pkgs, err := wholeModule()
	if err != nil {
		t.Fatal(err)
	}
	got, err := startsNoCall(
		built(pkgs),
		regexp.MustCompile(`^finga/internal/application/[^/]+$`),
		"(*finga/internal/shared/facade.Calls).Start",
		facadeExemptions,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range got {
		t.Error(problem)
	}
}
