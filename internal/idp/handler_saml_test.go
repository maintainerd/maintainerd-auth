package idp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// TestFederationHandler_InitiateSAML (TST-003, handler_saml.go): the SP-initiated
// start requires every PKCE parameter and S256, passes them to the service
// unchanged, and redirects to the IdP.
func TestFederationHandler_InitiateSAML(t *testing.T) {
	full := url.Values{"provider_identifier": {"okta"}, "client_id": {"app"}, "redirect_uri": {"https://app.example/cb"},
		"code_challenge": {"chal"}, "code_challenge_method": {"S256"}}
	var got *SAMLInitiateInput
	h := NewFederationHandler(&mockFederationService{initiateSAMLSSOFn: func(in SAMLInitiateInput) (*SAMLInitiateResult, error) {
		got = &in
		return &SAMLInitiateResult{RedirectURL: "https://idp.example/sso?SAMLRequest=x"}, nil
	}})
	serve := func(q url.Values) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.InitiateSAML(w, httptest.NewRequest(http.MethodGet, "/federation/saml/initiate?"+q.Encode(), nil))
		return w
	}
	for _, drop := range []string{"provider_identifier", "client_id", "redirect_uri", "code_challenge"} {
		q := url.Values{}
		for k, v := range full {
			if k != drop {
				q[k] = v
			}
		}
		got = nil
		assert.Equal(t, http.StatusBadRequest, serve(q).Code, "missing %s", drop)
		assert.Nil(t, got, "the service is not called without %s", drop)
	}
	plain := url.Values{}
	for k, v := range full {
		plain[k] = v
	}
	plain.Set("code_challenge_method", "plain")
	assert.Equal(t, http.StatusBadRequest, serve(plain).Code, "plain PKCE is refused")
	assert.Nil(t, got)

	w := serve(full)
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://idp.example/sso?SAMLRequest=x", w.Header().Get("Location"))
	require.NotNil(t, got)
	assert.Equal(t, SAMLInitiateInput{ProviderIdentifier: "okta", ClientID: "app", RedirectURI: "https://app.example/cb", CodeChallenge: "chal"}, *got)
}

// TestFederationHandler_SAMLCallback (TST-003, handler_saml.go): the ACS
// refuses a post without RelayState before the assertion is looked at, maps a
// rejected assertion to its status with no redirect, and on success redirects
// to the URI the service built (which carries the one-time code).
func TestFederationHandler_SAMLCallback(t *testing.T) {
	post := func(h *FederationHandler, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/federation/saml/acs/okta", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.SAMLCallback(w, r)
		return w
	}
	called := false
	h := NewFederationHandler(&mockFederationService{handleSAMLResponseFn: func(string) (*SAMLCallbackResult, error) {
		called = true
		return nil, nil
	}})
	w := post(h, url.Values{"SAMLResponse": {"PHNhbWw+"}})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.False(t, called, "no RelayState, no assertion processing")

	h = NewFederationHandler(&mockFederationService{handleSAMLResponseFn: func(string) (*SAMLCallbackResult, error) {
		return nil, apperror.NewUnauthorized("SAML assertion rejected")
	}})
	w = post(h, url.Values{"SAMLResponse": {"PHNhbWw+"}, "RelayState": {"rs"}})
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Empty(t, w.Header().Get("Location"), "a rejected assertion never redirects to the app")

	var relay string
	h = NewFederationHandler(&mockFederationService{handleSAMLResponseFn: func(rs string) (*SAMLCallbackResult, error) {
		relay = rs
		return &SAMLCallbackResult{RedirectURI: "https://app.example/cb?code=one-time", Code: "one-time"}, nil
	}})
	w = post(h, url.Values{"SAMLResponse": {"PHNhbWw+"}, "RelayState": {"rs-1"}})
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://app.example/cb?code=one-time", w.Header().Get("Location"))
	assert.Equal(t, "rs-1", relay)
}

// TestFederationHandler_ExchangeSAMLCode (TST-003 case 15, handler_saml.go):
// the exchange needs code, client_id and code_verifier, passes all three to the
// service, and a refused exchange is a 401 with no tokens.
func TestFederationHandler_ExchangeSAMLCode(t *testing.T) {
	var got *SAMLExchangeInput
	svcErr := error(nil)
	h := NewFederationHandler(&mockFederationService{exchangeSAMLCodeFn: func(in SAMLExchangeInput) (*LoginResponseDTO, error) {
		got = &in
		if svcErr != nil {
			return nil, svcErr
		}
		return &LoginResponseDTO{AccessToken: "at"}, nil
	}})
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ExchangeSAMLCode(w, httptest.NewRequest(http.MethodPost, "/federation/saml/exchange", strings.NewReader(body)))
		return w
	}
	for name, body := range map[string]string{
		"bad json":         `{`,
		"no code":          `{"client_id":"app","code_verifier":"v"}`,
		"no client_id":     `{"code":"c","code_verifier":"v"}`,
		"no code_verifier": `{"code":"c","client_id":"app"}`,
	} {
		got = nil
		assert.Equal(t, http.StatusBadRequest, post(body).Code, name)
		assert.Nil(t, got, "%s: the service is not called", name)
	}

	w := post(`{"code":"c","client_id":"app","code_verifier":"v"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, SAMLExchangeInput{Code: "c", ClientID: "app", CodeVerifier: "v"}, *got)
	var env struct {
		Data LoginResponseDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, "at", env.Data.AccessToken)

	svcErr = apperror.NewUnauthorized("SAML exchange code was issued to another client")
	w = post(`{"code":"c","client_id":"other","code_verifier":"v"}`)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.NotContains(t, w.Body.String(), "access_token")
}
