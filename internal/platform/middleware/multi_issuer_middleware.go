package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

type FederatedIDPRecord struct {
	IdentityProviderID   int64
	TenantID             int64
	Provider             string
	AllowTokenFederation bool
	AllowJITProvisioning bool
	Status               string
}

type FederatedAudienceRecord struct {
	Audience string
}

type FederatedPrincipal struct {
	UserID   int64
	UserUUID string
	TenantID int64
}

type FederatedPrincipalResolver func(ctx context.Context, rawToken string, idpID int64, audAllowed func(aud string) bool) (*FederatedPrincipal, error)
type FederatedUserContextLoader func(ctx context.Context, userID int64, tenantID int64) (*authctx.AuthContext, error)

// FederatedIDPLookup returns every active, federation-enabled provider whose
// issuer is iss and whose allowed audiences include one of audiences. Issuers
// are shared across tenants (Google, Entra…), so the trust relationship is the
// (issuer, audience) pair, and only a single match is ever used (MTN-014).
type FederatedIDPLookup func(ctx context.Context, issuer string, audiences []string) ([]FederatedIDPRecord, error)
type FederatedAudienceLookup func(ctx context.Context, idpID int64) ([]FederatedAudienceRecord, error)

type multiIssuerTokenCache struct {
	mu       sync.RWMutex
	idpByIss map[string]cachedFederatedIDP
	ttl      time.Duration
}

type cachedFederatedIDP struct {
	idp    *FederatedIDPRecord
	expiry time.Time
}

func newMultiIssuerTokenCache(ttl time.Duration) *multiIssuerTokenCache {
	return &multiIssuerTokenCache{
		idpByIss: make(map[string]cachedFederatedIDP),
		ttl:      ttl,
	}
}

// get reports the cached record for iss and whether there is a live entry. A
// live entry with a nil record is a negative hit: the issuer is unknown or not
// enabled for federation, so the request is refused without a lookup.
func (c *multiIssuerTokenCache) get(iss string) (*FederatedIDPRecord, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.idpByIss[iss]
	if !ok || time.Now().After(entry.expiry) {
		return nil, false
	}
	return entry.idp, true
}

// multiIssuerCacheMax caps the entries, since iss is caller-chosen: junk
// issuers must not grow the map without bound. Past it, lookups just repeat.
const multiIssuerCacheMax = 1024

func (c *multiIssuerTokenCache) set(iss string, idp *FederatedIDPRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.idpByIss[iss]; !exists && len(c.idpByIss) >= multiIssuerCacheMax {
		return
	}
	c.idpByIss[iss] = cachedFederatedIDP{idp: idp, expiry: time.Now().Add(c.ttl)}
}

