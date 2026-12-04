package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// multiIssuerSpy builds MultiIssuerAuthMiddleware with lookups that record
// whether the federation path was reached and resolve to a principal if it is.
func multiIssuerSpy(federated *bool) func(http.Handler) http.Handler {
	return MultiIssuerAuthMiddleware(
		func(context.Context, string, []string) ([]FederatedIDPRecord, error) {
			*federated = true
			return []FederatedIDPRecord{{IdentityProviderID: 1, TenantID: 1, Status: "active", AllowTokenFederation: true}}, nil
		},
		func(context.Context, int64) ([]FederatedAudienceRecord, error) {
			return []FederatedAudienceRecord{{Audience: "https://api"}}, nil
		},
		func(context.Context, string, int64, func(string) bool) (*FederatedPrincipal, error) {
			return &FederatedPrincipal{UserID: 7, TenantID: 1}, nil
		},
		func(context.Context, int64, int64) (*authctx.AuthContext, error) { return &authctx.AuthContext{}, nil },
	)
}

// TST-007 case 14: the step-up challenge and back-channel logout JWTs are
// signed by the same key and carry our issuer, so MultiIssuerAuthMiddleware
// routes them to first-party validation. Neither is an access token: 401, and
// they never fall through to the federation path either.
func TestMultiIssuerAuthMiddleware_RejectsNonAccessFirstPartyTokens(t *testing.T) {
	initTestJWTKeys(t)
	const ours = "https://auth.example.com"

	challenge, err := jwt.GenerateStepUpChallengeToken(uuid.NewString(), time.Minute)
	require.NoError(t, err)
	logout, err := jwt.GenerateLogoutToken(ours, "client-1", uuid.NewString(), "sid-1")
	require.NoError(t, err)

	for name, tok := range map[string]string{"step-up challenge": challenge, "back-channel logout": logout} {
		t.Run(name, func(t *testing.T) {
			claims, _, err := jwt.ParseTokenUnverified(tok)
			require.NoError(t, err)
			require.Equal(t, ours, claims["iss"], "fixture must take the first-party branch")

			for _, scheme := range []string{"Bearer", "DPoP"} {
				federated, reached := false, false
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Authorization", scheme+" "+tok)
				rr := httptest.NewRecorder()
				multiIssuerSpy(&federated)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(rr, req)
				assert.Equal(t, http.StatusUnauthorized, rr.Code, scheme)
				assert.False(t, reached, "%s: handler must not run", scheme)
				assert.False(t, federated, "%s: a first-party token must not reach the federation lookup", scheme)
			}
		})
	}
}

// TST-007 case 16: ParseTokenUnverified only routes. A first-party access
// token whose payload is tampered (claims re-encoded, signature kept) still
// names our issuer, is sent to full validation and refused; the unverified
// claims never reach the handler.
func TestMultiIssuerAuthMiddleware_UnverifiedPeekNeverGrants(t *testing.T) {
	initTestJWTKeys(t)
	good := makeTokenWithClaims(t, jwtlib.MapClaims{
		"sub": uuid.NewString(), "iss": "https://auth.example.com", "aud": "https://api",
		"exp": jwtlib.NewNumericDate(time.Now().Add(time.Hour)), "iat": jwtlib.NewNumericDate(time.Now()),
		"jti": uuid.NewString(), "client_id": "console", "token_type": jwt.TokenTypeAccess,
	})
	parts := strings.Split(good, ".")
	require.Len(t, parts, 3)
	// Same issuer, elevated scope; the signature no longer matches.
	forged := makeTokenWithClaims(t, jwtlib.MapClaims{
		"sub": uuid.NewString(), "iss": "https://auth.example.com", "aud": "https://api",
		"exp": jwtlib.NewNumericDate(time.Now().Add(time.Hour)), "iat": jwtlib.NewNumericDate(time.Now()),
		"jti": uuid.NewString(), "client_id": "console", "token_type": jwt.TokenTypeAccess, "scope": "admin",
	})
	tampered := parts[0] + "." + strings.Split(forged, ".")[1] + "." + parts[2]

	peek, _, err := jwt.ParseTokenUnverified(tampered)
	require.NoError(t, err, "the peek parses a tampered token: that is why it must never authorize")
	require.Equal(t, "admin", peek["scope"])

	cases := map[string]struct {
		token  string
		status int
	}{
		"untampered is accepted (baseline)": {good, http.StatusOK},
		"tampered payload is refused":       {tampered, http.StatusUnauthorized},
		"signature stripped is refused":     {parts[0] + "." + parts[1] + ".", http.StatusUnauthorized},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			federated := false
			var got *JWTClaims
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rr := httptest.NewRecorder()
			multiIssuerSpy(&federated)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = JWTClaimsFromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			})).ServeHTTP(rr, req)
			assert.Equal(t, tc.status, rr.Code)
			assert.False(t, federated)
			if tc.status != http.StatusOK {
				assert.Nil(t, got, "no claims may reach the handler")
			}
		})
	}
}
