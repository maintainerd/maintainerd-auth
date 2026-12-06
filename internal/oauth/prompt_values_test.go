package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-014: only prompt=none was accepted; login, consent and select_account
// (OIDC Core §3.1.2.1) failed validation.

func TestAuthorizeRequest_PromptValues(t *testing.T) {
	for prompt, ok := range map[string]bool{
		"none": true, "login": true, "consent": true, "select_account": true,
		"login consent": true, "none login": false, "bogus": false,
	} {
		req := validAuthorizeRequest()
		req.Prompt = prompt
		assert.Equal(t, ok, req.Validate() == nil, prompt)
	}
}

func TestAuthorize_PromptConsentForcesTheConsentScreen(t *testing.T) {
	db, _ := newMockDB(t)
	challenge := uuid.New()
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClientWithConsent(), nil }},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{},
		&mockOAuthConsentGrantRepo{findByUserAndClientFn: func(_, _ int64) (*OAuthConsentGrant, error) {
			return &OAuthConsentGrant{Scopes: parseScopeFields("openid profile email")}, nil // already consented
		}},
		&mockOAuthConsentChallRepo{createFn: func(c *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
			c.OAuthConsentChallengeUUID = challenge
			return c, nil
		}},
		&mockAuthEventService{})

	req := validAuthorizeRequest()
	req.Prompt = "consent"
	result, oerr := svc.Authorize(context.Background(), req, 1, 1)
	require.Nil(t, oerr)
	assert.Equal(t, challenge.String(), result.ConsentChallenge)
}

func TestAuthorizeHandler_PromptLoginWithSessionAsksForLogin(t *testing.T) {
	var persisted *OAuthAuthorizeRequestDTO
	h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{
		authorizeFn: func(context.Context, OAuthAuthorizeRequestDTO, int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
			t.Fatal("prompt=login must not issue a code from the existing session")
			return nil, nil
		},
		prepareAuthSignupFn: func(_ context.Context, req OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
			persisted = &req
			return "req-1", "secret", nil
		},
	})
	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&prompt=login", nil)
	r = middleware.WithAuthContext(r, &authctx.AuthContext{User: &User{UserID: 1}, Tenant: &authctx.AuthTenant{TenantID: 1}})
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	var body map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, "login_required", body["error"])
	assert.Equal(t, "req-1", body["request_id"])
	require.NotNil(t, persisted)
}

func TestContinueAuthorize_PromptLoginNeedsAFreshLogin(t *testing.T) {
	reqUUID := uuid.New()
	sid := uuid.New()
	db, mock := newMockDB(t)
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows([]string{
		"oauth_authorize_request_id", "oauth_authorize_request_uuid", "client_id", "tenant_id",
		"redirect_uri", "response_type", "status", "binding_hash", "expires_at", "prompt", "created_at",
	}).AddRow(int64(1), reqUUID, int64(10), int64(1), "https://example.com/callback", "code", "pending",
		crypto.HashOAuthBindingToken("secret"), time.Now().Add(5*time.Minute), "login", time.Now()))
	// The session last authenticated an hour before the request asked for a login.
	svc.(*oauthAuthorizeService).sessions = fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: time.Now().Add(-time.Hour)}}

	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{SessionID: sid.String()})
	_, oerr := svc.ContinueAuthorize(ctx, reqUUID.String(), "secret", 5, 1)
	require.NotNil(t, oerr)
	assert.Equal(t, "login_required", oerr.Code)
}

