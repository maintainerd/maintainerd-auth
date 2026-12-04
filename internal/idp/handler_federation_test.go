package idp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

type mockFederationService struct {
	startIdentityLinkFn          func(providerIdentifier, redirectURI string) (*StartIdentityLinkResult, error)
	completeIdentityLinkFn       func(userID int64, state, code, redirectURI string) (*IdentityDTO, error)
	exchangeExternalTokenFn      func(req FederationTokenRequestDTO) (*LoginResponseDTO, error)
	homeRealmDiscoveryByClientFn func(clientID string, email string) (*HRDResponseDTO, error)
	resolveBrokerProviderFn      func(idpIdentifier string) (*BrokerProviderInfo, error)
	resolveBrokerUserFn          func(idpID int64, code, verifier, nonce, redirectURI string, clientID int64) (*BrokerResolvedUser, error)
	getUserIdentitiesFn          func(userID int64) ([]IdentityDTO, error)
	linkIdentityFn               func(userID, tenantID int64, req LinkIdentityRequestDTO) (*IdentityDTO, error)
	unlinkIdentityFn             func(userID int64, identityUUID string) error
	adminUnlinkIdentityFn        func(tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error
	initiateSAMLLogoutFn         func(in SAMLLogoutInitiateInput) (*SAMLLogoutInitiateResult, error)
	oidcBackchannelLogoutFn      func(providerIdentifier, logoutToken string) error
	handleSAMLSingleLogoutFn     func(providerIdentifier string) (*SAMLSingleLogoutResult, error)
	initiateSAMLSSOFn            func(in SAMLInitiateInput) (*SAMLInitiateResult, error)
	handleSAMLResponseFn         func(relayState string) (*SAMLCallbackResult, error)
	exchangeSAMLCodeFn           func(in SAMLExchangeInput) (*LoginResponseDTO, error)
}

func (m *mockFederationService) ExchangeExternalToken(_ context.Context, req FederationTokenRequestDTO) (*LoginResponseDTO, error) {
	if m.exchangeExternalTokenFn != nil {
		return m.exchangeExternalTokenFn(req)
	}
	return &LoginResponseDTO{AccessToken: "at"}, nil
}
func (m *mockFederationService) ExchangeUpstreamToken(context.Context, UpstreamTokenExchangeInput) (*LoginResponseDTO, error) {
	return &LoginResponseDTO{AccessToken: "at"}, nil
}
func (m *mockFederationService) HomeRealmDiscoveryByClient(_ context.Context, clientID string, email string) (*HRDResponseDTO, error) {
	if m.homeRealmDiscoveryByClientFn != nil {
		return m.homeRealmDiscoveryByClientFn(clientID, email)
	}
	return &HRDResponseDTO{ProviderIdentifier: "idp-1"}, nil
}
func (m *mockFederationService) SetIdentityLinkStore(IdentityLinkRequestStore)  {}
func (m *mockFederationService) SetTokenAudienceResolver(TokenAudienceResolver) {}
func (m *mockFederationService) StartIdentityLink(_ context.Context, _, _, _ int64, providerIdentifier, redirectURI string) (*StartIdentityLinkResult, error) {
	if m.startIdentityLinkFn != nil {
		return m.startIdentityLinkFn(providerIdentifier, redirectURI)
	}
	return &StartIdentityLinkResult{AuthorizationURL: "https://provider.test/authorize", State: "st"}, nil
}
func (m *mockFederationService) CompleteIdentityLink(_ context.Context, userID int64, state, code, redirectURI string) (*IdentityDTO, error) {
	if m.completeIdentityLinkFn != nil {
		return m.completeIdentityLinkFn(userID, state, code, redirectURI)
	}
	return &IdentityDTO{Provider: "google"}, nil
}

func (m *mockFederationService) ResolveBrokerProvider(_ context.Context, idpIdentifier string) (*BrokerProviderInfo, error) {
	if m.resolveBrokerProviderFn != nil {
		return m.resolveBrokerProviderFn(idpIdentifier)
	}
	return &BrokerProviderInfo{AuthorizationEndpoint: "https://idp.example.com/authorize", ClientID: "upstream-client"}, nil
}
func (m *mockFederationService) BrokerSAMLRequestURL(_ context.Context, _, _ string) (string, error) {
	return "", nil
}
func (m *mockFederationService) ResolveBrokerUser(_ context.Context, idpID int64, code, verifier, nonce, redirectURI string, clientID int64, _ bool) (*BrokerResolvedUser, error) {
	if m.resolveBrokerUserFn != nil {
		return m.resolveBrokerUserFn(idpID, code, verifier, nonce, redirectURI, clientID)
	}
	return &BrokerResolvedUser{UserID: 1, IdentitySub: "sub-123"}, nil
}
func (m *mockFederationService) GetUserIdentities(_ context.Context, userID int64) ([]IdentityDTO, error) {
	if m.getUserIdentitiesFn != nil {
		return m.getUserIdentitiesFn(userID)
	}
	return nil, nil
}
func (m *mockFederationService) LinkIdentity(_ context.Context, userID, tenantID int64, req LinkIdentityRequestDTO) (*IdentityDTO, error) {
	if m.linkIdentityFn != nil {
		return m.linkIdentityFn(userID, tenantID, req)
	}
	return &IdentityDTO{Provider: "google"}, nil
}
func (m *mockFederationService) UnlinkIdentity(_ context.Context, userID int64, identityUUID string) error {
	if m.unlinkIdentityFn != nil {
		return m.unlinkIdentityFn(userID, identityUUID)
	}
	return nil
}
func (m *mockFederationService) AdminUnlinkIdentity(_ context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error {
	if m.adminUnlinkIdentityFn != nil {
		return m.adminUnlinkIdentityFn(tenantID, actorUserID, userUUID, identityUUID)
	}
	return nil
}

func (m *mockFederationService) InitiateSAMLSSO(_ context.Context, in SAMLInitiateInput) (*SAMLInitiateResult, error) {
	if m.initiateSAMLSSOFn != nil {
		return m.initiateSAMLSSOFn(in)
	}
	return &SAMLInitiateResult{RedirectURL: "https://idp.example.com/saml/sso"}, nil
}
func (m *mockFederationService) HandleSAMLResponse(_ context.Context, _ *http.Request, relayState string) (*SAMLCallbackResult, error) {
	if m.handleSAMLResponseFn != nil {
		return m.handleSAMLResponseFn(relayState)
	}
	return &SAMLCallbackResult{RedirectURI: "https://app.example.com/callback?code=abc", Code: "abc"}, nil
}
func (m *mockFederationService) ExchangeSAMLCode(_ context.Context, in SAMLExchangeInput) (*LoginResponseDTO, error) {
	if m.exchangeSAMLCodeFn != nil {
		return m.exchangeSAMLCodeFn(in)
	}
	return &LoginResponseDTO{AccessToken: "at"}, nil
}
func (m *mockFederationService) SAMLMetadata(_ context.Context, _ string) ([]byte, error) {
	return []byte(`<?xml version="1.0"?><EntityDescriptor/>`), nil
}
func (m *mockFederationService) HandleOIDCBackchannelLogout(_ context.Context, providerIdentifier, logoutToken string) error {
	if m.oidcBackchannelLogoutFn != nil {
		return m.oidcBackchannelLogoutFn(providerIdentifier, logoutToken)
	}
	return nil
}

func (m *mockFederationService) InitiateSAMLLogout(_ context.Context, in SAMLLogoutInitiateInput) (*SAMLLogoutInitiateResult, error) {
	if m.initiateSAMLLogoutFn != nil {
		return m.initiateSAMLLogoutFn(in)
	}
	return &SAMLLogoutInitiateResult{RedirectURL: "https://idp.example.com/saml/slo?SAMLRequest=abc"}, nil
}
func (m *mockFederationService) HandleSAMLSingleLogout(_ context.Context, _ *http.Request, providerIdentifier string) (*SAMLSingleLogoutResult, error) {
	if m.handleSAMLSingleLogoutFn != nil {
		return m.handleSAMLSingleLogoutFn(providerIdentifier)
	}
	return &SAMLSingleLogoutResult{LoggedOut: true}, nil
}

func (m *mockFederationService) TestConnection(_ context.Context, _ TestConnectionRequestDTO) (*TestConnectionResultDTO, error) {
	return &TestConnectionResultDTO{Success: true}, nil
}
func (m *mockFederationService) SetAccountLinkService(_ authn.AccountLinkRequestService) {}

func TestFederationHandler_ExchangeExternalToken(t *testing.T) {
	t.Run("bad JSON returns 400", func(t *testing.T) {
		r := badJSONReq(t, http.MethodPost, "/federation/token")
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).ExchangeExternalToken(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing provider_identifier returns 400", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/federation/token", map[string]string{"external_token": "tok", "client_id": "app"})
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).ExchangeExternalToken(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockFederationService{
			exchangeExternalTokenFn: func(FederationTokenRequestDTO) (*LoginResponseDTO, error) {
				return nil, apperror.NewUnauthorized("invalid token")
			},
		}
		r := jsonReq(t, http.MethodPost, "/federation/token", map[string]string{
			"provider_identifier": "idp-1", "external_token": "tok", "client_id": "app",
		})
		w := httptest.NewRecorder()
		NewFederationHandler(svc).ExchangeExternalToken(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/federation/token", map[string]string{
			"provider_identifier": "idp-1", "external_token": "tok", "client_id": "app",
		})
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).ExchangeExternalToken(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestFederationHandler_HomeRealmDiscovery(t *testing.T) {
	t.Run("missing email returns 400", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/federation/hrd?client_id=app", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).HomeRealmDiscovery(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing client_id returns 400", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/federation/hrd?email=user@example.com", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).HomeRealmDiscovery(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("client_id success returns 200", func(t *testing.T) {
		var capturedClientID string
		svc := &mockFederationService{
			homeRealmDiscoveryByClientFn: func(clientID, _ string) (*HRDResponseDTO, error) {
				capturedClientID = clientID
				return &HRDResponseDTO{ProviderIdentifier: "idp-1"}, nil
			},
		}
		r := httptest.NewRequest(http.MethodGet, "/federation/hrd?email=user@example.com&client_id=app", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(svc).HomeRealmDiscovery(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "app", capturedClientID)
	})

	// IDP-032: tenant_id is not accepted on the public surface.
	t.Run("tenant_id without client_id returns 400", func(t *testing.T) {
		svc := &mockFederationService{
			homeRealmDiscoveryByClientFn: func(string, string) (*HRDResponseDTO, error) {
				t.Fatal("no lookup without client_id")
				return nil, nil
			},
		}
		r := httptest.NewRequest(http.MethodGet, "/federation/hrd?email=user@example.com&tenant_id=1", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(svc).HomeRealmDiscovery(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockFederationService{
			homeRealmDiscoveryByClientFn: func(string, string) (*HRDResponseDTO, error) {
				return nil, errors.New("not found")
			},
		}
		r := httptest.NewRequest(http.MethodGet, "/federation/hrd?email=user@example.com&client_id=app", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(svc).HomeRealmDiscovery(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestFederationHandler_GetIdentities(t *testing.T) {
	t.Run("no user returns 401", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/account/identities", nil)
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).GetIdentities(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockFederationService{
			getUserIdentitiesFn: func(int64) ([]IdentityDTO, error) {
				return nil, errors.New("db error")
			},
		}
		r := withTenantAndUser(httptest.NewRequest(http.MethodGet, "/account/identities", nil))
		w := httptest.NewRecorder()
		NewFederationHandler(svc).GetIdentities(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		r := withTenantAndUser(httptest.NewRequest(http.MethodGet, "/account/identities", nil))
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).GetIdentities(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestFederationHandler_LinkIdentity(t *testing.T) {
	t.Run("no user returns 401", func(t *testing.T) {
		r := jsonReq(t, http.MethodPost, "/account/identities/link", map[string]string{"provider_identifier": "idp-1", "external_token": "tok"})
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).LinkIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("bad JSON returns 400", func(t *testing.T) {
		r := withTenantAndUser(badJSONReq(t, http.MethodPost, "/account/identities/link"))
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).LinkIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing fields returns 400", func(t *testing.T) {
		r := withTenantAndUser(jsonReq(t, http.MethodPost, "/account/identities/link", map[string]string{}))
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).LinkIdentity(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockFederationService{
			linkIdentityFn: func(int64, int64, LinkIdentityRequestDTO) (*IdentityDTO, error) {
				return nil, errors.New("link failed")
			},
		}
		r := withTenantAndUser(jsonReq(t, http.MethodPost, "/account/identities/link", map[string]string{
			"provider_identifier": "idp-1", "external_token": "tok",
		}))
		w := httptest.NewRecorder()
		NewFederationHandler(svc).LinkIdentity(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("no tenant returns 401", func(t *testing.T) {
		r := middleware.WithAuthContext(jsonReq(t, http.MethodPost, "/account/identities/link", map[string]string{
			"provider_identifier": "idp-1", "external_token": "tok",
		}), &authctx.AuthContext{User: &authctx.AuthUser{UserID: testActorUserID}})
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).LinkIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("success passes the caller's tenant and returns 200", func(t *testing.T) {
		var gotTenant int64
		svc := &mockFederationService{
			linkIdentityFn: func(_, tid int64, _ LinkIdentityRequestDTO) (*IdentityDTO, error) {
				gotTenant = tid
				return &IdentityDTO{Provider: "google"}, nil
			},
		}
		r := withTenantAndUser(jsonReq(t, http.MethodPost, "/account/identities/link", map[string]string{
			"provider_identifier": "idp-1", "external_token": "tok",
		}))
		w := httptest.NewRecorder()
		NewFederationHandler(svc).LinkIdentity(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, tenantID, gotTenant)
	})
}

func TestFederationHandler_UnlinkIdentity(t *testing.T) {
	t.Run("no user returns 401", func(t *testing.T) {
		r := withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "identity_uuid", "id-1")
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).UnlinkIdentity(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockFederationService{
			unlinkIdentityFn: func(int64, string) error { return errors.New("not found") },
		}
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "identity_uuid", "id-1"))
		w := httptest.NewRecorder()
		NewFederationHandler(svc).UnlinkIdentity(w, r)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("success returns 200", func(t *testing.T) {
		r := withTenantAndUser(withChiParam(httptest.NewRequest(http.MethodDelete, "/", nil), "identity_uuid", "id-1"))
		w := httptest.NewRecorder()
		NewFederationHandler(&mockFederationService{}).UnlinkIdentity(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// TOK-015: the upstream back-channel logout endpoint answers 200, or 400
// invalid_request (never a redirect) per Back-Channel Logout 1.0 §2.8.
func TestFederationHandler_OIDCBackchannelLogout(t *testing.T) {
	post := func(svc *mockFederationService) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Body = io.NopCloser(bytes.NewBufferString("logout_token=tok"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r = withChiParam(r, "provider_identifier", "idp-1")
		w := httptest.NewRecorder()
		NewFederationHandler(svc).OIDCBackchannelLogout(w, r)
		return w
	}

	var gotToken string
	w := post(&mockFederationService{oidcBackchannelLogoutFn: func(idp, token string) error {
		gotToken = idp + "/" + token
		return nil
	}})
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "idp-1/tok", gotToken)

	w = post(&mockFederationService{oidcBackchannelLogoutFn: func(string, string) error {
		return apperror.NewValidation("logout_token is invalid")
	}})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"invalid_request"`)
}
