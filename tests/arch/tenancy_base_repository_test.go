package arch

import (
	"go/ast"
	"path/filepath"
	"strings"
	"testing"
)

// baseByUUIDMethods are the BaseRepository methods that take only a UUID, with
// no tenant: a repository embedding BaseRepository[Model] promotes them.
var baseByUUIDMethods = []string{"FindByUUID", "UpdateByUUID", "DeleteByUUID"}

// MTN-005, R3 (base repository): a repository over a tenant-owned model that
// embeds BaseRepository promotes FindByUUID, UpdateByUUID and DeleteByUUID,
// which name no tenant. Each such repository either declares its own version
// of the method (and so falls under TestTenantOwnedRepositoriesUseTenantScope)
// or is listed in baseRepositoryByUUIDAllowList with the reason its callers
// may use the unscoped one. A new tenant-owned repository fails here until it
// does one or the other.
func TestTenantOwnedRepositoriesPromoteNoUnscopedByUUID(t *testing.T) {
	files := parseInternal(t)
	owned := tenantOwnedModels(files)

	got := map[string]bool{}
	for _, f := range files {
		if !strings.HasPrefix(filepath.Base(f.path), "repository_") {
			continue
		}
		repos := map[string]bool{}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				for _, fld := range st.Fields.List {
					if m := baseRepositoryModel(fld.Type); m != "" && owned[f.pkg+"."+m] && len(fld.Names) == 0 {
						repos[ts.Name.Name] = true
					}
				}
			}
			return true
		})
		if len(repos) == 0 {
			continue
		}
		declared := map[string]bool{}
		for _, other := range files {
			if other.pkg != f.pkg {
				continue
			}
			for _, d := range other.ast.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil {
					declared[recvType(fn)+"."+fn.Name.Name] = true
				}
			}
		}
		for repo := range repos {
			for _, m := range baseByUUIDMethods {
				if !declared[repo+"."+m] {
					got[f.path+": "+repo+"."+m] = true
				}
			}
		}
	}
	allowed := make([]string, 0, len(baseRepositoryByUUIDAllowList))
	for _, u := range baseRepositoryByUUIDAllowList {
		if strings.TrimSpace(u.reason) == "" {
			t.Errorf("base-repository allow-list entry %q has no reason", u.method)
		}
		allowed = append(allowed, u.method)
	}
	ratchet(t, "MTN-005 R3 tenant-owned repositories promote no unscoped FindByUUID/UpdateByUUID/DeleteByUUID", got, allowed)
}

// tenantOwnedModels returns pkg.Type of every model that maps a table other
// than tenants and carries a TenantID field.
func tenantOwnedModels(files []sourceFile) map[string]bool {
	tableTypes := map[string]bool{}
	for _, f := range files {
		for _, d := range f.ast.Decls {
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
	return owned
}
