package arch

import (
	"go/ast"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// R6 / ARC-009: a service speaks Go, not HTTP. No service_*.go in a domain
// imports the router or the response writer.
func TestServicesDoNotWriteHTTP(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" || !strings.HasPrefix(filepath.Base(f.path), "service_") {
			continue
		}
		for _, imp := range f.ast.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "github.com/go-chi/chi/v5" || p == module+"internal/platform/response" {
				got[f.path+" -> "+p] = true
			}
		}
	}
	ratchet(t, "R6 services do not write HTTP", got, nil)
}

// R6 / ARC-009: the handler reads the request and hands the service plain
// values, so another transport can call it.
func TestServicesTakeNoHTTPRequest(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" || !strings.HasPrefix(filepath.Base(f.path), "service_") {
			continue
		}
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			for _, p := range fn.Type.Params.List {
				star, ok := p.Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				if sel, ok := star.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Request" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "http" {
						got[f.path+": "+fn.Name.Name] = true
					}
				}
			}
		}
	}
	ratchet(t, "R6 services take no *http.Request", got, nil)
}

// R6 / ARC-009: a handler holds services, not repositories. A repository on a
// handler means a query, and usually a tenant check, that no service and no
// other transport shares.
func TestHandlersHoldNoRepositories(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" || !strings.HasPrefix(filepath.Base(f.path), "handler_") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return false
			}
			for _, fld := range st.Fields.List {
				if name := typeName(fld.Type); strings.HasSuffix(name, "Repository") {
					got[f.pkg+"."+ts.Name.Name+" holds "+name] = true
				}
			}
			return false
		})
	}
	ratchet(t, "R6 handlers hold no repositories", got, handlerRepositoryAllowList)
}

// R7 / ARC-009: the transport's dependency bundle has no database handle and no
// repository, so a handler cannot query past the services. Middleware that needs
// a read gets an interface with that read alone.
func TestTransportBundleHoldsNoStores(t *testing.T) {
	got, fields := map[string]bool{}, 0
	for _, f := range parseInternal(t) {
		if f.pkg != "internal/server" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok || ts.Name.Name != "Application" {
				return true
			}
			for _, fld := range ts.Type.(*ast.StructType).Fields.List {
				fields++
				typ := fld.Type
				if star, ok := typ.(*ast.StarExpr); ok {
					typ = star.X
				}
				sel, ok := typ.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && (pkg.Name == "gorm" || strings.HasSuffix(sel.Sel.Name, "Repository")) {
					got[pkg.Name+"."+sel.Sel.Name] = true
				}
			}
			return false
		})
	}
	if fields == 0 {
		t.Fatal("server.Application not found: the rule checks nothing")
	}
	ratchet(t, "R7 the transport bundle holds no stores", got, nil)
}

// R7 / ARC-009: the transport builds handlers from the services internal/app
// hands it; it never constructs a service or a repository itself.
func TestTransportBuildsNoServices(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg != "internal/server" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			name := sel.Sel.Name
			if strings.HasPrefix(name, "New") && (strings.HasSuffix(name, "Service") || strings.HasSuffix(name, "Repository")) {
				got[f.path+": "+name] = true
			}
			return true
		})
	}
	ratchet(t, "R7 transport builds no services", got, nil)
}

// R1 / ARC-011: internal/app wires; it signs, hashes, randomises and speaks
// HTTP nowhere. Those mechanisms belong to the domain or platform package
// that owns them (the webhook delivery pipeline lives in internal/webhook).
func TestCompositionRootHoldsNoMechanism(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg != "internal/app" {
			continue
		}
		for _, imp := range f.ast.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, "crypto/") || p == "net/http" || strings.HasPrefix(p, "math/rand") {
				got[f.path+" -> "+p] = true
			}
		}
	}
	ratchet(t, "R1 composition root holds no mechanism", got, nil)
}

// typeName is the bare name of a field type: *pkg.FooRepository -> FooRepository.
func typeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.Ident:
		return x.Name
	}
	return ""
}
