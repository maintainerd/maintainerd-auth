package oauth

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-006: the idp_hint broker leg applies the same PKCE, MFA and audience
// rules as /authorize.
func TestOAuthAuthorizeService_StartBroker_Policy(t *testing.T) {
	ctx := context.Background()
	origResolver := brokerProviderResolver
	brokerProviderResolver = &mockBrokerProviderResolver{}
	t.Cleanup(func() { brokerProviderResolver = origResolver })

	start := func(t *testing.T, client *Client, req OAuthAuthorizeRequestDTO, setup func(sqlmock.Sqlmock)) string {
		db, mock := newMockDB(t)
		if setup != nil {
			setup(mock)
		}
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})
		_, oerr := svc.StartBroker(ctx, req)
		require.NotNil(t, oerr)
		return oerr.Code
	}

	t.Run("client without the authorization_code grant is refused", func(t *testing.T) {
		client := activeClient()
		client.GrantTypes = nil
		req := validAuthorizeRequest()
		req.IdpHint = "google"
		assert.Equal(t, "unauthorized_client", start(t, client, req, nil))
	})

	t.Run("public client without PKCE is refused", func(t *testing.T) {
		client := activeClient()
		client.ClientType = "spa"
		req := validAuthorizeRequest()
		req.IdpHint = "google"
		req.CodeChallenge, req.CodeChallengeMethod = "", ""
		assert.Equal(t, "invalid_request", start(t, client, req, nil))
	})

	t.Run("audience the client may not request is refused up front", func(t *testing.T) {
		req := validAuthorizeRequest()
		req.IdpHint = "google"
		req.Audience = "https://api.example.com"
		assert.Equal(t, "invalid_target", start(t, activeClient(), req, func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT count\(\*\) FROM "apis"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		}))
	})
}

func TestOAuthAuthorizeService_HandleCallback_CarriesAudience(t *testing.T) {
	initTestJWTKeysService(t)
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
			"app_code_challenge", "app_code_challenge_method", "app_audience", "idp_state", "idp_pkce_verifier",
			"expires_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
			strings.Repeat("A", 43), "S256", "https://api.example.com", "state-1", "pkce-verifier",
			time.Now().Add(time.Minute),
		))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT count\(\*\) FROM "apis"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectCommit()

	origResolver := brokerCallbackResolver
	brokerCallbackResolver = &mockBrokerCallbackResolver{
		resolveFn: func(context.Context, int64, string, string, string, string, int64, bool) (*BrokerResolvedUser, error) {
			return &BrokerResolvedUser{UserID: 50, SessionID: uuid.New().String()}, nil
		},
	}
	t.Cleanup(func() { brokerCallbackResolver = origResolver })

	var created *OAuthAuthorizationCode
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
		&mockClientURIRepo{},
		&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { created = c; return c, nil }},
		&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	_, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
	require.Nil(t, oerr)
	require.NotNil(t, created)
	require.NotNil(t, created.Audience)
	assert.Equal(t, "https://api.example.com", *created.Audience)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// OAU-006: a client that asks consent never gets a code from the broker leg
// without a grant covering the scopes.
func TestOAuthAuthorizeService_HandleCallback_ConsentRequiredFailsClosed(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
			"idp_state", "expires_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
			"state-1", time.Now().Add(time.Minute),
		))

	origResolver := brokerCallbackResolver
	brokerCallbackResolver = &mockBrokerCallbackResolver{}
	t.Cleanup(func() { brokerCallbackResolver = origResolver })

	codeIssued := false
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClientWithConsent(), nil }},
		&mockClientURIRepo{},
		&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codeIssued = true; return c, nil }},
		&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	_, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
	require.NotNil(t, oerr)
	assert.Equal(t, "consent_required", oerr.Code)
	assert.False(t, codeIssued)
}

type mockBrokerMFAChallenger struct {
	fn    func(userID int64, clientUUID uuid.UUID, tenantID int64) (*BrokerMFAChallenge, error)
	idpID int64
	sid   string
}

func (m *mockBrokerMFAChallenger) FederatedMFAChallenge(_ context.Context, userID int64, clientUUID uuid.UUID, tenantID int64, idpID int64, sid string) (*BrokerMFAChallenge, error) {
	m.idpID, m.sid = idpID, sid
	return m.fn(userID, clientUUID, tenantID)
}

