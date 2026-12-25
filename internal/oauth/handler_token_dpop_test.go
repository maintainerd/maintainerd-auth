package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDPoPNonceStore satisfies dpop.NonceStore for the gate tests.
type fakeDPoPNonceStore struct {
	consumeOK bool
}

func (f *fakeDPoPNonceStore) SaveNonce(_ context.Context, _, _ int64, _ string, _ time.Time) error {
	return nil
}
func (f *fakeDPoPNonceStore) ConsumeNonce(_ context.Context, _ string) (bool, error) {
	return f.consumeOK, nil
}

// mockDPoPResolver satisfies oauth.DPoPRequirementResolver.
type mockDPoPResolver struct {
	requirement DPoPRequirement
	ok          bool
}

func (m *mockDPoPResolver) ResolveDPoPRequirement(_ context.Context, _ string) (DPoPRequirement, bool) {
	return m.requirement, m.ok
}

func dpopProofWithNonce(t *testing.T, nonce string) string {
	t.Helper()
	claims := jwtlib.MapClaims{"htm": "POST", "jti": "x"}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	tok := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, claims)
	s, err := tok.SignedString(jwtlib.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)
	return s
}

func newGateHandler(consumeOK bool, resolver *mockDPoPResolver) *OAuthTokenHandler {
	h := NewOAuthTokenHandler(&mockOAuthTokenService{}, nil)
	h.SetDPoPNonceGate(dpop.NewStoreNonceManager(&fakeDPoPNonceStore{consumeOK: consumeOK}), resolver)
	return h
}

func TestEnforceDPoPNonce_GateDisabled(t *testing.T) {
	// No gate configured → never handled.
	h := NewOAuthTokenHandler(&mockOAuthTokenService{}, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	assert.False(t, h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"}))
}

func TestEnforceDPoPNonce_ClientNotResolved(t *testing.T) {
	h := newGateHandler(true, &mockDPoPResolver{ok: false})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	assert.False(t, h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"}))
}

func TestEnforceDPoPNonce_NotRequired(t *testing.T) {
	h := newGateHandler(true, &mockDPoPResolver{ok: true, requirement: DPoPRequirement{Required: false}})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	assert.False(t, h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"}))
}

func TestEnforceDPoPNonce_RequiredNoNonce_Issues400(t *testing.T) {
	h := newGateHandler(true, &mockDPoPResolver{ok: true, requirement: DPoPRequirement{Required: true, TenantID: 1, InternalClientID: 2}})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil) // no DPoP header
	handled := h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"})
	assert.True(t, handled)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "invalid_dpop_proof")
	assert.NotEmpty(t, w.Header().Get("DPoP-Nonce"), "the nonce saves the retry a round trip")
}

func TestEnforceDPoPNonce_RequiredInvalidNonce_Issues400(t *testing.T) {
	// Store rejects the nonce (unknown/used/expired) → gate re-issues + 400.
	h := newGateHandler(false, &mockDPoPResolver{ok: true, requirement: DPoPRequirement{Required: true, TenantID: 1, InternalClientID: 2}})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	r.Header.Set("DPoP", dpopProofWithNonce(t, "stale-nonce"))
	handled := h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"})
	assert.True(t, handled)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestEnforceDPoPNonce_RequiredValidNonce_Proceeds(t *testing.T) {
	// Store accepts the nonce → gate passes (not handled), request proceeds.
	h := newGateHandler(true, &mockDPoPResolver{ok: true, requirement: DPoPRequirement{Required: true, TenantID: 1, InternalClientID: 2}})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	r.Header.Set("DPoP", dpopProofWithNonce(t, "good-nonce"))
	handled := h.enforceDPoPNonce(w, r, OAuthClientCredentials{ClientID: "c"})
	assert.False(t, handled)
}

// gateReading is a tenant-gate resolver whose client read found client "c".
type gateReading struct{ client middleware.GateClient }

func (g gateReading) ResolveTenantBySlug(context.Context, string) (middleware.GateTenant, bool, error) {
	return middleware.GateTenant{}, false, nil
}

func (g gateReading) ResolveTenantByClientID(context.Context, string) (middleware.GateTenant, bool, error) {
	return middleware.GateTenant{ID: 7, Status: shared.StatusActive, Client: g.client}, true, nil
}

// DAT-028: behind the tenant gates the requirement comes from their client read,
// and only for the client that read named.
func TestDPoPRequirement_ReusesTheGatesClientRead(t *testing.T) {
	fromLookup := DPoPRequirement{TenantID: 1, InternalClientID: 2}
	for name, tc := range map[string]struct {
		gate   middleware.GateClient
		want   DPoPRequirement
		wantOK bool
	}{
		"required":        {middleware.GateClient{Identifier: "c", ID: 9, Status: shared.StatusActive, DPoPRequired: true}, DPoPRequirement{Required: true, TenantID: 7, InternalClientID: 9}, true},
		"not required":    {middleware.GateClient{Identifier: "c", ID: 9, Status: shared.StatusActive}, DPoPRequirement{TenantID: 7, InternalClientID: 9}, true},
		"inactive client": {middleware.GateClient{Identifier: "c", ID: 9, Status: shared.StatusInactive}, DPoPRequirement{TenantID: 7, InternalClientID: 9}, false},
		"another client":  {middleware.GateClient{Identifier: "other", ID: 9, Status: shared.StatusActive, DPoPRequired: true}, fromLookup, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newGateHandler(true, &mockDPoPResolver{ok: true, requirement: fromLookup})
			r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
			r.SetBasicAuth("c", "secret")
			reached := false

			middleware.AuthEndpointTenantStatusMiddleware(gateReading{tc.gate})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				reached = true
				got, ok := h.dpopRequirement(r.Context(), "c")
				assert.Equal(t, tc.want, got)
				assert.Equal(t, tc.wantOK, ok)
			})).ServeHTTP(httptest.NewRecorder(), r)

			assert.True(t, reached)
		})
	}
}
