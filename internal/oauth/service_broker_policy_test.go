package oauth

import (
	"context"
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

	t.Run("client requiring MFA refuses federated sign-in", func(t *testing.T) {
		client := activeClient()
		acr := "2"
		client.RequiredACR = &acr
		req := validAuthorizeRequest()
		req.IdpHint = "google"
		assert.Equal(t, "access_denied", start(t, client, req, nil))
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
		resolveFn: func(context.Context, int64, string, string, string, string, int64) (*BrokerResolvedUser, error) {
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
