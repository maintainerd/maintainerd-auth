package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// OAU-001: consent, authorize/continue, device and CIBA approval act as the
// user in the hosted login UI. A token some client or API received for the user
// must not drive them.
func TestRequireHostedLoginSession(t *testing.T) {
	resolver := &stubFirstPartyResolver{firstParty: map[string]bool{"identity-app": true}}

	cases := []struct {
		name   string
		claims *JWTClaims
		want   int
	}{
		{"no claims (guard mounted without JWT middleware) fails closed", nil, http.StatusForbidden},
		{"hosted login session for an external app", &JWTClaims{ClientID: "ext-app", Audience: "ext-app"}, http.StatusOK},
		{"token the external app got from /oauth/token", &JWTClaims{ClientID: "ext-app", Audience: "ext-app", OAuthIssued: true}, http.StatusForbidden},
		{"token the first-party identity app got from /oauth/token", &JWTClaims{ClientID: "identity-app", Audience: "identity-app", OAuthIssued: true}, http.StatusOK},
		{"API-audience token", &JWTClaims{ClientID: "ext-app", Audience: "https://api.example.com"}, http.StatusForbidden},
		{"token with no client_id", &JWTClaims{}, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := RequireHostedLoginSession(resolver)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			r := httptest.NewRequest(http.MethodPost, "/oauth/consent", nil)
			if tc.claims != nil {
				r = WithJWTClaims(r, tc.claims)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}

	t.Run("an OAuth-issued token with no resolver fails closed", func(t *testing.T) {
		h := RequireHostedLoginSession(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		r := WithJWTClaims(httptest.NewRequest(http.MethodPost, "/oauth/consent", nil),
			&JWTClaims{ClientID: "identity-app", Audience: "identity-app", OAuthIssued: true})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", w.Code)
		}
	})
}

// buildJWTClaims must surface the marker the OAuth token endpoints stamp.
func TestBuildJWTClaims_OAuthIssued(t *testing.T) {
	if c := buildJWTClaims(t.Context(), map[string]any{OAuthIssuedClaim: true}); !c.OAuthIssued {
		t.Fatal("oauth_issued claim not mapped")
	}
	if c := buildJWTClaims(t.Context(), map[string]any{}); c.OAuthIssued {
		t.Fatal("absent claim must read as not OAuth-issued")
	}
}

// IAM-019: the RFC 8693 act.sub of a delegated token is surfaced as Actor.
func TestBuildJWTClaims_Actor(t *testing.T) {
	if c := buildJWTClaims(t.Context(), map[string]any{"act": map[string]any{"sub": "core-client"}}); c.Actor != "core-client" {
		t.Fatalf("act.sub not mapped: %q", c.Actor)
	}
	if c := buildJWTClaims(t.Context(), map[string]any{}); c.Actor != "" {
		t.Fatal("absent act must read as no actor")
	}
}
