package arch

import (
	"go/ast"
	"strings"
	"testing"
)

// R13 / ARC-008: a domain package has one tracer, declared once as
// `var tracer = otel.Tracer(...)`; every span starts from it. An inline
// otel.Tracer("...") call names a second instrumentation scope for the same
// package.
func TestDomainPackagesHaveOneTracer(t *testing.T) {
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" {
			continue
		}
		declared := map[ast.Node]bool{}
		for _, decl := range f.ast.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if ok && len(vs.Names) == 1 && vs.Names[0].Name == "tracer" && len(vs.Values) == 1 {
					declared[vs.Values[0]] = true
				}
			}
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Tracer" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "otel" && !declared[call] {
					t.Errorf("%s: otel.Tracer called outside the package's `var tracer` — use tracer.Start", f.path)
				}
			}
			return true
		})
	}
}

// R18 / ARC-005: "may this actor reach that tenant" has one implementation,
// tenancy.ActorAccess. A domain may keep a ValidateTenantAccess adapter for its
// own User/Tenant shapes, but the adapter must delegate to tenancy.ActorAccess
// rather than re-implement the comparison, which is how the five copies drifted.
func TestTenantAccessPredicatesDelegateToTenancy(t *testing.T) {
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/tenancy" {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if fn.Name.Name == "ActorAccess" {
				t.Errorf("%s: a second ActorAccess; the rule lives in internal/platform/tenancy", f.path)
				continue
			}
			if !strings.HasPrefix(fn.Name.Name, "ValidateTenantAccess") {
				continue
			}
			delegates := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ActorAccess" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "tenancy" {
						delegates = true
					}
				}
				return true
			})
			if !delegates {
				t.Errorf("%s: %s does not delegate to tenancy.ActorAccess", f.path, fn.Name.Name)
			}
		}
	}
}
