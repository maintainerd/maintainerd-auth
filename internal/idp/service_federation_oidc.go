package idp

import (
	"context"
	"fmt"
	"strings"
	"time"

	oidclib "github.com/coreos/go-oidc/v3/oidc"
)

// oidcClockSkewLeeway is the allowed clock skew when verifying upstream provider
// id_tokens. go-oidc's expiry check (t.Expiry.Before(now)) has no built-in
// tolerance, so a small clock difference between us and the IdP would spuriously
// reject freshly-issued tokens. We shift the verifier's notion of "now" slightly
// into the past via oidc.Config.Now, which the library supports natively. This
// only tolerates a bounded skew — it never disables the expiry check.
const oidcClockSkewLeeway = 1 * time.Minute

// oidcSkewedNow returns the clock function passed to oidc.Config.Now so token
// verification tolerates a small clock skew without weakening expiry enforcement.
func oidcSkewedNow() func() time.Time {
	return func() time.Time { return time.Now().Add(-oidcClockSkewLeeway) }
}

// validateOIDCToken fetches the provider's OIDC discovery doc, verifies the
// token's signature + standard claims, and returns the raw claims map.
func (s *federationService) validateOIDCToken(ctx context.Context, issuer, clientID, rawToken string) (map[string]interface{}, error) {
	octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
	provider, err := s.getOrDiscoverProvider(octx, issuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery failed for %s: %w", issuer, err)
	}

	if clientID == "" {
		return nil, fmt.Errorf("OIDC client_id is required")
	}
	// For Azure AD multi-tenant, go-oidc cannot check `iss` against the
	// "{tenantid}" template it discovered, so we skip its issuer check and
	// re-impose it manually below against the token's concrete `tid`. Every
	// other provider keeps go-oidc's standard issuer verification.
	msMultiTenant := isMicrosoftMultiTenantIssuer(issuer)
	verifierCfg := &oidclib.Config{ClientID: clientID, Now: oidcSkewedNow(), SkipIssuerCheck: msMultiTenant}
	verifier := provider.Verifier(verifierCfg)

	// No evict-and-rediscover on failure: go-oidc's key set already refetches the
	// JWKS on an unknown kid, and evicting on every bad token let anonymous
	// callers drive unbounded discovery fetches upstream (IDP-030).
	idToken, verr := verifier.Verify(ctx, rawToken)
	if verr != nil {
		return nil, fmt.Errorf("token verification failed: %w", verr)
	}

	var claims map[string]interface{}
	_ = idToken.Claims(&claims)

	if msMultiTenant {
		if err := validateMicrosoftMultiTenantIssuer(issuer, idToken.Issuer, claims); err != nil {
			return nil, err
		}
	}
	return claims, nil
}

// newOIDCProviderTolerant performs OIDC discovery, absorbing two provider
// quirks that otherwise fail go-oidc's strict issuer match:
//
//   - Trailing-slash disagreement: Auth0 declares "https://tenant.auth0.com/"
//     (slash) while its dashboard shows the bare domain; Cognito declares no
//     slash. An operator pasting the console value can be off by one character.
//     Retried with the alternate slash form. The Provider carries the DISCOVERED
//     issuer, so id_token `iss`/JWKS verification is unchanged — only the lookup
//     key is relaxed, both forms targeting the same operator-configured host.
//   - Azure AD multi-tenant: the "{tenantid}" template issuer is accepted via
//     InsecureIssuerURLContext, and issuer validation is re-imposed MANUALLY at
//     token-verify time against the token's own `tid` (see validateOIDCToken),
//     so this does not weaken the issuer boundary — it moves it to where the
//     concrete tenant id is known.
func newOIDCProviderTolerant(ctx context.Context, issuer string) (*oidclib.Provider, error) {
	if isMicrosoftMultiTenantIssuer(issuer) {
		ictx := oidclib.InsecureIssuerURLContext(ctx, strings.TrimRight(issuer, "/"))
		if p, perr := oidclib.NewProvider(ictx, strings.TrimRight(issuer, "/")); perr == nil {
			return p, nil
		}
	}
	provider, err := oidclib.NewProvider(ctx, issuer)
	if err == nil {
		return provider, nil
	}
	alt := strings.TrimSuffix(issuer, "/")
	if alt == issuer {
		alt = issuer + "/"
	}
	if altProvider, altErr := oidclib.NewProvider(ctx, alt); altErr == nil {
		return altProvider, nil
	}
	// Report the error for the value the operator actually configured.
	return nil, err
}

func (s *federationService) getOrDiscoverProvider(ctx context.Context, issuer string) (*oidclib.Provider, error) {
	if cached, ok := s.providerCache.Load(issuer); ok {
		if c, ok := cached.(cachedOIDCProvider); ok && time.Since(c.at) < oidcProviderCacheTTL {
			return c.provider, nil
		}
	}
	provider, err := newOIDCProviderTolerant(ctx, issuer)
	if err != nil {
		return nil, err
	}
	// Cached under the CONFIGURED issuer, so every later lookup with the stored
	// value hits the cache regardless of which slash form discovery accepted.
	s.providerCache.Store(issuer, cachedOIDCProvider{provider: provider, at: time.Now()})
	return provider, nil
}

// oidcProviderCacheTTL bounds how long discovery metadata is reused, so an
// upstream's changed endpoints are eventually picked up (IDP-030).
const oidcProviderCacheTTL = 24 * time.Hour

type cachedOIDCProvider struct {
	provider *oidclib.Provider
	at       time.Time
}
