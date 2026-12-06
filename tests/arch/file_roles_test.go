package arch

import (
	"go/ast"
	"path/filepath"
	"strings"
	"testing"
)

// R5 / ARC-019: each file role holds only its own kind of code, so a reader
// finds a package's wire shapes, handlers and validation where
// code-structure.md says they are:
//   - an API DTO (a type named *DTO) is declared in types.go; aliases over
//     platform DTOs in foundation.go are glue and allowed;
//   - a *Handler method lives in a handler_*.go file;
//   - a Validate method lives in a validation_*.go file;
//   - deps.go and foundation.go declare contracts and glue: no function there
//     branches.
func TestFileRolesHoldOnlyTheirCode(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" {
			continue
		}
		base := filepath.Base(f.path)
		for _, decl := range f.ast.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if ok && ts.Assign == 0 && strings.HasSuffix(ts.Name.Name, "DTO") && base != "types.go" {
						got[f.path+": DTO "+ts.Name.Name] = true
					}
				}
			case *ast.FuncDecl:
				name := d.Name.Name
				if recv := receiverName(d); recv != "" {
					if strings.HasSuffix(recv, "Handler") && !strings.HasPrefix(base, "handler_") {
						got[f.path+": handler method "+recv+"."+name] = true
					}
					if name == "Validate" && !strings.HasPrefix(base, "validation_") {
						got[f.path+": "+recv+".Validate"] = true
					}
					name = recv + "." + name
				}
				if (base == "deps.go" || base == "foundation.go") && d.Body != nil && cyclomatic(d.Body) > 1 {
					got[f.path+": logic in "+name] = true
				}
			}
		}
	}
	ratchet(t, "R5 file roles hold only their code", got, fileRoleAllowList)
}

// receiverName is the bare type name of a method's receiver, or "" for a
// plain function: (h *FooHandler) -> FooHandler, (r *repo[T]) -> repo.
func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	e := fn.Recv.List[0].Type
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// cyclomatic is gocyclo's count for a body: one, plus one per if, for, range,
// non-default case and comm clause, && and ||. Function literals count toward
// the function that holds them, as in gocyclo.
func cyclomatic(body ast.Node) int {
	n := 1
	ast.Inspect(body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			n++
		case *ast.CaseClause:
			if x.List != nil {
				n++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				n++
			}
		case *ast.BinaryExpr:
			if op := x.Op.String(); op == "&&" || op == "||" {
				n++
			}
		}
		return true
	})
	return n
}
