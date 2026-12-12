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

// repositoryPkg is a module's store package, not its generated queries or test support below it.
var repositoryPkg = regexp.MustCompile(`^finga/internal/repository/[^/]+$`)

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

// handed reports whether the call gives a function of another package a pool, a transaction or a dbx.DBTX to run on: a library's own statement, as outboxpg's and idempotencypg's are, one each; a constructor only keeps it.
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

// reachable are the methods of a store a caller reaches outside a transaction: its own, bar InTx, and every method of the interface an accessor of it returns, as the type the accessor builds has them.
func reachable(pkg *packages.Package) []*ast.FuncDecl {
	obj := pkg.Types.Scope().Lookup("Postgres")
	if obj == nil {
		return nil
	}
	store, ok := obj.Type().(*types.Named)
	if !ok {
		return nil
	}
	var out []*ast.FuncDecl
	byType := map[*types.Named][]*ast.FuncDecl{}
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				if r := recvOf(fn, pkg.TypesInfo); r != nil {
					byType[r] = append(byType[r], fn)
				}
			}
		}
	}
	for _, m := range byType[store] {
		if m.Name.Name == "InTx" || !m.Name.IsExported() {
			continue
		}
		iface := accessed(pkg.TypesInfo.Defs[m.Name].(*types.Func))
		if iface == nil {
			out = append(out, m)
			continue
		}
		built := builtBy(m, pkg.TypesInfo)
		for method := range iface.Methods() {
			for _, d := range byType[built] {
				if d.Name.Name == method.Name() {
					out = append(out, d)
				}
			}
		}
	}
	return out
}

// accessed is the interface a method gives back as its one result, nil when it gives back anything else; error is not one.
func accessed(fn *types.Func) *types.Interface {
	res := fn.Type().(*types.Signature).Results()
	if res.Len() != 1 || types.Identical(res.At(0).Type(), types.Universe.Lookup("error").Type()) {
		return nil
	}
	iface, _ := res.At(0).Type().Underlying().(*types.Interface)
	return iface
}

// builtBy is the type an accessor's composite literal makes.
func builtBy(accessor *ast.FuncDecl, info *types.Info) *types.Named {
	var out *types.Named
	ast.Inspect(accessor.Body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok && out == nil {
			out, _ = types.Unalias(info.TypeOf(lit)).(*types.Named)
		}
		return true
	})
	return out
}

// moreThanOne lists each store method reachable outside a transaction that issues a number of queries but one, as "Type.Method: why", and each that opens a transaction for one.
func moreThanOne(pkgs []*packages.Package) []string {
	var out []string
	for _, pkg := range pkgs {
		c := newCounter(pkg)
		for _, d := range reachable(pkg) {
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
	return out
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
	got := moreThanOne(stores)
	want := []string{
		"store.Postgres.DelegatedTwice: 2 queries",
		"store.Postgres.FindAndCount: 2 queries",
		"store.Postgres.FindEach: a query in a loop",
		"store.Postgres.FindInTx: a transaction around one query",
		"store.Postgres.FindWithHelper: 2 queries",
		"store.Postgres.RawAndQuery: 2 queries",
		"store.repo.PutAndLog: 2 queries",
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
		if repositoryPkg.MatchString(p.PkgPath) {
			stores = append(stores, p)
		}
	}
	for _, at := range moreThanOne(stores) {
		t.Error(at)
	}
}
