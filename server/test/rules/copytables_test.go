// Every event a map sends and every push the account module sends has a row in the test that checks its conversion keeps each field: one without a row could lose a field unseen.

package rules_test

import (
	"fmt"
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

// copyTable is where a sum type's members get their rows: the package declaring them, the method marking each, and the test functions, in file, whose bodies name each; also holds the files of the events a module's Push makes, whose rows are in the push package's own test.
type copyTable struct {
	members string
	marker  string
	file    string
	tests   []string
	also    []rowSource
}

// rowSource is a file and the test functions in it whose bodies name members.
type rowSource struct {
	file  string
	tests []string
}

// unrowed lists each member of a table's sum type that none of its test functions names.
func unrowed(dir string, pkgs []*packages.Package, tables ...copyTable) ([]string, error) {
	var out []string
	for _, tt := range tables {
		members := marked(pkgs, tt.members, tt.marker)
		if len(members) == 0 {
			return nil, fmt.Errorf("%s has no type with %s(): is the load broken?", tt.members, tt.marker)
		}
		named := map[*types.TypeName]bool{}
		for _, src := range append([]rowSource{{tt.file, tt.tests}}, tt.also...) {
			file, info, err := tableFile(dir, pkgs, src.file)
			if err != nil {
				return nil, err
			}
			found := 0
			for _, d := range file.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && slices.Contains(src.tests, fn.Name.Name) {
					found++
					ast.Inspect(fn.Body, func(n ast.Node) bool {
						if id, ok := n.(*ast.Ident); ok {
							if tn, ok := info.Uses[id].(*types.TypeName); ok {
								named[tn] = true
								if n, ok := types.Unalias(tn.Type()).(*types.Named); ok { // a facade's alias names the model's type
									named[n.Obj()] = true
								}
							}
						}
						return true
					})
				}
			}
			if found != len(src.tests) {
				return nil, fmt.Errorf("%s holds %d of the functions %v", src.file, found, src.tests)
			}
		}
		for _, m := range members {
			if !named[m] {
				out = append(out, fmt.Sprintf("%s.%s has no row in %s", m.Pkg().Name(), m.Name(), tt.file))
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// marked is the named types of the package at path with the method marker, on the value or the pointer.
func marked(pkgs []*packages.Package, path, marker string) []*types.TypeName {
	var out []*types.TypeName
	for _, p := range pkgs {
		if p.PkgPath != path || p.ForTest != "" {
			continue
		}
		scope := p.Types.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			if obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(tn.Type()), true, p.Types, marker); obj != nil {
				if _, isFunc := obj.(*types.Func); isFunc {
					out = append(out, tn)
				}
			}
		}
	}
	return out
}

// The check finds a member its table's functions never name, though the file names it elsewhere, and passes over a type without the mark.
func TestTheCheckFindsEveryMemberWithoutARow(t *testing.T) {
	pkgs, err := load(
		".",
		false,
		"finga/test/rules/testdata/copytables/notes",
		"file=testdata/copytables/checks/checks.go",
	)
	if err != nil {
		t.Fatal(err)
	}
	got, err := unrowed(
		".",
		pkgs,
		copyTable{
			members: "finga/test/rules/testdata/copytables/notes",
			marker:  "note",
			file:    "testdata/copytables/checks/checks.go",
			tests:   []string{"keepsEachNote"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"notes.Bye has no row in testdata/copytables/checks/checks.go"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A map's event, the world's stream event or a push without a row in its copy test could drop a field on its way to the client unseen.
func TestEveryEventAndPushHasACopyRow(t *testing.T) {
	t.Parallel()
	pkgs, err := wholeModule()
	if err != nil {
		t.Fatal(err)
	}
	got, err := unrowed(
		"../..",
		pkgs,
		copyTable{
			members: "finga/internal/model/world",
			marker:  "event",
			file:    "internal/handler/world/ws_push_test.go",
			tests:   []string{"TestEveryWorldEventKeepsItsValues", "TestAFrameAndADetachHaveNoEncoderOfTheirOwn"},
			also: []rowSource{
				{"internal/push/world/push_test.go", []string{"TestEveryPushedEventKeepsItsValues"}},
			},
		},
		copyTable{
			members: "finga/internal/application/social",
			marker:  "delivery",
			file:    "internal/handler/social/ws_push_test.go",
			tests:   []string{"TestAPartyKeepsEveryField", "TestAnInviteAndAPartyLineKeepEveryField"},
		},
		copyTable{
			members: "finga/internal/application/pvp",
			marker:  "delivery",
			file:    "internal/handler/pvp/ws_push_test.go",
			tests: []string{
				"TestEachQueuePushKeepsItsFields",
				"TestAMatchEndKeepsItsFields",
				"TestThePieceCausesAreTheItemModulesNames",
			},
			also: []rowSource{
				{"internal/push/pvp/push_test.go", []string{"TestQueuedKeepsItsFields"}},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range got {
		t.Error(problem)
	}
}

// tableFile finds the file's syntax among the loaded packages, with its package's type information.
func tableFile(dir string, pkgs []*packages.Package, file string) (*ast.File, *types.Info, error) {
	abs, err := filepath.Abs(filepath.Join(dir, file))
	if err != nil {
		return nil, nil, err
	}
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			if p.Fset.File(f.Pos()).Name() == abs {
				return f, p.TypesInfo, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%s was not loaded", file)
}
