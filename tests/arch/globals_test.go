package arch

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var packageSetter = regexp.MustCompile(`^Set[A-Z]`)

// R15 / ARC-003: collaborators are constructor arguments, not process-wide
// state installed by a package-level Set* function after construction. The
// list of such setters may only shrink. platform/cookie is exempt: its Set*
// functions write response cookies, not package state.
func TestPackageSettersOnlyShrink(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/cookie" {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && packageSetter.MatchString(fn.Name.Name) {
				got[f.pkg+"."+fn.Name.Name] = true
			}
		}
	}
	ratchet(t, "R15 package-level setter", got, []string{
		"internal/authn.SetResetLockoutRepository",
		"internal/authn.SetResetTrustedDeviceRevoker",
		"internal/federation.SetAccessTokenLifetime",
		"internal/iam.SetAPIAuthzInvalidator",
		"internal/iam.SetPolicyRoleAttachments",
		"internal/iam.SetPolicyTenantDirectory",
		"internal/iam.SetPolicyUserRepository",
		"internal/iam.SetPolicyVersionHistory",
		"internal/iam.SetRolePolicyRepositories",
		"internal/iam.SetServiceAuthzInvalidator",
		"internal/iam.SetServiceEventService",
		"internal/iam.SetServiceUserRepository",
		"internal/oauth.SetClientAssertionReplayStore",
		"internal/platform/jwt.SetJTIChecker",
		"internal/platform/jwt.SetKeyRefresher",
		"internal/platform/middleware.SetStepUpTTLReader",
		"internal/tenant.SetMemberAccessInvalidator",
		"internal/tenant.SetMemberInviter",
		"internal/tenant.SetMemberSecurityNotifier",
		"internal/tenant.SetTenantCacheInvalidator",
	})
}

// R15 / ARC-003: the composition root (internal/app) and the transport
// (internal/server) must not install process-wide state in another package,
// neither by assigning one of its package variables (`security.OnX = ...`) nor
// by calling a package-level Set* function that writes one. Building a second
// App (a test harness, a worker) silently repointed the first. Inject the
// collaborator through a constructor, a middleware argument or the request
// instead. The list may only shrink.
func TestCompositionRootInstallsNoPackageState(t *testing.T) {
	files := parseInternal(t)
	pkgName := map[string]string{}          // internal/oauth -> oauth
	pkgVars := map[string]map[string]bool{} // package-level var names per package
	for _, f := range files {
		pkgName[f.pkg] = f.ast.Name.Name
		for _, decl := range f.ast.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				for _, n := range spec.(*ast.ValueSpec).Names {
					if pkgVars[f.pkg] == nil {
						pkgVars[f.pkg] = map[string]bool{}
					}
					pkgVars[f.pkg][n.Name] = true
				}
			}
		}
	}
	// Package-level Set* functions whose body assigns one of their package vars.
	writesPkgVar := map[string]bool{}
	for _, f := range files {
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil || !packageSetter.MatchString(fn.Name.Name) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if as, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range as.Lhs {
						if id, ok := lhs.(*ast.Ident); ok && pkgVars[f.pkg][id.Name] {
							writesPkgVar[f.pkg+"."+fn.Name.Name] = true
						}
					}
				}
				return true
			})
		}
	}

	got := map[string]bool{}
	for _, f := range files {
		if f.pkg != "internal/app" && f.pkg != "internal/server" {
			continue
		}
		local := map[string]string{} // name used in this file -> package path
		for _, imp := range f.ast.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(p, module) {
				continue
			}
			p = strings.TrimPrefix(p, module)
			name := pkgName[p]
			if imp.Name != nil {
				name = imp.Name.Name
			}
			local[name] = p
		}
		target := func(e ast.Expr) (string, string, bool) {
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				return "", "", false
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || local[id.Name] == "" {
				return "", "", false
			}
			return local[id.Name], sel.Sel.Name, true
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if p, name, ok := target(lhs); ok && pkgVars[p][name] {
						got[f.pkg+" assigns "+p+"."+name] = true
					}
				}
			case *ast.CallExpr:
				if p, name, ok := target(n.Fun); ok && writesPkgVar[p+"."+name] {
					got[f.pkg+" calls "+p+"."+name] = true
				}
			}
			return true
		})
	}
	ratchet(t, "R15 composition root installs package state", got, []string{
		"internal/app assigns internal/platform/middleware.OnAccessDenied",
		"internal/app assigns internal/platform/security.OnAccountLockout",
		"internal/app assigns internal/platform/security.OnImpossibleTravel",
		"internal/app assigns internal/platform/security.OnNewDeviceLogin",
		"internal/app calls internal/oauth.SetClientAssertionReplayStore",
		"internal/server assigns internal/platform/email.RedisClient",
		"internal/server assigns internal/platform/sms.RedisClient",
		"internal/server calls internal/platform/middleware.SetStepUpTTLReader",
	})
}
