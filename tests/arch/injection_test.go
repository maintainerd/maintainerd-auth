package arch

import (
	"go/ast"
	"strings"
	"testing"
)

// R15 / ARC-012: dependencies arrive through the constructor. A Set* method
// whose whole body stores its argument in a field is post-construction
// injection: a caller that forgets it leaves the dependency nil. The list of
// such setters may only shrink.
func TestNoSetterInjection(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || !packageSetter.MatchString(fn.Name.Name) {
				continue
			}
			if len(fn.Body.List) != 1 {
				continue
			}
			as, ok := fn.Body.List[0].(*ast.AssignStmt)
			if !ok || len(as.Lhs) != 1 {
				continue
			}
			if _, ok := as.Lhs[0].(*ast.SelectorExpr); ok {
				got[f.pkg+"."+receiverType(fn)+"."+fn.Name.Name] = true
			}
		}
	}
	ratchet(t, "R15 setter injection", got, setterInjectionAllowList)
}

// R15 / ARC-012: a domain constructor takes no variadic "optional"
// dependency; an optional security collaborator is one forgotten argument
// away from off.
func TestConstructorsTakeNoVariadicDeps(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "New") || fn.Type.Params == nil {
				continue
			}
			params := fn.Type.Params.List
			if len(params) == 0 {
				continue
			}
			if _, ok := params[len(params)-1].Type.(*ast.Ellipsis); ok {
				got[f.pkg+"."+fn.Name.Name] = true
			}
		}
	}
	ratchet(t, "R15 variadic constructor deps", got, variadicConstructorAllowList)
}

// receiverType names the type a method is declared on.
func receiverType(fn *ast.FuncDecl) string {
	rt := fn.Recv.List[0].Type
	if s, ok := rt.(*ast.StarExpr); ok {
		rt = s.X
	}
	if id, ok := rt.(*ast.Ident); ok {
		return id.Name
	}
	return "?"
}
