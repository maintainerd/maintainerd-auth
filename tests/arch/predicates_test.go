package arch

import (
	"go/ast"
	"sort"
	"strings"
	"testing"
)

// onceRepoWide are rules and helpers that were copy-pasted across packages and
// drifted (ARC-005). Each may have one package-level definition under internal/.
var onceRepoWide = []string{
	"ValidateTenantAccess", "DefaultPasswordPolicy", "UserActor", "ServiceActor",
	"validateUsernameCharset", "UsernameCharset", "isRedeemableBackupCodeHash", "IsBcryptHash",
	"coalesceAuthEventService", "OrNoop", "clientTenantID", "validateDateFormat",
	"publicAuthSurface", "writeJSON", "stringClaim", "int64Claim", "stringSliceClaim",
	"SystemBrandingThemeDefaults", "mapFromJSON", "derefString", "derefStr", "ptrOrEmpty",
	"canonicalPasswordConfigAliases", "intFromMap", "boolFromMap",
}

// R18 / ARC-005: one definition per rule. The allow-list names the copies left
// (with their packages) and may only shrink.
func TestSharedRulesDefinedOnce(t *testing.T) {
	watch := map[string]bool{}
	for _, n := range onceRepoWide {
		watch[n] = true
	}
	where := map[string][]string{}
	for _, f := range parseInternal(t) {
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && watch[fn.Name.Name] {
				where[fn.Name.Name] = append(where[fn.Name.Name], f.pkg)
			}
		}
	}
	got := map[string]bool{}
	for name, pkgs := range where {
		if len(pkgs) > 1 {
			sort.Strings(pkgs)
			got[name+" in "+strings.Join(pkgs, ", ")] = true
		}
	}
	ratchet(t, "R18 rule defined more than once", got, []string{
		// Typed per-domain adapters (each domain has its own User/Tenant/Client
		// structs); folding them needs a kernel type or port.
		"ValidateTenantAccess in internal/client, internal/iam, internal/idp, internal/user",
		"clientTenantID in internal/authn, internal/oauth",
	})
}
