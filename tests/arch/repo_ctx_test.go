package arch

import (
	"go/ast"
	"go/token"
	"testing"
)

// R8 / ARC-008: a repository method takes ctx first
// (TestRepositoryMethodsTakeContextFirst) and also runs its queries on a
// handle bound to it. Every use of the receiver's raw handle, r.db or r.DB(),
// must be bound on the spot: r.db.WithContext(ctx), or passed to
// database.Conn(ctx, r.db) / a Conn or WithContext call. An unbound handle
// ignores cancellation and drops the request's trace. WithTx and DB only
// rebind the handle and are skipped.
func TestRepositoryQueriesBindContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "WithTx" || fn.Name.Name == "DB" {
				continue
			}
			recvType := receiverName(fn)
			if recvType == "" || !isRepositoryType(recvType) || len(fn.Recv.List[0].Names) == 0 {
				continue
			}
			recv := fn.Recv.List[0].Names[0].Name
			if unboundHandle(fn.Body, recv) {
				got[f.pkg+"."+recvType+"."+fn.Name.Name] = true
			}
		}
	}
	ratchet(t, "R8 repository queries bind ctx", got, repoUnboundHandleAllowList)
}

func isRepositoryType(name string) bool {
	return len(name) >= len("repository") && (name[len(name)-len("Repository"):] == "Repository" || name[len(name)-len("repository"):] == "repository")
}

// unboundHandle reports whether body uses recv.db or recv.DB() anywhere other
// than as the receiver of WithContext, an argument of Conn/WithContext or a
// nil check.
func unboundHandle(body *ast.BlockStmt, recv string) bool {
	var stack []ast.Node
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if handle := rawHandle(n, recv); handle != nil && !boundBy(handle, stack) {
			found = true
		}
		stack = append(stack, n)
		return true
	})
	return found
}

// rawHandle returns n when it is recv.db or the call recv.DB().
func rawHandle(n ast.Node, recv string) ast.Expr {
	switch x := n.(type) {
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == recv && x.Sel.Name == "db" {
			return x
		}
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "DB" && len(x.Args) == 0 {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == recv {
				return x
			}
		}
	}
	return nil
}

// boundBy reports whether the handle's parent binds it to a context.
func boundBy(handle ast.Expr, stack []ast.Node) bool {
	if len(stack) == 0 {
		return false
	}
	switch p := stack[len(stack)-1].(type) {
	case *ast.BinaryExpr:
		return p.Op == token.EQL || p.Op == token.NEQ // a nil check runs no query
	case *ast.SelectorExpr:
		return p.X == handle && p.Sel.Name == "WithContext"
	case *ast.CallExpr:
		if p.Fun == handle {
			return false
		}
		name := ""
		switch fn := p.Fun.(type) {
		case *ast.Ident:
			name = fn.Name
		case *ast.SelectorExpr:
			name = fn.Sel.Name
		}
		return name == "Conn" || name == "WithContext"
	}
	return false
}
