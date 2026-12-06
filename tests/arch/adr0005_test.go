package arch

import (
	"go/ast"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ADR-0005 ratchets. Each count may only shrink: a larger count fails, and so
// does a smaller one until its limit here is lowered to match.
const (
	// WithTx methods (declared or in an interface) under internal/. Transactions
	// travel in the context instead (database.RunInTx / database.Conn).
	maxWithTxMethods = 212
	// Lines in internal/app/adapters_*.go (tests excluded). An adapter stays only
	// where the shapes really differ.
	maxAdapterLines = 3237
)

func countRatchet(t *testing.T, rule string, got, limit int) {
	t.Helper()
	switch {
	case got > limit:
		t.Errorf("%s: %d, above the limit of %d", rule, got, limit)
	case got < limit:
		t.Errorf("%s: down to %d; lower the limit from %d to %d", rule, got, limit, got)
	}
}

func TestWithTxMethodsOnlyShrink(t *testing.T) {
	got := 0
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Recv != nil && x.Name.Name == "WithTx" {
					got++
				}
			case *ast.InterfaceType:
				for _, m := range x.Methods.List {
					for _, name := range m.Names {
						if name.Name == "WithTx" {
							got++
						}
					}
				}
			}
			return true
		})
	}
	countRatchet(t, "ADR-0005 WithTx methods", got, maxWithTxMethods)
}

func TestAdapterLinesOnlyShrink(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(repoRoot(t), "internal", "app", "adapters_*.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		got += strings.Count(string(data), "\n")
	}
	countRatchet(t, "ADR-0005 adapter lines in internal/app", got, maxAdapterLines)
}

// A port (an interface in a domain's deps.go) takes no *gorm.DB: the
// transaction travels in the context.
func TestPortsDoNotMentionGorm(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if filepath.Base(f.path) != "deps.go" || domainOf(f.pkg) == "" {
			continue
		}
		for _, d := range f.ast.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if it, ok := ts.Type.(*ast.InterfaceType); ok && mentionsGormDB(it) {
					got[f.pkg+"."+ts.Name.Name] = true
				}
			}
		}
	}
	ratchet(t, "ADR-0005 ports mention *gorm.DB", got, portsMentioningGormAllowList)
}

func mentionsGormDB(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "DB" {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "gorm" {
				found = true
			}
		}
		return !found
	})
	return found
}

// Today's ports that mention *gorm.DB. The list may only shrink.
var portsMentioningGormAllowList = []string{
	"internal/authn.ClientRepository",
	"internal/authn.IdentityProviderRepository",
	"internal/authn.InviteRepository",
	"internal/authn.RegistrationFlowRoleRepository",
	"internal/authn.RoleRepository",
	"internal/authn.TenantMembershipJoiner",
	"internal/client.APIRepository",
	"internal/client.IdentityProviderRepository",
	"internal/client.PermissionRepository",
	"internal/client.RoleRepository",
	"internal/client.TenantRepository",
	"internal/client.UserRepository",
	"internal/iam.ClientRepository",
	"internal/iam.TenantRepository",
	"internal/iam.UserRepository",
	"internal/idp.ClientRepository",
	"internal/idp.RegistrationFlowInviteCounter",
	"internal/idp.RolePermissionNameReader",
	"internal/idp.RoleRepository",
	"internal/idp.TenantRepository",
	"internal/idp.UserIdentityRepository",
	"internal/idp.UserRepository",
	"internal/idp.UserRoleRepository",
	"internal/invite.ClientRepository",
	"internal/invite.RegistrationFlowRepository",
	"internal/invite.RoleRepository",
	"internal/mfa.UserRepository",
	"internal/oauth.ClientRepository",
	"internal/oauth.ClientURIRepository",
	"internal/oauth.TenantRepository",
	"internal/oauth.UserIdentityRepository",
	"internal/oauth.UserRepository",
	"internal/tenant.TenantSeeder",
	"internal/tenant.UserProvisioner",
	"internal/user.ClientRepository",
	"internal/user.IdentityProviderRepository",
	"internal/user.RoleRepository",
	"internal/user.TenantRepository",
	"internal/user.UserMFABackupCodeRepository",
}
