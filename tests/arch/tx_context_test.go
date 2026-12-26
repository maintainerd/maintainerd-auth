package arch

import (
	"go/ast"
	"testing"
)

// TestTransactionsUseTheirOwnContext: a closure that receives its transaction in
// a context parameter (database.RunInTx, audit.InTx, UnitOfWork.Do) must not call
// anything with the outer ctx, nor query s.db directly. Either asks the pool for
// a second connection while the first is held, which hangs the server once every
// connection waits like that (PLT-056).
func TestTransactionsUseTheirOwnContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || !takesTxContext(lit) {
				return true
			}
			ast.Inspect(lit.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if usesOuterContext(call) || queriesFieldDB(call) {
					got[f.path+": "+callee(call)] = true
				}
				return true
			})
			return true
		})
	}
	ratchet(t, "PLT-056 pass the transaction's own context: the outer one takes a second connection", got, nil)
}

// takesTxContext reports a closure whose context parameter has its own name.
func takesTxContext(lit *ast.FuncLit) bool {
	for _, p := range lit.Type.Params.List {
		sel, ok := p.Type.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Context" {
			continue
		}
		for _, name := range p.Names {
			if name.Name != "ctx" && name.Name != "_" {
				return true
			}
		}
	}
	return false
}

func usesOuterContext(call *ast.CallExpr) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok && (pkg.Name == "slog" || pkg.Name == "tracer") {
			return false
		}
	}
	for _, arg := range call.Args {
		if id, ok := arg.(*ast.Ident); ok && id.Name == "ctx" {
			return true
		}
	}
	return false
}

// queriesFieldDB reports s.db.Something(...).
func queriesFieldDB(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	field, ok := sel.X.(*ast.SelectorExpr)
	return ok && field.Sel.Name == "db"
}

func callee(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return "call"
}