// UIX-103: max_age on a stale session answered a bare login_required, and the
// hosted login looped (login over a live session went straight back to
// authorize). It now persists the request and returns its request_id.
func TestAuthorizeHandler_MaxAgeStaleSessionAsksForResumableLogin(t *testing.T) {
	var persisted *OAuthAuthorizeRequestDTO
	h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{
		authorizeFn: func(context.Context, OAuthAuthorizeRequestDTO, int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
			return nil, apperror.NewOAuthLoginRequired("re-authentication required")
		},
		prepareAuthSignupFn: func(_ context.Context, req OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
			persisted = &req
			return "req-1", "secret", nil
		},
	})
	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&max_age=0", nil)
	r = middleware.WithAuthContext(r, &authctx.AuthContext{User: &User{UserID: 1}, Tenant: &authctx.AuthTenant{TenantID: 1}})
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	var body map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, "login_required", body["error"])
	assert.Equal(t, "req-1", body["request_id"])
	require.NotNil(t, persisted)
	assert.True(t, persisted.MaxAgeSet)
}

// UIX-103: the resumed request enforces the persisted max_age against the
// session that finishes it.
func TestContinueAuthorize_EnforcesPersistedMaxAge(t *testing.T) {
	reqUUID := uuid.New()
	sid := uuid.New()
	db, mock := newMockDB(t)
	client := activeClient()
	identifier := "app"
	client.Identifier = &identifier
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{
			findByIDFn:                          func(any, ...string) (*Client, error) { return client, nil },
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
		},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows([]string{
		"oauth_authorize_request_id", "oauth_authorize_request_uuid", "client_id", "tenant_id",
		"redirect_uri", "response_type", "status", "binding_hash", "expires_at", "max_age", "created_at",
		"code_challenge", "code_challenge_method",
	}).AddRow(int64(1), reqUUID, int64(10), int64(1), "https://example.com/callback", "code", "pending",
		crypto.HashOAuthBindingToken("secret"), time.Now().Add(5*time.Minute), int64(60), time.Now(),
		"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "S256"))
	mock.MatchExpectationsInOrder(false)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE`).WillReturnResult(sqlmock.NewResult(0, 1))
	// The session finishing the request authenticated an hour ago.
	svc.(*oauthAuthorizeService).sessions = fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: time.Now().Add(-time.Hour)}}
	mock.ExpectRollback()

	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{SessionID: sid.String(), ACR: "1"})
	_, oerr := svc.ContinueAuthorize(ctx, reqUUID.String(), "secret", 5, 1)
	require.NotNil(t, oerr)
	assert.Equal(t, "login_required", oerr.Code, oerr.Description)
}

// max_age=0 is prompt=login (OIDC Core 3.1.2.1): the session that signed in for
// the persisted request finishes it. Measured against "now", max_age=0 was never
// met and the hosted login looped back to its form (found by the Playwright
// protocol smoke, UIX-118).
func TestContinueAuthorize_MaxAgeZeroMetByTheLoginItAskedFor(t *testing.T) {
	reqUUID := uuid.New()
	sid := uuid.New()
	db, mock := newMockDB(t)
	client := activeClient()
	identifier := "app"
	client.Identifier = &identifier
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{
			findByIDFn:                          func(any, ...string) (*Client, error) { return client, nil },
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
		},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
	created := time.Now().Add(-time.Minute)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows([]string{
		"oauth_authorize_request_id", "oauth_authorize_request_uuid", "client_id", "tenant_id",
		"redirect_uri", "response_type", "status", "binding_hash", "expires_at", "max_age", "created_at",
		"code_challenge", "code_challenge_method",
	}).AddRow(int64(1), reqUUID, int64(10), int64(1), "https://example.com/callback", "code", "pending",
		crypto.HashOAuthBindingToken("secret"), time.Now().Add(5*time.Minute), int64(0), created,
		"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "S256"))
	mock.MatchExpectationsInOrder(false)
	// The user signed in after the request was persisted, a few seconds ago.
	svc.(*oauthAuthorizeService).sessions = fakeSessionAuthResolver{result: &SessionAuthContext{AuthTime: time.Now().Add(-3 * time.Second)}}
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{SessionID: sid.String(), ACR: "1"})
	result, oerr := svc.ContinueAuthorize(ctx, reqUUID.String(), "secret", 5, 1)
	require.Nil(t, oerr, "%+v", oerr)
	require.NotNil(t, result)
}
