package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ECO-002 / TOK-016: one issuer and one discovery document serve every tenant,
// so an RP lands on the system identity host. A client of another tenant must be
// sent on to its own tenant's login host, never issued a code across tenants.

func TestWrongTenantHost_PointsAtClientTenantLoginHost(t *testing.T) {
	orig := config.AppFrontendIdentityHostname
	config.AppFrontendIdentityHostname = "https://identity.example.com"
	t.Cleanup(func() { config.AppFrontendIdentityHostname = orig })

	const systemTenantID int64 = 1
	withAuthorizeTenantResolver(t, stubAuthorizeTenantResolver{
		systemFn: func(context.Context) (int64, error) { return systemTenantID, nil },
	})
	build := func(client *Client) OAuthAuthorizeService {
		db, _ := newMockDB(t)
		return newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	}
	acmeClient := func() *Client {
		c := activeClient()
		c.TenantID = 42
		c.Tenant = &Tenant{TenantID: 42, Name: "acme"}
		return c
	}
	const acmeLogin = "https://acme.identity.example.com/oauth/authorize"

	t.Run("PrepareAuthorize on the system host names the acme login page", func(t *testing.T) {
		oerr := build(acmeClient()).PrepareAuthorize(ctxWithRequestTenantSystem(), validAuthorizeRequest())
		require.NotNil(t, oerr)
		assert.Equal(t, clientNotForThisHost, oerr.Description)
		assert.Equal(t, acmeLogin, oerr.URI)
	})

	t.Run("Authorize with a system session still refuses, and names the acme login page", func(t *testing.T) {
		result, oerr := build(acmeClient()).Authorize(ctxWithRequestTenantSystem(), validAuthorizeRequest(), 1, systemTenantID)
		require.Nil(t, result)
		require.NotNil(t, oerr)
		assert.Equal(t, clientNotForThisHost, oerr.Description)
		assert.Equal(t, acmeLogin, oerr.URI)
	})

	t.Run("an unregistered redirect_uri gets no login page", func(t *testing.T) {
		req := validAuthorizeRequest()
		req.RedirectURI = "https://evil.example.net/cb"
		oerr := build(acmeClient()).PrepareAuthorize(ctxWithRequestTenantSystem(), req)
		require.NotNil(t, oerr)
		assert.Empty(t, oerr.URI)
	})
}

func TestOAuthAuthorizeHandler_WrongTenantHostRedirect(t *testing.T) {
	const acmeLogin = "https://acme.identity.example.com/oauth/authorize"
	svc := &mockOAuthAuthorizeService{
		prepareAuthorizeFn: func(context.Context, OAuthAuthorizeRequestDTO) *apperror.OAuthError {
			oerr := apperror.NewOAuthInvalidRequest(clientNotForThisHost)
			oerr.URI = acmeLogin
			return oerr
		},
	}
	h := NewOAuthAuthorizeHandler(svc)

	t.Run("interactive request is answered with the same request on the tenant host", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery(), nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		require.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Data OAuthAuthorizeResponseDTO `json:"data"`
		}
		require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
		assert.Equal(t, acmeLogin+"?"+validAuthorizeQuery(), body.Data.RedirectURI)
	})

	t.Run("prompt=none keeps the error", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&prompt=none", nil)
		w := httptest.NewRecorder()
		h.Authorize(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var body map[string]string
		require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
		assert.Equal(t, "invalid_request", body["error"])
		assert.Equal(t, acmeLogin, body["error_uri"])
	})
}
