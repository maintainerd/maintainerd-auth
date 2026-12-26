package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// jwtKey is the unexported context key type for JWTClaims, preventing key
// collisions with other packages.
type jwtKey struct{}

// JWTClaims holds the parsed claims extracted from a validated JWT.
// It is stored once by JWTAuthMiddleware and retrieved by downstream
// middleware and handlers via JWTClaimsFromRequest.
type JWTClaims struct {
	Sub         string
	UserUUID    uuid.UUID
	Service     string
	SubjectType string
	Scope       string
	Audience    string
	Issuer      string
	JTI         string
	ClientID    string
	ProviderID  string
	SessionID   string
	AMR         []string
	ACR         string
	Iat         int64
	// Exp is the token's exp claim (Unix seconds); 0 when absent.
	Exp int64
	// AuthTime is the auth_time claim: when the user last proved a factor.
	// Step-up freshness is measured from it (see StepUpIsFresh); 0 when absent.
	AuthTime int64
	// OAuthIssued is set on tokens the OAuth token endpoint handed to a client
	// (see OAuthIssuedClaim). Such a token is that client's credential, not the
	// user's login at this server.
	OAuthIssued bool
	// Actor is act.sub (RFC 8693 §4.1) on a delegated token: the client acting
	// for the user named in sub. "" on an ordinary token.
	Actor string
	// TenantUUID is the tenant this token was issued for, taken verbatim from the
	// `tenant_id` claim — whose VALUE is the tenant's opaque external UUID, never
	// the internal PK (least-disclosure, RFC 9068). The issuer stamps it and it is
	// a RESERVED claim, so no client- or federation-configured claim mapper can
	// forge it — a trustworthy tenant binding even on routes that do not run
	// UserContextMiddleware. uuid.Nil when the token carries no tenant.
	TenantUUID uuid.UUID
	// TenantID is TenantUUID resolved to the internal tenant PK (via the injected
	// tenant-ref resolver) so every scoping check that consumes an int64 tenant id
	// keeps working unchanged. Zero when there is no tenant or it cannot resolve.
	TenantID int64
}

// JWTClaimsFromRequest returns the JWTClaims stored in the request context
// by JWTAuthMiddleware, or nil if the middleware has not run.
func JWTClaimsFromRequest(r *http.Request) *JWTClaims {
	claims, _ := r.Context().Value(jwtKey{}).(*JWTClaims)
	return claims
}

func JWTClaimsFromContext(ctx context.Context) *JWTClaims {
	claims, _ := ctx.Value(jwtKey{}).(*JWTClaims)
	return claims
}

func ContextWithJWTClaims(ctx context.Context, claims *JWTClaims) context.Context {
	return context.WithValue(ctx, jwtKey{}, claims)
}

// WithJWTClaims returns a shallow copy of r with the given JWTClaims stored
// in its context. It is intended for use in tests.
func WithJWTClaims(r *http.Request, claims *JWTClaims) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), jwtKey{}, claims))
}

// JWTAuthMiddleware validates the Bearer token (or access_token cookie) and
// stores the parsed JWT claims in the request context for downstream use.
func JWTAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get authorization header first
		authHeader := r.Header.Get("Authorization")
		var token string
		var scheme string

		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			// "DPoP" is the scheme RFC 9449 §7.1 requires for a sender-constrained
			// token; it was previously unrecognized, so such a token could not be
			// used at all under its own scheme.
			if len(parts) == 2 {
				switch strings.ToLower(parts[0]) {
				case "bearer", schemeDPoP:
					scheme = strings.ToLower(parts[0])
					token = parts[1]
				}
			}
		}
		if token == "" {
			if v := cookie.AccessTokenFromRequest(r); v != "" {
				token, scheme = v, "cookie"
			}
		}

		if token == "" {
			// RFC 6750 §3.1: no credentials → a challenge without an error code.
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+config.AppPublicHostname+`"`)
			resp.Error(w, http.StatusUnauthorized, "No valid authentication found")
			return
		}

		// Validate the token AND that it is an access token. Signature plus
		// sub/aud/iss/exp does not distinguish an ID token from an access token —
		// see jwt.ValidateAccessTokenWithContext.
		rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
		if err != nil {
			writeInvalidToken(w, r, scheme, err)
			return
		}

		// A token carrying cnf.jkt is bound to a key and is only valid alongside a
		// proof of possession of that key.
		r, err = enforceDPoPBinding(r, scheme, token, rawClaims)
		if err != nil {
			writeInvalidToken(w, r, schemeDPoP, err)
			return
		}

		claims := buildJWTClaims(r.Context(), rawClaims)

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), jwtKey{}, claims)))
	})
}

