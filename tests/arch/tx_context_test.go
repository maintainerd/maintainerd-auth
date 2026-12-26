package arch

import (
	"go/ast"
	"testing"
)

// TestTransactionsUseTheirOwnContext: a closure that receives its transaction in
// a context parameter (database.RunInTx, audit.InTx, UnitOfWork.Do, or one kept
// in a variable first) must not mention the outer ctx, nor query s.db directly.
// Either asks the pool for a second connection while the first is held, which
// hangs the server once every connection waits like that (OAU-041, PLT-056). The
// closure's context carries every value ctx does, the trace included. A callee
// that ignores the transaction in ctx is not caught here; the integration suite,
// which runs on a pool of one connection, is what finds it.
func TestTransactionsUseTheirOwnContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || !takesTxContext(lit) {
				return true
			}
			ast.Inspect(lit.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Ident:
					if n.Name == "ctx" {
						got[f.path+": "+enclosingFunc(f.ast, lit)] = true
					}
				case *ast.CallExpr:
					if queriesFieldDB(n) {
						got[f.path+": "+enclosingFunc(f.ast, lit)+" queries s.db"] = true
					}
				}
				return true
			})
			return true
		})
	}
	// Empty and stays so: fix a new finding, do not list it.
	ratchet(t, "OAU-041/PLT-056 a transaction closure uses its own context", got, nil)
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

// queriesFieldDB reports s.db.Something(...).
func queriesFieldDB(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	field, ok := sel.X.(*ast.SelectorExpr)
	return ok && field.Sel.Name == "db"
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
