package arch

import (
	"go/ast"
	"regexp"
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
		"internal/oauth.SetBrokerAccountLinkVerifier",
		"internal/oauth.SetBrokerCallbackResolver",
		"internal/oauth.SetBrokerMFAChallenger",
		"internal/oauth.SetBrokerProviderResolver",
		"internal/oauth.SetClientAssertionReplayStore",
		"internal/oauth.SetLogoutTokenReplayStore",
		"internal/oauth.SetUpstreamTokenExchanger",
		"internal/oauth.SetWorkloadIdentityExchanger",
		"internal/platform/jwt.SetAcceptedIssuers",
		"internal/platform/jwt.SetJTIChecker",
		"internal/platform/jwt.SetKeyRefresher",
		"internal/platform/middleware.SetCORSOriginResolver",
		"internal/platform/middleware.SetStepUpTTLReader",
		"internal/shared.SetTenantRefResolver",
		"internal/tenant.SetMemberAccessInvalidator",
		"internal/tenant.SetMemberInviter",
		"internal/tenant.SetMemberSecurityNotifier",
		"internal/tenant.SetTenantCacheInvalidator",
	})
}