// OAU-006: a client or tenant that requires MFA no longer refuses social
// sign-in; the callback sends the user to the login MFA step instead of
// issuing a code, and the app resumes the original authorize afterwards.
func TestOAuthAuthorizeService_HandleCallback_MFARequiredRunsMFAStep(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
			"app_code_challenge", "app_code_challenge_method", "app_audience", "idp_state", "idp_pkce_verifier",
			"expires_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
			strings.Repeat("A", 43), "S256", "https://api.example.com", "state-1", "pkce-verifier",
			time.Now().Add(time.Minute),
		))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT "name","is_system" FROM "tenants"`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "is_system"}).AddRow("acme", false))

	var gotPending bool
	origResolver, origChallenger := brokerCallbackResolver, brokerMFAChallenger
	brokerCallbackResolver = &mockBrokerCallbackResolver{
		resolveFn: func(_ context.Context, _ int64, _, _, _, _ string, _ int64, mfaPending bool) (*BrokerResolvedUser, error) {
			gotPending = mfaPending
			return &BrokerResolvedUser{UserID: 50}, nil
		},
	}
	client := activeClient()
	identifier := "app-client"
	client.Identifier = &identifier
	acr := "2"
	client.RequiredACR = &acr
	brokerMFAChallenger = &mockBrokerMFAChallenger{fn: func(userID int64, clientUUID uuid.UUID, _ int64) (*BrokerMFAChallenge, error) {
		assert.Equal(t, int64(50), userID)
		assert.Equal(t, client.ClientUUID, clientUUID)
		return &BrokerMFAChallenge{Token: "challenge-token", AllowedMethods: []string{"totp", "webauthn"}, TOTPDigits: 6}, nil
	}}
	t.Cleanup(func() { brokerCallbackResolver, brokerMFAChallenger = origResolver, origChallenger })

	codeIssued := false
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return client, nil }},
		&mockClientURIRepo{},
		&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codeIssued = true; return c, nil }},
		&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	redirectURL, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
	require.Nil(t, oerr)
	assert.True(t, gotPending, "no federated session is created before the second factor")
	assert.False(t, codeIssued)
	u, err := url.Parse(redirectURL)
	require.NoError(t, err)
	assert.Equal(t, "/login", u.Path)
	q := u.Query()
	assert.Equal(t, "challenge-token", q.Get("mfa_challenge"))
	assert.Equal(t, "totp,webauthn", q.Get("mfa_methods"))
	assert.Equal(t, "app-client", q.Get("client_id"))
	returnTo, err := url.Parse(q.Get("return_to"))
	require.NoError(t, err)
	assert.Equal(t, "/oauth/authorize", returnTo.Path)
	assert.Equal(t, "https://example.com/callback", returnTo.Query().Get("redirect_uri"))
	assert.Equal(t, "app-state", returnTo.Query().Get("state"))
	assert.Equal(t, "https://api.example.com", returnTo.Query().Get("audience"))
	assert.NoError(t, mock.ExpectationsWereMet())
}

// OAU-006: an app's acr_values=2 runs the MFA step after the federated sign-in
// even when the tenant and client do not require it, and the resumed authorize
// request still carries acr_values.
func TestOAuthAuthorizeService_HandleCallback_ACRValuesRunMFAStep(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
			"app_code_challenge", "app_code_challenge_method", "app_acr_values", "idp_state", "idp_pkce_verifier",
			"expires_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
			strings.Repeat("A", 43), "S256", "2", "state-1", "pkce-verifier",
			time.Now().Add(time.Minute),
		))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT "name","is_system" FROM "tenants"`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "is_system"}).AddRow("acme", false))

	var gotPending bool
	origResolver, origChallenger := brokerCallbackResolver, brokerMFAChallenger
	brokerCallbackResolver = &mockBrokerCallbackResolver{
		resolveFn: func(_ context.Context, _ int64, _, _, _, _ string, _ int64, mfaPending bool) (*BrokerResolvedUser, error) {
			gotPending = mfaPending
			return &BrokerResolvedUser{UserID: 50}, nil
		},
	}
	brokerMFAChallenger = &mockBrokerMFAChallenger{fn: func(int64, uuid.UUID, int64) (*BrokerMFAChallenge, error) {
		return &BrokerMFAChallenge{Token: "challenge-token", AllowedMethods: []string{"totp"}, TOTPDigits: 6}, nil
	}}
	t.Cleanup(func() { brokerCallbackResolver, brokerMFAChallenger = origResolver, origChallenger })

	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	redirectURL, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
	require.Nil(t, oerr)
	assert.True(t, gotPending)
	u, err := url.Parse(redirectURL)
	require.NoError(t, err)
	returnTo, err := url.Parse(u.Query().Get("return_to"))
	require.NoError(t, err)
	assert.Equal(t, "2", returnTo.Query().Get("acr_values"))
}

func TestAcrValuesAccept(t *testing.T) {
	assert.True(t, acrValuesAccept("", "1"))
	assert.True(t, acrValuesAccept("1 2", "1"))
	assert.False(t, acrValuesAccept("2", "1"))
	assert.True(t, acrValuesAccept("2", "2"))
}
