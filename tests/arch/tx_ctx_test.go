package arch

import (
	"fmt"
	"go/ast"
	"testing"
)

// OAU-041: inside database.RunInTx(ctx, db, func(txCtx context.Context) error
// {...}) every repository call must take txCtx. A call that takes the outer ctx
// asks the pool for a second connection while the transaction already holds
// one, so N concurrent requests on an N-connection pool wait for each other
// forever (the refresh grant wedged the server at 25 concurrent refreshes in
// TST-030). txCtx carries every value ctx does, so the closure never needs the
// outer one. A closure that shadows it (func(ctx context.Context)) cannot make
// the mistake and is skipped. A callee that ignores the transaction in ctx (a
// raw handle instead of database.Conn) is not caught here; R8
// (TestRepositoryQueriesBindContext) covers the repositories.
func TestTxClosuresDoNotUseOuterContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isRunInTx(call) || len(call.Args) != 3 {
				return true
			}
			outer, ok := call.Args[0].(*ast.Ident)
			lit, ok2 := call.Args[2].(*ast.FuncLit)
			if !ok || !ok2 || len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
				return true
			}
			if lit.Type.Params.List[0].Names[0].Name == outer.Name {
				return true
			}
			fn := enclosingFunc(f.ast, call)
			ast.Inspect(lit.Body, func(m ast.Node) bool {
				if id, ok := m.(*ast.Ident); ok && id.Name == outer.Name {
					got[fmt.Sprintf("%s:%s", f.path, fn)] = true
				}
				return true
			})
			return true
		})
	}
	ratchet(t, "OAU-041 transaction closures use their own ctx", got, txOuterCtxAllowList)
}

// txOuterCtxAllowList is empty and stays so: fix a new finding, do not list it.
var txOuterCtxAllowList = []string{}

func isRunInTx(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "RunInTx" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "database"
}

func enclosingFunc(f *ast.File, n ast.Node) string {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Pos() <= n.Pos() && n.End() <= fd.End() {
			if r := receiverName(fd); r != "" {
				return r + "." + fd.Name.Name
			}
			return fd.Name.Name
		}
	}
	return "?"
}
