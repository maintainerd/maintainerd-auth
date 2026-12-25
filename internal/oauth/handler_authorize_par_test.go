package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubPARService struct {
	consumed  string
	consumeFn func(context.Context, string) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError)
}

func (s *stubPARService) Push(context.Context, OAuthPARRequestDTO, OAuthClientCredentials) (*OAuthPARResponseDTO, *apperror.OAuthError) {
	return nil, nil
}

func (s *stubPARService) ConsumeRequestURI(ctx context.Context, requestURI string) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError) {
	s.consumed = requestURI
	if s.consumeFn != nil {
		return s.consumeFn(ctx, requestURI)
	}
	return &OAuthAuthorizeRequestDTO{
		ResponseType: "code",
		ClientID:     "my-client",
		RedirectURI:  "https://app.example.com/cb",
		Scope:        "openid",
		State:        "pushed-state",
	}, nil
}

// POST /oauth/par minted a request_uri and RFC 8414 metadata advertised the
// endpoint, but /oauth/authorize never read the parameter and
// ConsumeRequestURI had no caller anywhere — PAR was a dead end.
func TestOAuthAuthorizeHandler_RequestURI(t *testing.T) {
	t.Run("the pushed request is consumed and replaces the query string", func(t *testing.T) {
		par := &stubPARService{}
		authorizeSvc := &mockOAuthAuthorizeService{
			prepareAuthorizeFn: func(_ context.Context, req OAuthAuthorizeRequestDTO) *apperror.OAuthError {
				// The pushed copy wins: nothing the caller put in the query string
				// survives, or an attacker holding the request_uri could append
				// parameters the client never pushed.
				assert.Equal(t, "pushed-state", req.State)
				assert.Equal(t, "https://app.example.com/cb", req.RedirectURI)
				return nil
			},
		}
		h := NewOAuthAuthorizeHandler(authorizeSvc)
		h.AttachPARService(par)

		r := httptest.NewRequest(http.MethodGet,
			"/oauth/authorize?client_id=my-client&request_uri=urn:ietf:params:oauth:request-uri:abc&state=attacker-state", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		assert.Equal(t, "urn:ietf:params:oauth:request-uri:abc", par.consumed)
	})

	// The browser URL holds only client_id and request_uri, so the hosted login
	// learns a pushed ui_locales from the login_required answer (UIX-117).
	t.Run("login_required carries the pushed ui_locales with the request_id", func(t *testing.T) {
		par := &stubPARService{consumeFn: func(context.Context, string) (*OAuthAuthorizeRequestDTO, *apperror.OAuthError) {
			return &OAuthAuthorizeRequestDTO{
				ResponseType: "code", ClientID: "my-client", RedirectURI: "https://app.example.com/cb",
				Scope: "openid", State: "s", UILocales: "fr-CA fr",
			}, nil
		}}
		authorizeSvc := &mockOAuthAuthorizeService{
			prepareAuthSignupFn: func(context.Context, OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
				return "req-123", "binding", nil
			},
		}
		h := NewOAuthAuthorizeHandler(authorizeSvc)
		h.AttachPARService(par)

		r := httptest.NewRequest(http.MethodGet,
			"/oauth/authorize?client_id=my-client&request_uri=urn:ietf:params:oauth:request-uri:abc", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		var body map[string]string
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "login_required", body["error"])
		assert.Equal(t, "req-123", body["request_id"])
		assert.Equal(t, "fr-CA fr", body["ui_locales"])
	})

	t.Run("login_required omits ui_locales the request did not send", func(t *testing.T) {
		authorizeSvc := &mockOAuthAuthorizeService{
			prepareAuthSignupFn: func(context.Context, OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
				return "req-123", "binding", nil
			},
		}
		h := NewOAuthAuthorizeHandler(authorizeSvc)
		h.AttachPARService(&stubPARService{})

		r := httptest.NewRequest(http.MethodGet,
			"/oauth/authorize?client_id=my-client&request_uri=urn:ietf:params:oauth:request-uri:abc", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		assert.NotContains(t, w.Body.String(), "ui_locales")
	})

	t.Run("a client_id that disagrees with the pushed request is refused", func(t *testing.T) {
		h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{})
		h.AttachPARService(&stubPARService{})

		r := httptest.NewRequest(http.MethodGet,
			"/oauth/authorize?client_id=other-client&request_uri=urn:ietf:params:oauth:request-uri:abc", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	// Fails CLOSED: honouring the query parameters while dropping the pushed
	// request would authorize something the client never pushed.
	t.Run("request_uri with no PAR service is refused, not ignored", func(t *testing.T) {
		h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{})

		r := httptest.NewRequest(http.MethodGet,
			"/oauth/authorize?response_type=code&client_id=my-client&redirect_uri=https://app.example.com/cb&state=s&request_uri=urn:ietf:params:oauth:request-uri:abc", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// OIDC Core §6: silently ignoring a signed request object means honouring the
// unsigned query parameters the RP intended it to override.
func TestOAuthAuthorizeRequestDTO_RejectsJAR(t *testing.T) {
	req := OAuthAuthorizeRequestDTO{
		ResponseType: "code",
		ClientID:     "my-client",
		RedirectURI:  "https://app.example.com/cb",
		Request:      "eyJhbGciOiJSUzI1NiJ9.e30.sig",
	}
	err := req.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "request_not_supported")
}

// OIDC Core 3.1.2.6 (OpenID conformance oidcc-unsigned-request-object-
// supported-correctly-or-rejected-as-unsupported): an unsupported request
// object is refused with request_not_supported at the client's redirect_uri,
// after the client and redirect_uri are validated.
func TestOAuthAuthorizeHandler_RequestObjectReturnsRequestNotSupportedToClient(t *testing.T) {
	prepared := false
	h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{
		prepareAuthorizeFn: func(_ context.Context, req OAuthAuthorizeRequestDTO) *apperror.OAuthError {
			prepared = true
			assert.Equal(t, "https://app.example.com/cb", req.RedirectURI)
			return nil
		},
	})
	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&request=eyJhbGciOiJub25lIn0.e30.", nil)
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	require.True(t, prepared, "client and redirect_uri are checked before redirecting")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data OAuthAuthorizeResponseDTO `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Contains(t, body.Data.RedirectURI, "https://app.example.com/cb?")
	assert.Contains(t, body.Data.RedirectURI, "error=request_not_supported")
	assert.Contains(t, body.Data.RedirectURI, "state=abc")

	t.Run("a request object on a malformed request is a plain validation error", func(t *testing.T) {
		h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{})
		w := httptest.NewRecorder()
		h.Authorize(w, httptest.NewRequest(http.MethodGet, "/oauth/authorize?response_type=code&request=x.y.", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "client_id is required")
	})

	t.Run("an unregistered redirect_uri is never redirected to", func(t *testing.T) {
		h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{
			prepareAuthorizeFn: func(context.Context, OAuthAuthorizeRequestDTO) *apperror.OAuthError {
				return apperror.NewOAuthInvalidRequest("redirect_uri is not registered")
			},
		})
		w := httptest.NewRecorder()
		h.Authorize(w, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&request=x.y.", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.NotContains(t, w.Body.String(), "request_not_supported")
	})
}

func TestOAuthAuthorizeRequestDTO_OIDCParameters(t *testing.T) {
	base := func() OAuthAuthorizeRequestDTO {
		return OAuthAuthorizeRequestDTO{
			ResponseType: "code",
			ClientID:     "my-client",
			RedirectURI:  "https://app.example.com/cb",
		}
	}

	t.Run("max_age is parsed, not merely length-checked", func(t *testing.T) {
		req := base()
		req.MaxAge = "300"
		require.NoError(t, req.Validate())
		assert.True(t, req.MaxAgeSet)
		assert.Equal(t, int64(300), req.MaxAgeSeconds)
	})

	t.Run("max_age=0 is distinguishable from absent", func(t *testing.T) {
		req := base()
		req.MaxAge = "0"
		require.NoError(t, req.Validate())
		assert.True(t, req.MaxAgeSet)
		assert.Equal(t, int64(0), req.MaxAgeSeconds)

		absent := base()
		require.NoError(t, absent.Validate())
		assert.False(t, absent.MaxAgeSet)
	})

	// An unparseable max_age must not silently become "no limit".
	t.Run("a non-numeric or negative max_age is rejected", func(t *testing.T) {
		for _, bad := range []string{"soon", "-1"} {
			req := base()
			req.MaxAge = bad
			require.Error(t, req.Validate(), bad)
		}
	})

	t.Run("only response_mode=query is accepted", func(t *testing.T) {
		req := base()
		req.ResponseMode = "query"
		require.NoError(t, req.Validate())

		req = base()
		req.ResponseMode = "fragment"
		require.Error(t, req.Validate())
	})

	t.Run("acr_values, login_hint and ui_locales are accepted", func(t *testing.T) {
		req := base()
		req.ACRValues = "2"
		req.LoginHint = "a@b.com"
		req.UILocales = "en-GB en"
		require.NoError(t, req.Validate())
		assert.Equal(t, "2", req.ACRValues)
	})
}

// The OIDC discovery document omitted end_session_endpoint entirely, so an RP
// doing conformant discovery could not find RP-initiated logout at all; and it
// advertised introspection on the public host, where the route 404s.
func TestOAuthDiscoveryHandler_OIDCDocumentCompleteness(t *testing.T) {
	h := NewOAuthDiscoveryHandler(nil)
	r := httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil)
	w := httptest.NewRecorder()
	h.Discovery(w, r)

	var doc map[string]any
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))

	for _, key := range []string{
		"end_session_endpoint",
		"pushed_authorization_request_endpoint",
		"device_authorization_endpoint",
		"backchannel_authentication_endpoint",
		"acr_values_supported",
		"claims_supported",
		"token_endpoint_auth_signing_alg_values_supported",
	} {
		assert.Contains(t, doc, key, key)
	}

	// TOK-007: introspection is mounted on the public plane, so it is advertised.
	assert.Contains(t, doc["introspection_endpoint"], "/api/v1/oauth/introspect")
	assert.Equal(t, false, doc["request_parameter_supported"])
	assert.Equal(t, false, doc["request_uri_parameter_supported"]) // RP-hosted request objects; PAR is advertised by its endpoint (OAU-030)
	assert.Equal(t, true, doc["authorization_response_iss_parameter_supported"], "RFC 9207 §3")
	assert.Subset(t, doc["token_endpoint_auth_signing_alg_values_supported"], []any{"PS256", "ES256"})
}

func TestOAuthDiscoveryHandler_AuthorizationServerMetadata_AdvertisesIntrospection(t *testing.T) {
	h := NewOAuthDiscoveryHandler(nil)
	r := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil)
	w := httptest.NewRecorder()
	h.AuthorizationServerMetadata(w, r)

	var doc map[string]any
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))

	assert.Contains(t, doc["introspection_endpoint"], "/api/v1/oauth/introspect")
	assert.Contains(t, doc, "token_endpoint_auth_signing_alg_values_supported")
}
