package iam

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

func TestAuthorizationHandler_PolicyBundle_ServiceTokenRequired(t *testing.T) {
	h := NewAuthorizationHandler(&mockAuthorizationService{})
	w := httptest.NewRecorder()
	h.PolicyBundle(w, httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestAuthorizationHandler_PolicyBundle_UserTokenRejected(t *testing.T) {
	h := NewAuthorizationHandler(&mockAuthorizationService{})
	r := middleware.WithJWTClaims(httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil), &middleware.JWTClaims{Sub: "user", SubjectType: "user"})
	w := httptest.NewRecorder()
	h.PolicyBundle(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestAuthorizationHandler_PolicyBundle_ServiceError(t *testing.T) {
	h := NewAuthorizationHandler(&mockAuthorizationService{
		policyBundleFn: func(ServiceIdentity) (*PolicyBundle, string, error) {
			return nil, "", assert.AnError
		},
	})
	r := middleware.WithJWTClaims(httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil), &middleware.JWTClaims{Service: "serviceA"})
	w := httptest.NewRecorder()
	h.PolicyBundle(w, r)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestAuthorizationHandler_PolicyBundle_SuccessAndNotModified(t *testing.T) {
	h := NewAuthorizationHandler(&mockAuthorizationService{
		policyBundleFn: func(identity ServiceIdentity) (*PolicyBundle, string, error) {
			if identity.ServiceName != "serviceA" {
				t.Fatalf("identity = %+v", identity)
			}
			return &PolicyBundle{Service: "serviceA", Version: "v1"}, `"v1"`, nil
		},
	})

	r := middleware.WithJWTClaims(httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil), &middleware.JWTClaims{Service: "serviceA", ClientID: "clientA"})
	w := httptest.NewRecorder()
	h.PolicyBundle(w, r)
	if w.Code != http.StatusOK || w.Header().Get("ETag") != `"v1"` || w.Header().Get("Cache-Control") != "max-age=30" {
		t.Fatalf("status=%d etag=%q cache=%q", w.Code, w.Header().Get("ETag"), w.Header().Get("Cache-Control"))
	}

	r = middleware.WithJWTClaims(httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil), &middleware.JWTClaims{SubjectType: "service", Sub: "client-x", Service: "serviceA"})
	r.Header.Set("If-None-Match", `"v1"`)
	w = httptest.NewRecorder()
	h.PolicyBundle(w, r)
	if w.Code != http.StatusNotModified || strings.TrimSpace(w.Body.String()) != "" {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

// The caller supplies only the QUESTION (action + resource). Principal and tenant
// come from the signed token. This route runs JWTAuthMiddleware WITHOUT
// UserContextMiddleware, so the old conditional override never fired and both
// fields were mass-assignable from the request body — any valid token could probe
// allow/deny for any principal in any tenant.
func TestAuthorizationHandler_Authorize(t *testing.T) {
	authorizeReq := func(body string, claims *middleware.JWTClaims) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(body))
		if claims == nil {
			return r
		}
		return middleware.WithJWTClaims(r, claims)
	}

	t.Run("uses the token's principal and tenant", func(t *testing.T) {
		var got AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(req AuthzRequest) Decision {
				got = req
				return Decision{Allowed: true, Reason: "matched allow"}
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(
			`{"action":"serviceB:invoke","resource":"serviceB:grpc"}`,
			&middleware.JWTClaims{Service: "serviceA", TenantID: 7},
		))

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		if got.Principal != "serviceA" || got.TenantID != 7 {
			t.Fatalf("principal/tenant not taken from the token: %+v", got)
		}
		if got.Action != "serviceB:invoke" || got.Resource != "serviceB:grpc" {
			t.Fatalf("action/resource must come from the body: %+v", got)
		}
	})

	// IAM-009: a body naming another tenant is refused, never answered.
	t.Run("refuses a tenant in the body that is not the caller's", func(t *testing.T) {
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(AuthzRequest) Decision {
				t.Fatal("a cross-tenant question must not be evaluated")
				return Decision{}
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"tenant_id":99,"action":"a","resource":"r"}`, &middleware.JWTClaims{Service: "serviceA", TenantID: 7}))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", w.Code)
		}
	})

	// IAM-008: asking about another principal is itself a PDP decision on the
	// caller (policy:decision:query on the principal's MRN). Without that grant
	// the question is refused, never silently answered about the caller.
	t.Run("another principal needs policy:decision:query", func(t *testing.T) {
		var asked []AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(req AuthzRequest) Decision {
				asked = append(asked, req)
				return Decision{Allowed: false, Reason: "implicit deny"}
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"principal":"victim-service","action":"a","resource":"r"}`, &middleware.JWTClaims{Service: "serviceA", TenantID: 7, ProviderID: "acme"}))
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d", w.Code)
		}
		if len(asked) != 1 || asked[0].Principal != "serviceA" || asked[0].Action != permDecisionQuery || asked[0].Resource != "mrn:auth:acme::service/victim-service" {
			t.Fatalf("the query must be authorized on the caller: %+v", asked)
		}
	})

	t.Run("an authorized query is answered about the named principal", func(t *testing.T) {
		var got AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(req AuthzRequest) Decision {
				if req.Action == permDecisionQuery {
					return Decision{Allowed: true}
				}
				got = req
				return Decision{Allowed: false, Reason: "explicit deny"}
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"principal":"billing","action":"storage:DeleteObject","resource":"mrn:storage:acme::bucket/x"}`, &middleware.JWTClaims{Service: "storage", TenantID: 7, ProviderID: "acme"}))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		if got.Principal != "billing" || got.TenantID != 7 || got.Action != "storage:DeleteObject" {
			t.Fatalf("decision not evaluated for the named principal in the caller's tenant: %+v", got)
		}
	})

	t.Run("accepts the caller's own principal and tenant in the body", func(t *testing.T) {
		var got AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(req AuthzRequest) Decision { got = req; return Decision{Allowed: true} },
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"principal":"serviceA","tenant_id":7,"action":"a","resource":"r"}`,
			&middleware.JWTClaims{Service: "serviceA", TenantID: 7}))
		if w.Code != http.StatusOK || got.Principal != "serviceA" || got.TenantID != 7 {
			t.Fatalf("status = %d got = %+v", w.Code, got)
		}
	})

	t.Run("refuses a token with no principal or no tenant", func(t *testing.T) {
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(AuthzRequest) Decision {
				t.Fatal("must not evaluate a decision for an unbound token")
				return Decision{}
			},
		})

		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"action":"a","resource":"r"}`, nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("no claims status = %d", w.Code)
		}

		w = httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"action":"a","resource":"r"}`,
			&middleware.JWTClaims{TenantID: 7}))
		if w.Code != http.StatusForbidden {
			t.Fatalf("no principal status = %d", w.Code)
		}

		// A tenant-less decision would be evaluated against whichever tenant's
		// policies were found first.
		w = httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{"action":"a","resource":"r"}`,
			&middleware.JWTClaims{Service: "serviceA"}))
		if w.Code != http.StatusForbidden {
			t.Fatalf("no tenant status = %d", w.Code)
		}
	})

	t.Run("rejects a malformed body", func(t *testing.T) {
		h := NewAuthorizationHandler(&mockAuthorizationService{})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(`{bad`, &middleware.JWTClaims{Service: "serviceA", TenantID: 7}))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("bad json status = %d", w.Code)
		}
	})

	// A resource claiming the MRN scheme that cannot be parsed is a malformed
	// question: it is refused as a validation error and must never fall through
	// to legacy flat-string matching (which could glob-match it).
	t.Run("refuses a malformed MRN resource without evaluating", func(t *testing.T) {
		h := NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(AuthzRequest) Decision {
				t.Fatal("a malformed MRN resource must not reach the evaluator")
				return Decision{}
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, authorizeReq(
			`{"action":"storage:read","resource":"mrn:storage:acme"}`,
			&middleware.JWTClaims{Service: "serviceA", TenantID: 7},
		))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("malformed MRN status = %d body=%s", w.Code, w.Body.String())
		}

		// A WELL-FORMED MRN resource still flows through to the evaluator.
		evaluated := false
		h = NewAuthorizationHandler(&mockAuthorizationService{
			authorizeFn: func(req AuthzRequest) Decision {
				evaluated = true
				return Decision{Allowed: false, Reason: "no matching allow"}
			},
		})
		w = httptest.NewRecorder()
		h.Authorize(w, authorizeReq(
			`{"action":"storage:read","resource":"mrn:storage:acme:billing:bucket/x"}`,
			&middleware.JWTClaims{Service: "serviceA", TenantID: 7},
		))
		if w.Code != http.StatusOK || !evaluated {
			t.Fatalf("valid MRN status = %d evaluated = %v", w.Code, evaluated)
		}
	})
}

// IAM-021: `sub` on a service token is the client identifier; treating it as a
// service name let an admin who named a service after a client hand that
// client's workload the service's policies.
func TestAuthorizationPrincipal_NoSubFallback(t *testing.T) {
	if got := authorizationPrincipal(&middleware.JWTClaims{SubjectType: "service", Sub: "client-x"}); got != "" {
		t.Fatalf("authorizationPrincipal() = %q, want no principal", got)
	}
}

// requireSelfAudience admits only a token minted for the caller itself
// (aud == client_id); a token minted for another API is that API's credential.
func TestRequireSelfAudience(t *testing.T) {
	for _, tc := range []struct {
		name   string
		claims *middleware.JWTClaims
	}{
		{"no claims", nil},
		{"empty audience", &middleware.JWTClaims{ClientID: "client-a"}},
		{"audience of another API", &middleware.JWTClaims{ClientID: "client-a", Audience: "https://storage.example"}},
	} {
		t.Run(tc.name+" returns 401 and never reaches the handler", func(t *testing.T) {
			reached := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
			r := httptest.NewRequest(http.MethodPost, "/authorize", nil)
			if tc.claims != nil {
				r = middleware.WithJWTClaims(r, tc.claims)
			}
			w := httptest.NewRecorder()
			requireSelfAudience(next).ServeHTTP(w, r)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Contains(t, w.Body.String(), "This token was issued for another audience")
			assert.False(t, reached)
		})
	}

	t.Run("self audience reaches the handler with the same request", func(t *testing.T) {
		var got *http.Request
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r
			w.WriteHeader(http.StatusNoContent)
		})
		r := middleware.WithJWTClaims(httptest.NewRequest(http.MethodPost, "/authorize", nil),
			&middleware.JWTClaims{ClientID: "client-a", Audience: "client-a"})
		w := httptest.NewRecorder()
		requireSelfAudience(next).ServeHTTP(w, r)
		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.Same(t, r, got)
	})
}