// writeInvalidToken answers a rejected token with an RFC 6750 / RFC 9449
// challenge and a generic body. The cause stays in the server log: it can name
// an unknown kid, a rejected issuer or the revocation store's connection error,
// which is an oracle for an attacker and noise for a client (TOK-018). A token
// whose revocation could not be read is refused with 503 instead: a 401 makes
// the client sign its user out over an outage (PLT-054).
func writeInvalidToken(w http.ResponseWriter, r *http.Request, scheme string, cause error) {
	if errors.Is(cause, jwt.ErrRevocationUnknown) {
		slog.ErrorContext(r.Context(), "access token could not be checked", "error", logging.Sanitize(cause.Error()))
		resp.Error(w, http.StatusServiceUnavailable, "Unable to verify the access token, try again later")
		return
	}
	challenge := "Bearer"
	if scheme == schemeDPoP {
		challenge = "DPoP"
	}
	w.Header().Set("WWW-Authenticate", challenge+` realm="`+config.AppPublicHostname+`", error="invalid_token"`)
	slog.InfoContext(r.Context(), "access token rejected", "path", logging.Sanitize(r.URL.Path), "error", logging.Sanitize(cause.Error()))
	resp.ErrorWithCode(w, http.StatusUnauthorized, "invalid_token", "Invalid or expired token")
}

// buildJWTClaims maps validated raw token claims onto the typed JWTClaims used
// across the request lifecycle. Shared by the hard JWTAuthMiddleware and the
// session-aware OptionalUserContextMiddleware so the mapping lives in one place.
func buildJWTClaims(ctx context.Context, rawClaims map[string]any) *JWTClaims {
	// ValidateToken already guarantees sub is non-empty. Authn tokens often use
	// user UUIDs, while OAuth/OIDC tokens may use a pairwise subject; preserve
	// sub either way and populate UserUUID only when sub happens to be a UUID.
	sub, _ := rawClaims["sub"].(string)
	userUUID, _ := uuid.Parse(sub)

	scope, _ := rawClaims["scope"].(string)
	aud, _ := rawClaims["aud"].(string)
	iss, _ := rawClaims["iss"].(string)
	jti, _ := rawClaims["jti"].(string)
	clientID, _ := rawClaims["client_id"].(string)
	providerID, _ := rawClaims["provider_id"].(string)
	sessionID, _ := rawClaims["sid"].(string)
	service, _ := rawClaims["svc"].(string)
	subjectType, _ := rawClaims["sub_type"].(string)
	acr, _ := rawClaims["acr"].(string)
	amr := StringSliceClaim(rawClaims["amr"])
	iat := numericDateClaim(rawClaims["iat"])
	authTime := numericDateClaim(rawClaims["auth_time"])
	exp := numericDateClaim(rawClaims["exp"])
	oauthIssued, _ := rawClaims[OAuthIssuedClaim].(bool)
	act, _ := rawClaims["act"].(map[string]any)
	actor, _ := act["sub"].(string)

	// The tenant_id claim VALUE is the tenant's opaque UUID; keep it as TenantUUID
	// and resolve it back to the internal PK for TenantID (the id every scoping
	// check consumes).
	tenantUUIDStr, _ := rawClaims["tenant_id"].(string)
	tenantUUID, _ := uuid.Parse(tenantUUIDStr)

	return &JWTClaims{
		Sub:         sub,
		UserUUID:    userUUID,
		Service:     service,
		SubjectType: subjectType,
		Scope:       scope,
		Audience:    aud,
		Issuer:      iss,
		JTI:         jti,
		ClientID:    clientID,
		ProviderID:  providerID,
		SessionID:   sessionID,
		AMR:         amr,
		ACR:         acr,
		Iat:         iat,
		Exp:         exp,
		AuthTime:    authTime,
		OAuthIssued: oauthIssued,
		Actor:       actor,
		TenantUUID:  tenantUUID,
		TenantID:    shared.TenantIDByUUIDString(ctx, tenantUUIDStr),
	}
}

// TenantRefsMiddleware installs the tenant id<->uuid resolver on every request,
// so claim parsing (TenantID above) and token minting resolve tenants without
// process-wide state (ARC-003). The routers mount it at their root.
func TenantRefsMiddleware(refs shared.TenantRefResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(shared.WithTenantRefs(r.Context(), refs)))
		})
	}
}

