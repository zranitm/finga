// A store method reachable outside a transaction issues exactly one query; a transaction is for several that must land together.

package rules_test

import (
	"fmt"
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// repositoryPkg is a module's store package, not its generated queries or test support below it; dbtest, the database the tests share, is the one package beside them with no store.
var repositoryPkg = regexp.MustCompile(`^finga/internal/infra/repository/[^/]+$`)

var (
	queriesPkg = "/internal/db"
	poolCalls  = []string{"Exec", "Query", "QueryRow", "SendBatch", "CopyFrom"}
	poolTypes  = map[string]string{
		"Pool": "github.com/jackc/pgx/v5/pgxpool",
		"Tx":   "github.com/jackc/pgx/v5",
		"Conn": "github.com/jackc/pgx/v5",
	}
)

// queryCount is the queries a body issues, counting those in the same package's functions it calls; looped is true when one runs in a loop.
type queryCount struct {
	n      int
	looped bool
	inTx   bool // it opens a transaction with dbx.InTx
}

// counter reads one package's bodies.
type counter struct {
	pkg   *packages.Package
	decls map[*types.Func]*ast.FuncDecl
}

func newCounter(pkg *packages.Package) *counter {
	c := &counter{pkg: pkg, decls: map[*types.Func]*ast.FuncDecl{}}
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				if obj, ok := pkg.TypesInfo.Defs[fn.Name].(*types.Func); ok {
					c.decls[obj] = fn
				}
			}
		}
	}
	return c
}

// isQuery reports whether fn is a generated query or a statement on the pool or a transaction.
func isQuery(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	named, ok := types.Unalias(recv).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	path := named.Obj().Pkg().Path()
	if named.Obj().Name() == "Queries" && strings.HasSuffix(path, queriesPkg) {
		return true
	}
	return poolTypes[named.Obj().Name()] == path && slices.Contains(poolCalls, fn.Name())
}

// handed reports whether the call gives a function of another package a pool, a transaction or a dbx.DBTX to run on: a library's own statement, as idempotencypg's is; a constructor only keeps it.
func handed(fn *types.Func, call *ast.CallExpr, info *types.Info, here *types.Package) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil || fn.Pkg() == nil || fn.Pkg() == here || strings.HasPrefix(fn.Name(), "New") {
		return false
	}
	for _, arg := range call.Args {
		t := types.Unalias(info.TypeOf(arg))
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		named, ok := t.(*types.Named)
		if !ok || named.Obj().Pkg() == nil {
			continue
		}
		path, name := named.Obj().Pkg().Path(), named.Obj().Name()
		if poolTypes[name] == path || name == "DBTX" && strings.HasSuffix(path, "/pkg/dbx") {
			return true
		}
	}
	return false
}

func isInTx(fn *types.Func) bool {
	return fn.Name() == "InTx" && fn.Pkg() != nil && strings.HasSuffix(fn.Pkg().Path(), "/pkg/dbx")
}

// count walks decl, following calls to this package's functions.
func (c *counter) count(decl *ast.FuncDecl, visiting map[*ast.FuncDecl]bool) queryCount {
	var out queryCount
	if visiting[decl] {
		return out
	}
	visiting[decl] = true
	defer delete(visiting, decl)
	loops := 0
	var stack []ast.Node
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if n == nil {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			switch top.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				loops--
			}
			return true
		}
		stack = append(stack, n)
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			loops++
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, _ := typeutil.Callee(c.pkg.TypesInfo, call).(*types.Func)
		switch {
		case fn == nil:
		case isInTx(fn):
			out.inTx = true
		case isQuery(fn), handed(fn, call, c.pkg.TypesInfo, c.pkg.Types):
			out.n++
			out.looped = out.looped || loops > 0
		case c.decls[fn] != nil:
			in := c.count(c.decls[fn], visiting)
			out.n += in.n
			out.inTx = out.inTx || in.inTx
			out.looped = out.looped || in.looped || loops > 0 && in.n > 0
		}
		return true
	})
	return out
}

