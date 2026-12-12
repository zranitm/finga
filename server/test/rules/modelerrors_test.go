// A model returns the kernel's rules as they are: it declares no error of its own, so none needs a row to reach a client.

package rules_test

import (
	"fmt"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

// modelErrors lists each exported package-level var of an error type in a package whose path matches models, as "pkg.Name".
// It errors when no package matches, so a changed layout can't pass with nothing checked.
func modelErrors(pkgs []*packages.Package, models *regexp.Regexp) ([]string, error) {
	errType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	var out []string
	seen := false
	for _, p := range pkgs {
		if !models.MatchString(p.PkgPath) {
			continue
		}
		seen = true
		scope := p.Types.Scope()
		for _, name := range scope.Names() {
			if v, ok := scope.Lookup(name).(*types.Var); ok && token.IsExported(name) &&
				types.Implements(v.Type(), errType) {
				out = append(out, fmt.Sprintf("%s.%s", p.Name, name))
			}
		}
	}
	if !seen {
		return nil, fmt.Errorf("no package matches %s: is the load broken?", models)
	}
	slices.Sort(out)
	return out, nil
}

// The check finds each exported error a model declares, and passes over a model without one, an unexported error and what isn't an error.
func TestTheCheckFindsEveryErrorAModelDeclares(t *testing.T) {
	pkgs, err := load(".", false, "./testdata/modelerrors/...")
	if err != nil {
		t.Fatal(err)
	}
	got, err := modelErrors(pkgs, regexp.MustCompile(`/testdata/modelerrors/model/[^/]+$`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"shop.Closed", "shop.ErrSoldOut"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A load that finds no model fails rather than passing with nothing checked.
func TestTheCheckFailsWhenNoModelLoads(t *testing.T) {
	pkgs, err := load(".", false, "./testdata/modelerrors/other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := modelErrors(pkgs, regexp.MustCompile(`/testdata/modelerrors/model/[^/]+$`)); err == nil {
		t.Fatal("the check passed")
	}
}

// A model's failure is a kernel rule, which carries the code, name and status a client reads, and which the facade passes on as it is.
func TestModelsDeclareNoErrors(t *testing.T) {
	t.Parallel()
	pkgs, err := wholeModule()
	if err != nil {
		t.Fatal(err)
	}
	got, err := modelErrors(built(pkgs), regexp.MustCompile(`^finga/internal/model/[^/]+$`))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range got {
		t.Errorf(
			"%s: a model returns the kernel's rule (declared in shared/kernel with Declare) instead of declaring an error",
			e,
		)
	}
}
