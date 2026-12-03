package middleware

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type stubTenantStatusResolver struct {
	statusBySlug   map[string]string
	statusByClient map[string]string
	console        map[string]bool
	err            error
}

func (s *stubTenantStatusResolver) ResolveTenantBySlug(_ context.Context, slug string) (GateTenant, bool, error) {
	if s.err != nil {
		return GateTenant{}, false, s.err
	}
	status, ok := s.statusBySlug[slug]
	return GateTenant{ID: 1, Status: status}, ok, nil
}

func (s *stubTenantStatusResolver) ResolveTenantByClientID(_ context.Context, clientID string) (GateTenant, bool, error) {
	if s.err != nil {
		return GateTenant{}, false, s.err
	}
	status, ok := s.statusByClient[clientID]
	return GateTenant{ID: 1, Status: status, Console: s.console[clientID]}, ok, nil
}

func runTenantStatus(resolver TenantGateResolver, host string) (*httptest.ResponseRecorder, bool) {
	nextCalled := false
	h := AuthEndpointTenantStatusMiddleware(resolver)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		nextCalled = true
	}))
	r := httptest.NewRequest(http.MethodPost, "/login", nil)
	r.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec, nextCalled
}

// Suspending a tenant in the console used to change nothing: no code path
// compared tenant status before authenticating, so login, registration and
// token issuance all kept working. These pin the enforcement down.
func TestAuthEndpointTenantStatus(t *testing.T) {
	withTenantBases(t) // identity=auth.example.com, console=console.auth.example.com

	t.Run("active tenant passes through", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": "active"}}
		rec, next := runTenantStatus(resolver, "acme.auth.example.com")
		assert.True(t, next)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("suspended tenant cannot authenticate", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": "suspended"}}
		rec, next := runTenantStatus(resolver, "acme.auth.example.com")
		assert.False(t, next)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("inactive tenant cannot authenticate", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": "inactive"}}
		_, next := runTenantStatus(resolver, "acme.auth.example.com")
		assert.False(t, next)
	})

	// MTN-003: a suspended or deactivated tenant admits no sign-in, its own
	// console included (Keycloak realm enabled=false). Root IT lifts it from the
	// root tenant's console. The maintenance gate keeps its console exemption.
	for _, status := range []string{"suspended", "inactive", "pending"} {
		t.Run("tenant console host is gated when "+status, func(t *testing.T) {
			resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": status}}
			rec, next := runTenantStatus(resolver, "acme.console.auth.example.com")
			assert.False(t, next)
			assert.Contains(t, rec.Body.String(), "tenant_unavailable")
		})
		t.Run("tenant console client is gated when "+status, func(t *testing.T) {
			resolver := &stubTenantStatusResolver{
				statusByClient: map[string]string{"acme-console": status},
				console:        map[string]bool{"acme-console": true},
			}
			h := AuthEndpointTenantStatusMiddleware(resolver)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("console client of a non-active tenant reached the handler")
			}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/login?client_id=acme-console", nil))
			assert.Equal(t, http.StatusForbidden, rec.Code)
		})
	}

	t.Run("active tenant console host passes", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": "active"}}
		_, next := runTenantStatus(resolver, "acme.console.auth.example.com")
		assert.True(t, next)
	})

	// RFC 7523: a private_key_jwt client may name itself only in the assertion,
	// and the token endpoint then authenticates it from sub. The gate used to
	// see no client at all on such a request.
	t.Run("client named only by a client assertion is gated", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusByClient: map[string]string{"acme-svc": "suspended"}}
		assertion := "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"acme-svc","iss":"acme-svc"}`)) + "."
		form := "grant_type=client_credentials&client_assertion_type=urn%3Aietf%3Aparams%3Aoauth%3Aclient-assertion-type%3Ajwt-bearer&client_assertion=" + assertion
		r := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		AuthEndpointTenantStatusMiddleware(resolver)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("suspended tenant's assertion-authenticated client reached the token endpoint")
		})).ServeHTTP(rec, r)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("unknown slug is not an auth decision", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{}}
		_, next := runTenantStatus(resolver, "nobody.auth.example.com")
		assert.True(t, next)
	})

	// "We could not read the tenant's status" must not silently mean "active".
	t.Run("resolver error fails closed", func(t *testing.T) {
		resolver := &stubTenantStatusResolver{err: errors.New("db down")}
		rec, next := runTenantStatus(resolver, "acme.auth.example.com")
		assert.False(t, next)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("unwired resolver is a no-op", func(t *testing.T) {
		_, next := runTenantStatus(nil, "acme.auth.example.com")
		assert.True(t, next)
	})
}

type stubStatusReader struct {
	status string
	ok     bool
	err    error
}

func (s stubStatusReader) TenantStatusByID(context.Context, int64) (string, bool, error) {
	return s.status, s.ok, s.err
}

// MTN-003: session-less credentials (client_credentials, exchanged tokens) are
// never session-checked, so a suspended tenant's service tokens kept working.
func TestTokenTenantStatusMiddleware(t *testing.T) {
	cases := []struct {
		name   string
		reader TenantStatusReader
		tenant int64
		want   int
	}{
		{"active tenant passes", stubStatusReader{status: "active", ok: true}, 7, http.StatusOK},
		{"suspended tenant refused", stubStatusReader{status: "suspended", ok: true}, 7, http.StatusForbidden},
		{"inactive tenant refused", stubStatusReader{status: "inactive", ok: true}, 7, http.StatusForbidden},
		{"deleted tenant refused", stubStatusReader{}, 7, http.StatusForbidden},
		{"lookup error fails closed", stubStatusReader{err: errors.New("db down")}, 7, http.StatusForbidden},
		{"unbound token left to other checks", stubStatusReader{status: "suspended", ok: true}, 0, http.StatusOK},
		{"unwired reader is a no-op", nil, 7, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := TokenTenantStatusMiddleware(tc.reader)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, WithJWTClaims(httptest.NewRequest(http.MethodPost, "/authorize", nil), &JWTClaims{TenantID: tc.tenant}))
			assert.Equal(t, tc.want, rec.Code)
		})
	}
}

// MTN-006: a pending tenant (no owner yet) is admitted only on the invite
// registration through which its first owner joins; every other credential
// endpoint and every other non-active state stays refused.
func TestAuthEndpointTenantStatus_PendingAdmitsOnlyTheOwnerInvite(t *testing.T) {
	withTenantBases(t)
	for _, tc := range []struct {
		status, path string
		next         bool
	}{
		{"pending", "/api/v1/register/invite", true},
		{"pending", "/api/v1/login", false},
		{"pending", "/api/v1/register", false},
		{"suspended", "/api/v1/register/invite", false},
		{"inactive", "/api/v1/register/invite", false},
	} {
		t.Run(tc.status+" "+tc.path, func(t *testing.T) {
			resolver := &stubTenantStatusResolver{statusBySlug: map[string]string{"acme": tc.status}}
			called := false
			h := AuthEndpointTenantStatusMiddleware(resolver, "/api/v1/register/invite")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			r := httptest.NewRequest(http.MethodPost, tc.path, nil)
			r.Host = "acme.auth.example.com"
			h.ServeHTTP(httptest.NewRecorder(), r)
			assert.Equal(t, tc.next, called)
		})
	}
}