func MultiIssuerAuthMiddleware(
	idpLookup FederatedIDPLookup,
	audienceLookup FederatedAudienceLookup,
	resolvePrincipal FederatedPrincipalResolver,
	loadUserContext FederatedUserContextLoader,
) func(http.Handler) http.Handler {
	cache := newMultiIssuerTokenCache(5 * time.Minute)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			// "DPoP" is recognized alongside "Bearer" so a sender-constrained token
			// reaches the binding check below instead of falling through unvalidated.
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") && !strings.EqualFold(parts[0], schemeDPoP) {
				next.ServeHTTP(w, r)
				return
			}
			scheme := strings.ToLower(parts[0])
			rawToken := strings.TrimSpace(parts[1])
			if rawToken == "" {
				next.ServeHTTP(w, r)
				return
			}

			if iss := peekIss(rawToken); iss != "" && isFirstPartyIssuer(iss) {
				claims, err := jwtlib.ValidateAccessTokenWithContext(r.Context(), rawToken) // an ID token is not a bearer (TOK-005)
				if err != nil {
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					resp.Error(w, http.StatusUnauthorized, "Invalid or expired token")
					return
				}
				// A token bound to a DPoP key needs its proof here too, or this path
				// becomes the way around the binding.
				r, bindErr := enforceDPoPBinding(r, scheme, rawToken, claims)
				if bindErr != nil {
					writeInvalidToken(w, r, schemeDPoP, bindErr)
					return
				}
				next.ServeHTTP(w, r.WithContext(ContextWithJWTClaims(r.Context(), buildJWTClaims(r.Context(), claims))))
				return
			}

			var iss string
			var auds []string
			if rawClaims, err := peekIssAndClaims(rawToken); err == nil {
				iss, _ = rawClaims["iss"].(string)
				auds = audClaim(rawClaims)
			}
			if isFirstPartyIssuer(iss) {
				next.ServeHTTP(w, r)
				return
			}

			// No API route accepts an upstream token: each re-runs JWTAuthMiddleware,
			// which takes only auth-issued tokens. Upstream tokens reach the API
			// through RFC 8693 exchange. See
			// docs/adr/0004-upstream-idp-tokens-via-token-exchange.md.
			//
			// Keyed by (issuer, audiences): the unverified aud only picks which
			// tenant's IdP verifies the token; resolvePrincipal re-checks it.
			key := iss + "\n" + strings.Join(auds, "\n")
			idp, cached := cache.get(key)
			if !cached {
				found, err := idpLookup(r.Context(), iss, auds)
				if err != nil {
					respError401(w, "Invalid token")
					return
				}
				// Unknown or disabled issuers are cached too (TOK-005), so a stream
				// of foreign tokens costs one lookup per key per TTL, not one per
				// request. A lookup error is not cached. More than one match is
				// ambiguous: refuse it rather than pick a tenant (MTN-014).
				idp = nil
				if len(found) == 1 && found[0].Status == "active" && found[0].AllowTokenFederation {
					idp = &found[0]
				} else if len(found) > 1 {
					slog.WarnContext(r.Context(), "federated token matches identity providers in more than one tenant", "issuer", logging.Sanitize(iss), "matches", len(found))
				}
				cache.set(key, idp)
			}
			if idp == nil {
				respError401(w, "Invalid token")
				return
			}

			audiences, err := audienceLookup(r.Context(), idp.IdentityProviderID)
			if err != nil {
				respError401(w, "Invalid token")
				return
			}
			allowed := make(map[string]bool, len(audiences))
			for _, a := range audiences {
				allowed[a.Audience] = true
			}

			principal, err := resolvePrincipal(r.Context(), rawToken, idp.IdentityProviderID, func(aud string) bool {
				return allowed[aud]
			})
			if err != nil || principal == nil {
				respError401(w, "Invalid token")
				return
			}

			auth, err := loadUserContext(r.Context(), principal.UserID, principal.TenantID)
			if err != nil || auth == nil {
				respError401(w, "Invalid token")
				return
			}
			auth.Provider = &authctx.AuthProvider{
				IdentityProviderID: idp.IdentityProviderID,
			}
			r = WithAuthContext(r, auth)
			next.ServeHTTP(w, r)
		})
	}
}

func respError401(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	resp.Error(w, http.StatusUnauthorized, msg)
}

func peekIssAndClaims(rawToken string) (map[string]interface{}, error) {
	claims, _, err := jwtlib.ParseTokenUnverified(rawToken)
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// audClaim returns the aud claim as a list (RFC 7519 §4.1.3: string or array).
func audClaim(claims map[string]interface{}) []string {
	switch a := claims["aud"].(type) {
	case string:
		if a != "" {
			return []string{a}
		}
	case []interface{}:
		out := make([]string, 0, len(a))
		for _, v := range a {
			if s, ok := v.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func peekIss(rawToken string) string {
	claims, _, err := jwtlib.ParseTokenUnverified(rawToken)
	if err != nil {
		return ""
	}
	iss, _ := claims["iss"].(string)
	return iss
}

// isFirstPartyIssuer reports whether a token was minted by THIS deployment: its
// iss is exactly our issuer (jwt.IsSelfIssued). Anything else, including an
// unparseable token (peekIss returns ""), goes down the federation path. No
// client attribute can change this, so a client registered with a partner
// IdP's issuer as its domain cannot capture that IdP's tokens.
func isFirstPartyIssuer(iss string) bool {
	return jwtlib.IsSelfIssued(iss)
}
