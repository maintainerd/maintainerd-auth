package arch

import (
	"go/ast"
	"path/filepath"
	"strings"
	"testing"
)

// MTN-005, R1: a handler reads the tenant it acts on from tenancy.Scope, never
// from the auth context's Tenant, which is the caller's own tenant. Only the
// cross-tenant authorizer (R2) may make the two differ, so a handler that reads
// auth.Tenant would silently ignore a granted cross-tenant scope, or worse, a
// future one would act on the caller's tenant when it meant the target.
func TestHandlersReadTenantFromScope(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if !strings.HasPrefix(filepath.Base(f.path), "handler") {
			continue
		}
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			authVars := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for i, rhs := range x.Rhs {
						if isAuthContextCall(rhs) && i < len(x.Lhs) {
							if id, ok := x.Lhs[i].(*ast.Ident); ok {
								authVars[id.Name] = true
							}
						}
					}
				case *ast.SelectorExpr:
					if x.Sel.Name != "Tenant" {
						return true
					}
					if id, ok := x.X.(*ast.Ident); (ok && authVars[id.Name]) || isAuthContextCall(x.X) {
						got[f.path+": "+fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	ratchet(t, "MTN-005 handlers read the tenant from tenancy.Scope", got, handlerAuthTenantAllowList)
}

// MTN-004, R2: "may this caller act on that tenant" is decided only by
// middleware.AuthorizeCrossTenant (and IsRootActor). A function that loads the
// root tenant (GetSystem/FindSystem) and compares its TenantID is a second,
// hand-written cross-tenant rule. The allow-list holds data rules that are not
// about the caller, each with its reason.
func TestOnlyTheAuthorizerComparesWithTheRootTenant(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if strings.HasPrefix(f.pkg, "internal/setup") {
			continue // setup creates and seeds the root tenant
		}
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			roots := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if as, ok := n.(*ast.AssignStmt); ok {
					for i, rhs := range as.Rhs {
						call, ok := rhs.(*ast.CallExpr)
						if !ok || i >= len(as.Lhs) && len(as.Rhs) != 1 {
							continue
						}
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "GetSystem" || sel.Sel.Name == "FindSystem") {
							if id, ok := as.Lhs[0].(*ast.Ident); ok {
								roots[id.Name] = true
							}
						}
					}
				}
				return true
			})
			isRootID := func(e ast.Expr) bool {
				sel, ok := e.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "TenantID" {
					return false
				}
				id, ok := sel.X.(*ast.Ident)
				return ok && roots[id.Name]
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if be, ok := n.(*ast.BinaryExpr); ok && (be.Op.String() == "==" || be.Op.String() == "!=") && (isRootID(be.X) || isRootID(be.Y)) {
					got[f.path+": "+fn.Name.Name] = true
				}
				return true
			})
		}
	}
	ratchet(t, "MTN-004 only the cross-tenant authorizer compares with the root tenant", got, rootComparisonAllowList)
}

// isAuthContextCall reports whether e is middleware.AuthFromRequest(...) or
// middleware.AuthFromContext(...).
func isAuthContextCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (sel.Sel.Name == "AuthFromRequest" || sel.Sel.Name == "AuthFromContext")
}

// MTN-005, R3: every exported method of a repository over a tenant-owned table
// (a model with a TenantID field) scopes its query with database.TenantScope or
// TenantScopeOn. The exceptions are listed in repositoryUnscopedAllowList with
// the reason each one needs no tenant: lookups by a globally unique public
// identifier made before the tenant is known, follow-ups by an internal primary
// key the caller loaded through a scoped finder, workers and retention sweeps
// that span every tenant, and setup.
func TestTenantOwnedRepositoriesUseTenantScope(t *testing.T) {
	files := parseInternal(t)

	// pkg.Type of every model that maps a table and carries a TenantID field.
	tableTypes := map[string]bool{}
	for _, f := range files {
		for _, d := range f.ast.Decls {
			// tenants itself is the tenant, not a table a tenant owns.
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "TableName" && fn.Recv != nil && tableNameOf(fn) != "tenants" {
				tableTypes[f.pkg+"."+recvType(fn)] = true
			}
		}
	}
	owned := map[string]bool{}
	for _, f := range files {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || !tableTypes[f.pkg+"."+ts.Name.Name] {
				return true
			}
			for _, fld := range st.Fields.List {
				for _, name := range fld.Names {
					if name.Name == "TenantID" {
						owned[f.pkg+"."+ts.Name.Name] = true
					}
				}
			}
			return true
		})
	}

	// Unexported helpers that apply the scope: a method delegating to one is
	// scoped too (e.g. FindByUUIDAndTenantID and its ForUpdate twin).
	scopedHelpers := map[string]bool{}
	for _, f := range files {
		for _, d := range f.ast.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil && !fn.Name.IsExported() && callsTenantScope(fn.Body) {
				scopedHelpers[f.pkg+"."+fn.Name.Name] = true
			}
		}
	}

	got := map[string]bool{}
	for _, f := range files {
		if !strings.HasPrefix(filepath.Base(f.path), "repository_") {
			continue
		}
		// Repositories built on BaseRepository[Model] over a tenant-owned model.
		repoOwned := map[string]bool{}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				for _, fld := range st.Fields.List {
					if m := baseRepositoryModel(fld.Type); m != "" && owned[f.pkg+"."+m] {
						repoOwned[ts.Name.Name] = true
					}
				}
			}
			return true
		})
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || !fn.Name.IsExported() || fn.Name.Name == "WithTx" {
				continue
			}
			touches := repoOwned[recvType(fn)]
			scoped := callsTenantScope(fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					if owned[f.pkg+"."+x.Name] {
						touches = true
					}
				case *ast.SelectorExpr:
					if scopedHelpers[f.pkg+"."+x.Sel.Name] {
						scoped = true
					}
				}
				return true
			})
			if touches && !scoped {
				got[f.path+": "+recvType(fn)+"."+fn.Name.Name] = true
			}
		}
	}
	allowed := make([]string, 0, len(repositoryUnscopedAllowList))
	for _, u := range repositoryUnscopedAllowList {
		if strings.TrimSpace(u.reason) == "" {
			t.Errorf("R3 allow-list entry %q has no reason", u.method)
		}
		allowed = append(allowed, u.method)
	}
	ratchet(t, "MTN-005 R3 tenant-owned repositories use database.TenantScope", got, allowed)
}

// callsTenantScope reports whether body references database.TenantScope or
// TenantScopeOn.
func callsTenantScope(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if x, ok := n.(*ast.SelectorExpr); ok && (x.Sel.Name == "TenantScope" || x.Sel.Name == "TenantScopeOn") {
			found = true
		}
		return !found
	})
	return found
}

// tableNameOf returns the literal a TableName method returns, or "".
func tableNameOf(fn *ast.FuncDecl) string {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return ""
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	lit, ok := ret.Results[0].(*ast.BasicLit)
	if !ok {
		return ""
	}
	return strings.Trim(lit.Value, "`\"")
}

// unscoped is one allowlisted repository method and why it needs no tenant.
type unscoped struct{ method, reason string }

// recvType is the receiver's type name, pointer or not.
func recvType(fn *ast.FuncDecl) string {
	e := fn.Recv.List[0].Type
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// baseRepositoryModel returns X for an embedded *BaseRepository[X] or
// *database.BaseRepository[X] field, else "".
func baseRepositoryModel(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	idx, ok := e.(*ast.IndexExpr)
	if !ok {
		return ""
	}
	name := ""
	switch x := idx.X.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	}
	if name != "BaseRepository" {
		return ""
	}
	if id, ok := idx.Index.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
