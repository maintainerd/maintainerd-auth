package idp

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// checkMicrosoftTenantAllowed applies the provider's optional allowed_tenant_ids
// to a token from a Microsoft multi-tenant authority (common/organizations).
// Like Auth0 and Keycloak, such an issuer admits any Entra tenant by default:
// validateOIDCToken already pins `iss` to the {tenantid} template filled with the
// token's own `tid`, and its email is untrusted without xms_edov. When the list
// is set, only those tenants are admitted; "*" admits any (IDP-007).
func checkMicrosoftTenantAllowed(idp *IdentityProvider, claims map[string]any) error {
	if !isMicrosoftMultiTenantIssuer(idp.IssuerOrEmpty()) {
		return nil
	}
	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return err
	}
	if len(cfg.AllowedTenantIDs) == 0 {
		return nil
	}
	tid, _ := claims["tid"].(string)
	for _, allowed := range cfg.AllowedTenantIDs {
		if allowed == "*" || (tid != "" && strings.EqualFold(allowed, tid)) {
			return nil
		}
	}
	return fmt.Errorf("microsoft tenant %q is not allowed for this provider", tid)
}

// validateMicrosoftMultiTenantIssuer re-imposes issuer validation that go-oidc
// skipped for an Azure multi-tenant authority. The rule (Microsoft identity
// platform docs): the id_token's `iss` MUST equal
// "https://login.microsoftonline.com/{tid}/v2.0" where {tid} is the token's own
// `tid` claim — a GUID. This confirms the token was minted by the SAME
// authority host we discovered against and that its issuer path segment is the
// tenant the token itself declares (so a token cannot claim one tenant in `tid`
// while being issued by another).
func validateMicrosoftMultiTenantIssuer(configuredIssuer, tokenIssuer string, claims map[string]any) error {
	tid := stringClaim(claims, "tid")
	if tid == "" || !microsoftTenantIDPattern.MatchString(tid) {
		return apperror.NewUnauthorized("Microsoft token missing a valid tenant id (tid) claim")
	}
	// Rebuild the expected issuer on the SAME authority host the operator
	// configured (common/organizations/consumers → concrete tenant).
	authority := strings.SplitN(strings.TrimPrefix(configuredIssuer, "https://"), "/", 2)[0]
	expected := "https://" + authority + "/" + tid + "/v2.0"
	if strings.TrimRight(tokenIssuer, "/") != expected {
		return apperror.NewUnauthorized("Microsoft token issuer does not match its tenant id")
	}
	return nil
}

// microsoftMultiTenantIssuer matches the Azure AD v2 "shared" authorities
// (common / organizations / consumers). Their discovery document declares a
// LITERAL "{tenantid}" template as the issuer, so go-oidc's byte-for-byte
// issuer check rejects it. Host is pinned to the Microsoft login authorities,
// including the US-gov and China clouds.
var microsoftMultiTenantIssuer = regexp.MustCompile(
	`^https://login\.(microsoftonline\.com|microsoftonline\.us|partner\.microsoftonline\.cn)/(common|organizations|consumers)/v2\.0/?$`)

// microsoftTenantIDPattern matches an Azure tenant GUID, so a token's `tid`
// claim cannot smuggle path segments into the reconstructed issuer.
var microsoftTenantIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isMicrosoftMultiTenantIssuer(issuer string) bool {
	return microsoftMultiTenantIssuer.MatchString(strings.TrimSpace(issuer))
}
