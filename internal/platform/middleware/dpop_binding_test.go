package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boundClaims() map[string]any {
	return map[string]any{"sub": "user-1", "cnf": map[string]any{"jkt": "thumb-abc"}}
}

// through is r as mw hands it on: with the binding DPoPBindingMiddleware adds.
func through(mw func(http.Handler) http.Handler, r *http.Request) *http.Request {
	var seen *http.Request
	mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r })).ServeHTTP(httptest.NewRecorder(), r)
	return seen
}

func TestTokenConfirmationThumbprint(t *testing.T) {
	assert.Equal(t, "thumb-abc", tokenConfirmationThumbprint(boundClaims()))
	assert.Empty(t, tokenConfirmationThumbprint(map[string]any{"sub": "user-1"}))
	// A malformed cnf must read as "unbound-looking" only in the sense that there is
	// no thumbprint to compare; the token then follows plain bearer rules.
	assert.Empty(t, tokenConfirmationThumbprint(map[string]any{"cnf": "not-an-object"}))
	assert.Empty(t, tokenConfirmationThumbprint(map[string]any{"cnf": map[string]any{"jkt": "  "}}))
}

// The headline gap: a token bound to a key was accepted as a plain Bearer token, so
// stealing it was enough and the binding protected nothing (RFC 9449 §7.1).
func TestEnforceDPoPBinding_RejectsBoundTokenPresentedAsBearer(t *testing.T) {
	called := false
	bound := DPoPBindingMiddleware(func(context.Context, string, string, string, string, string) error {
		called = true
		return nil
	}, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	r.Header.Set("DPoP", "a-proof")

	err := bindErr(enforceDPoPBinding(through(bound, r), "bearer", "token", boundClaims()))
	require.Error(t, err)
	assert.ErrorIs(t, err, errDPoPRequired)
	assert.False(t, called, "the proof must not even be consulted under the wrong scheme")
}

// A cookie carries no scheme, so a bound token must not be usable from one either.
func TestEnforceDPoPBinding_RejectsBoundTokenFromCookie(t *testing.T) {
	bound := DPoPBindingMiddleware(func(context.Context, string, string, string, string, string) error {
		return nil
	}, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	r.Header.Set("DPoP", "a-proof")

	require.ErrorIs(t, bindErr(enforceDPoPBinding(through(bound, r), "cookie", "token", boundClaims())), errDPoPRequired)
}

func TestEnforceDPoPBinding_RejectsBoundTokenWithNoProof(t *testing.T) {
	bound := DPoPBindingMiddleware(func(context.Context, string, string, string, string, string) error {
		return nil
	}, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	require.ErrorIs(t, bindErr(enforceDPoPBinding(through(bound, r), "dpop", "token", boundClaims())), errDPoPRequired)

	r.Header.Set("DPoP", "   ")
	require.ErrorIs(t, bindErr(enforceDPoPBinding(through(bound, r), "dpop", "token", boundClaims())), errDPoPRequired)
}

// With no validator wired there is no way to check the binding. Accepting the token
// anyway would silently downgrade it to a bearer token.
func TestEnforceDPoPBinding_FailsClosedWithoutAValidator(t *testing.T) {

	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	r.Header.Set("DPoP", "a-proof")

	require.ErrorIs(t, bindErr(enforceDPoPBinding(r, "dpop", "token", boundClaims())), errDPoPRequired)
}

func TestEnforceDPoPBinding_PassesTheRequestDetailsToTheValidator(t *testing.T) {
	var gotProof, gotMethod, gotURL, gotToken, gotJKT string
	bound := DPoPBindingMiddleware(
		func(_ context.Context, proof, method, requestURL, accessToken, cnfJKT string) error {
			gotProof, gotMethod, gotURL, gotToken, gotJKT = proof, method, requestURL, accessToken, cnfJKT
			return nil
		},
		// htu is bound to the PUBLIC URL, not whatever internal URL the request
		// arrived on, or every proof would fail behind a proxy.
		func(r *http.Request) string { return "https://auth.example.com" + r.URL.Path },
	)

	r := httptest.NewRequest(http.MethodPost, "/api/v1/users?page=2", nil)
	r.Header.Set("DPoP", "a-proof")

	require.NoError(t, bindErr(enforceDPoPBinding(through(bound, r), "DPoP", "the-token", boundClaims())))
	assert.Equal(t, "a-proof", gotProof)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "https://auth.example.com/api/v1/users", gotURL)
	assert.Equal(t, "the-token", gotToken)
	assert.Equal(t, "thumb-abc", gotJKT)
}

// A mismatched key is the theft case: the thief has the token but not the key.
func TestEnforceDPoPBinding_PropagatesAValidationFailure(t *testing.T) {
	bound := DPoPBindingMiddleware(func(context.Context, string, string, string, string, string) error {
		return errors.New("DPoP proof key thumbprint does not match token binding")
	}, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	r.Header.Set("DPoP", "a-proof")

	err := bindErr(enforceDPoPBinding(through(bound, r), "dpop", "token", boundClaims()))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match token binding")
}

// An unconstrained token keeps plain bearer semantics — this must not become a
// blanket DPoP requirement for every caller.
func TestEnforceDPoPBinding_UnboundTokenIsUnaffected(t *testing.T) {
	bound := DPoPBindingMiddleware(func(context.Context, string, string, string, string, string) error {
		return errors.New("must not be called")
	}, nil)

	unbound := map[string]any{"sub": "user-1"}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)

	assert.NoError(t, bindErr(enforceDPoPBinding(through(bound, r), "bearer", "token", unbound)))
	assert.NoError(t, bindErr(enforceDPoPBinding(through(bound, r), "cookie", "token", unbound)))
}

func bindErr(_ *http.Request, err error) error { return err }

// Several layers check the token on one public request (MultiIssuer, then
// JWTAuthMiddleware). The proof is single-use, so the second layer must not
// re-submit it to the validator (which would see a replay), while the same
// proof sent on a NEW request must still be refused as a replay.
func TestEnforceDPoPBinding_OneVerificationPerRequestAndReplayStillRefused(t *testing.T) {
	seen := map[string]bool{}
	calls := 0
	bound := DPoPBindingMiddleware(func(_ context.Context, proof, _, _, _, _ string) error {
		calls++
		if seen[proof] {
			return errors.New("DPoP proof JTI has already been used")
		}
		seen[proof] = true
		return nil
	}, nil)

	newReq := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/userinfo", nil)
		r.Header.Set("DPoP", "proof-1")
		return through(bound, r)
	}

	r, err := enforceDPoPBinding(newReq(), "dpop", "tok", boundClaims())
	require.NoError(t, err)
	_, err = enforceDPoPBinding(r, "dpop", "tok", boundClaims())
	require.NoError(t, err, "a later layer on the same request accepts the proof already verified")
	assert.Equal(t, 1, calls, "the proof is verified and consumed exactly once per request")

	_, err = enforceDPoPBinding(r, "dpop", "other-tok", boundClaims())
	require.Error(t, err, "the marker covers only the token it was verified with")

	_, err = enforceDPoPBinding(newReq(), "dpop", "tok", boundClaims())
	require.Error(t, err, "a replayed proof on a new request is refused")
}

// The public router runs MultiIssuerAuthMiddleware and then JWTAuthMiddleware
// on one request; with a single-use proof both must accept it.
func TestMultiIssuerThenJWTAuth_AcceptsOneDPoPProof(t *testing.T) {
	initTestJWTKeys(t)
	seen := map[string]bool{}
	binding := DPoPBindingMiddleware(func(_ context.Context, proof, _, _, _, _ string) error {
		if seen[proof] {
			return errors.New("DPoP proof JTI has already been used")
		}
		seen[proof] = true
		return nil
	}, nil)
	bound, err := jwt.GenerateAccessTokenWithOptions("user-1", "openid", "https://auth.example.com",
		"my-client", "my-client", "provider-1", &jwt.AccessTokenOptions{DPoPThumbprint: "thumb-abc"})
	require.NoError(t, err)
	h := binding(MultiIssuerAuthMiddleware(nil, nil, nil, nil)(JWTAuthMiddleware(okHandler())))

	call := func() int {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/userinfo", nil)
		r.Header.Set("Authorization", "DPoP "+bound)
		r.Header.Set("DPoP", "proof-1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	assert.Equal(t, http.StatusOK, call())
	assert.Equal(t, http.StatusUnauthorized, call(), "a replayed proof is refused")
}

// Guards against the failure mode this fix actually had: the binding was enforced on
// ONE of five token-validation paths, so four others still accepted a bound token as
// a plain bearer token. Any new path that validates an access token must either
// enforce the binding or explicitly refuse sender-constrained tokens.
func TestEveryTokenEntryPointEnforcesTheBinding(t *testing.T) {
	paths := map[string]string{
		"jwt_middleware.go":                 "../middleware/jwt_middleware.go",
		"optional_auth_middleware.go":       "../middleware/optional_auth_middleware.go",
		"management_client_middleware.go":   "../middleware/management_client_middleware.go",
		"multi_issuer_middleware.go":        "../middleware/multi_issuer_middleware.go",
		"../../server/grpc_interceptors.go": "../../server/grpc_interceptors.go",
	}

	for name, path := range paths {
		body, err := os.ReadFile(path)
		require.NoError(t, err, name)
		source := string(body)

		if !strings.Contains(source, "ValidateTokenWithContext") {
			continue // not a token entry point (any more)
		}
		assert.True(t,
			strings.Contains(source, "enforceDPoPBinding") ||
				strings.Contains(source, "IsSenderConstrainedToken"),
			"%s validates access tokens but never checks the DPoP binding: a bound token "+
				"would be accepted as a plain bearer token here", name)
	}
}