// StringClaim reads a string claim of one of our tokens; anything else is "".
// REST, gRPC and refresh read claims with it (ARC-005).
func StringClaim(claims map[string]any, key string) string {
	v, _ := claims[key].(string)
	return v
}

// StringSliceClaim reads a JSON string-array claim (e.g. amr), dropping
// empty and non-string entries. REST and gRPC parse claims with it (ARC-005).
func StringSliceClaim(raw any) []string {
	values, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if s, ok := value.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

const DefaultStepUpTTLSeconds = 300

// StepUpTTLReader resolves the tenant-specific step-up TTL in seconds.
// With StepUpTTLMiddleware mounted, RequireStepUp uses the tenant's
// mfa_config.step_up_ttl_minutes instead of the default.
type StepUpTTLReader interface {
	StepUpTTLSecondsByTenant(ctx context.Context, tenantID int64) int64
}

type stepUpTTLReaderKey struct{}

// StepUpTTLMiddleware puts the tenant-aware step-up window on every request.
// The routers mount it at their root (ARC-003).
func StepUpTTLMiddleware(reader StepUpTTLReader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), stepUpTTLReaderKey{}, reader)))
		})
	}
}

// RequireStepUp requires an elevated token with acr=2 issued within the
// tenant's configured step-up freshness window (mfa_config.step_up_ttl_minutes).
// Falls back to 300 seconds when the request carries no reader or no tenant.
// It must run after JWTAuthMiddleware so JWTClaims are already present in
// the request context.
func RequireStepUp(next http.Handler) http.Handler {
	return RequireStepUpAt(nil)(next)
}

// RequireStepUpAt is RequireStepUp measuring freshness on clk (nil: the wall clock).
func RequireStepUpAt(clk clock.Clock) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := JWTClaimsFromRequest(r)
			if claims == nil {
				resp.Error(w, http.StatusUnauthorized, "No valid authentication found")
				return
			}
			if claims.ACR != jwt.ACRLevel2 {
				resp.ErrorWithCode(w, http.StatusForbidden, "step_up_required", "Step-up authentication required")
				return
			}
			if !StepUpIsFresh(claims, StepUpTTLSeconds(r), clock.Now(clk)) {
				resp.ErrorWithCode(w, http.StatusForbidden, "step_up_required", "Step-up authentication has expired; please re-authenticate")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// StepUpTTLSeconds is the tenant's step-up freshness window in seconds.
func StepUpTTLSeconds(r *http.Request) int64 {
	ttl := int64(DefaultStepUpTTLSeconds)
	if reader, _ := r.Context().Value(stepUpTTLReaderKey{}).(StepUpTTLReader); reader != nil {
		if auth := AuthFromRequest(r); auth != nil && auth.Tenant != nil {
			if tenantTTL := reader.StepUpTTLSecondsByTenant(r.Context(), auth.Tenant.TenantID); tenantTTL > 0 {
				ttl = tenantTTL
			}
		}
	}
	return ttl
}

// RequireRecentAuthentication requires the user to have authenticated within
// the step-up window, at any acr (IDP-020). It gates actions every account must
// be able to take — deleting the account, requesting erasure — including
// accounts with no second factor (password-only, federated), which can never
// pass RequireStepUp. Keycloak gates account deletion the same way.
//
// A stale acr=2 session answers step_up_required (the user has a factor; the
// step-up dialog refreshes auth_time); any other stale session answers
// reauthentication_required, and the user signs in again.
func RequireRecentAuthentication(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := JWTClaimsFromRequest(r)
		if claims == nil {
			resp.Error(w, http.StatusUnauthorized, "No valid authentication found")
			return
		}
		if !StepUpIsFresh(claims, StepUpTTLSeconds(r), time.Now()) {
			if claims.ACR == jwt.ACRLevel2 {
				resp.ErrorWithCode(w, http.StatusForbidden, "step_up_required", "Step-up authentication has expired; please re-authenticate")
				return
			}
			resp.ErrorWithCode(w, http.StatusForbidden, "reauthentication_required", "Sign in again to continue")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// StepUpIsFresh reports whether the factor behind claims was proven within ttl
// seconds of now. It reads auth_time, never iat: refresh mints a new token (new iat)
// that carries acr=2 forward, so iat says nothing about when MFA happened. A
// token with no auth_time is not fresh — fail closed and re-challenge.
func StepUpIsFresh(claims *JWTClaims, ttl int64, now time.Time) bool {
	return claims != nil && claims.AuthTime > 0 && now.Unix()-claims.AuthTime <= ttl
}

func numericDateClaim(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	}
	return 0
}