// recvOf is the named type a method is declared on.
func recvOf(decl *ast.FuncDecl, info *types.Info) *types.Named {
	if decl.Recv == nil {
		return nil
	}
	fn, _ := info.Defs[decl.Name].(*types.Func)
	if fn == nil {
		return nil
	}
	t := fn.Type().(*types.Signature).Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, _ := types.Unalias(t).(*types.Named)
	return n
}

// storeType is the name of a repository package's store.
const storeType = "Store"

// reachable are the methods of a package's Store a caller reaches outside a transaction: its exported ones but InTx. ok is false when the package has no Store, so a rename cannot leave the rule with nothing to check.
func reachable(pkg *packages.Package) (out []*ast.FuncDecl, ok bool) {
	obj := pkg.Types.Scope().Lookup(storeType)
	if obj == nil {
		return nil, false
	}
	store, isNamed := obj.Type().(*types.Named)
	if !isNamed {
		return nil, false
	}
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			fn, isFunc := d.(*ast.FuncDecl)
			if !isFunc || fn.Body == nil || fn.Name.Name == "InTx" || !fn.Name.IsExported() {
				continue
			}
			if recvOf(fn, pkg.TypesInfo) == store {
				out = append(out, fn)
			}
		}
	}
	return out, true
}

// moreThanOne lists each store method reachable outside a transaction that issues a number of queries but one, as "Type.Method: why", and each that opens a transaction for one; a package with no Store is listed too. It also counts the methods it checked.
func moreThanOne(pkgs []*packages.Package) (out []string, checked int) {
	for _, pkg := range pkgs {
		c := newCounter(pkg)
		decls, ok := reachable(pkg)
		if !ok {
			out = append(out, pkg.PkgPath+": no "+storeType+" type, so nothing of it is checked")
			continue
		}
		checked += len(decls)
		for _, d := range decls {
			r := recvOf(d, pkg.TypesInfo)
			got := c.count(d, map[*ast.FuncDecl]bool{})
			at := fmt.Sprintf("%s.%s.%s", pkg.Name, r.Obj().Name(), d.Name.Name)
			switch {
			case got.inTx && got.n > 1:
			case got.inTx:
				out = append(out, at+": a transaction around one query")
			case got.looped:
				out = append(out, at+": a query in a loop")
			case got.n != 1:
				out = append(out, fmt.Sprintf("%s: %d queries", at, got.n))
			}
		}
	}
	slices.Sort(out)
	return out, checked
}

// The check finds each way a method breaks the rule, and none that keep it.
func TestTheCheckFindsEveryMethodThatIsNotOneQuery(t *testing.T) {
	pkgs, err := load("testdata/onequery", false, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var stores []*packages.Package
	for _, p := range pkgs {
		if p.Name == "store" {
			stores = append(stores, p)
		}
	}
	got, checked := moreThanOne(stores)
	want := []string{
		"store.Store.DelegatedTwice: 2 queries",
		"store.Store.FindAndCount: 2 queries",
		"store.Store.FindEach: a query in a loop",
		"store.Store.FindInTx: a transaction around one query",
		"store.Store.FindWithHelper: 2 queries",
		"store.Store.PutAndLog: 2 queries",
		"store.Store.RawAndQuery: 2 queries",
	}
	if checked == 0 {
		t.Fatal("the check looked at no method")
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A store method a caller reaches without a transaction issues one query: a read or a single write goes to the pool, and a transaction is only for several statements that must land together.
func TestAStoreMethodOutsideATransactionIssuesOneQuery(t *testing.T) {
	t.Parallel()
	pkgs, err := wholeModule()
	if err != nil {
		t.Fatal(err)
	}
	var stores []*packages.Package
	for _, p := range built(pkgs) {
		if repositoryPkg.MatchString(p.PkgPath) && !strings.HasSuffix(p.PkgPath, "/dbtest") {
			stores = append(stores, p)
		}
	}
	if len(stores) == 0 {
		t.Fatalf("no repository package matched %s, so the rule checked nothing", repositoryPkg)
	}
	problems, checked := moreThanOne(stores)
	for _, at := range problems {
		t.Error(at)
	}
	if checked == 0 {
		t.Fatal("the rule checked no store method")
	}
	t.Logf("%d store methods in %d packages issue one query", checked, len(stores))
}
