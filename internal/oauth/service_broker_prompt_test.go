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

type confirmedLinkVerifier struct {
	userID   int64
	consumed bool
}

func (v *confirmedLinkVerifier) FindConfirmedLink(context.Context, string) (int64, bool, error) {
	return v.userID, true, nil
}
func (v *confirmedLinkVerifier) ConsumeConfirmedLink(context.Context, string) (bool, error) {
	v.consumed = true
	return true, nil
}
func (v *confirmedLinkVerifier) BindLinkToBrowser(context.Context, string, string) error { return nil }

// grantCovering is a consent grant that already covers openid: only an
// explicit prompt=consent asks again.
func grantCovering() *mockOAuthConsentGrantRepo {
	return &mockOAuthConsentGrantRepo{findByUserAndClientFn: func(int64, int64) (*OAuthConsentGrant, error) {
		return &OAuthConsentGrant{Scopes: pq.StringArray{"openid"}}, nil
	}}
}

// OAU-006: prompt=consent is stored at StartBroker and honoured on the broker
// leg as /authorize honours it: for a client that asks consent, a covering
// grant does not skip the consent screen.
func TestOAuthAuthorizeService_Broker_PromptConsent(t *testing.T) {
	sessionRow := func(mock sqlmock.Sqlmock, prompt string) {
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
			WillReturnRows(sqlmock.NewRows([]string{
				"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
				"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
				"app_prompt", "idp_state", "expires_at",
			}).AddRow(
				int64(1), uuid.New(), int64(1), int64(10),
				int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
				prompt, "state-1", time.Now().Add(time.Minute),
			))
	}

	t.Run("callback: prompt=consent is not skipped by a covering grant", func(t *testing.T) {
		db, mock := newMockDB(t)
		sessionRow(mock, "consent")
		origResolver := brokerCallbackResolver
		brokerCallbackResolver = &mockBrokerCallbackResolver{}
		t.Cleanup(func() { brokerCallbackResolver = origResolver })
		codeIssued := false
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClientWithConsent(), nil }},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codeIssued = true; return c, nil }},
			grantCovering(), &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		_, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
		require.NotNil(t, oerr)
		assert.Equal(t, "consent_required", oerr.Code)
		assert.False(t, codeIssued)
	})

	t.Run("MFA step: the resumed authorize asks consent again, never login", func(t *testing.T) {
		db, mock := newMockDB(t)
		sessionRow(mock, "login consent")
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		mock.ExpectQuery(`SELECT "name","is_system" FROM "tenants"`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "is_system"}).AddRow("acme", false))
		origResolver, origChallenger := brokerCallbackResolver, brokerMFAChallenger
		brokerCallbackResolver = &mockBrokerCallbackResolver{
			resolveFn: func(context.Context, int64, string, string, string, string, int64, bool) (*BrokerResolvedUser, error) {
				return &BrokerResolvedUser{UserID: 50, UpstreamSID: "upstream-sid"}, nil
			},
		}
		challenger := &mockBrokerMFAChallenger{fn: func(int64, uuid.UUID, int64) (*BrokerMFAChallenge, error) {
			return &BrokerMFAChallenge{Token: "challenge-token", AllowedMethods: []string{"totp"}, TOTPDigits: 6}, nil
		}}
		brokerMFAChallenger = challenger
		t.Cleanup(func() { brokerCallbackResolver, brokerMFAChallenger = origResolver, origChallenger })
		client := activeClientWithConsent()
		acr := "2"
		client.RequiredACR = &acr
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return client, nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, grantCovering(), &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		redirectURL, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
		require.Nil(t, oerr)
		u, err := url.Parse(redirectURL)
		require.NoError(t, err)
		returnTo, err := url.Parse(u.Query().Get("return_to"))
		require.NoError(t, err)
		assert.Equal(t, "consent", returnTo.Query().Get("prompt"))
		// The session the second factor creates records the upstream provider
		// and sid, so the provider's back-channel logout ends it.
		assert.Equal(t, int64(100), challenger.idpID)
		assert.Equal(t, "upstream-sid", challenger.sid)
	})

	t.Run("account-link resume: consent goes through the identity app's authorize", func(t *testing.T) {
		db, mock := newMockDB(t)
		sessionUUID := uuid.New()
		mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE oauth_broker_session_uuid = `).
			WillReturnRows(sqlmock.NewRows([]string{
				"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
				"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
				"app_prompt", "idp_state", "expires_at",
			}).AddRow(
				int64(1), sessionUUID, int64(1), int64(10),
				int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
				"consent", "state-1", time.Now().Add(time.Minute),
			))
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "oauth_broker_sessions" SET "consumed_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		mock.ExpectQuery(`SELECT "name","is_system" FROM "tenants"`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "is_system"}).AddRow("acme", false))
		verifier := &confirmedLinkVerifier{userID: 50}
		origVerifier := brokerAccountLinkVerifier
		brokerAccountLinkVerifier = verifier
		t.Cleanup(func() { brokerAccountLinkVerifier = origVerifier })
		client := activeClientWithConsent()
		identifier := "app-client"
		client.Identifier = &identifier
		codeIssued := false
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return client, nil }},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codeIssued = true; return c, nil }},
			grantCovering(), &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

		res, oerr := svc.BrokerResume(context.Background(), BrokerResumeRequestDTO{AccountLinkToken: "link", BrokerSessionUUID: sessionUUID.String()}, 50, client.TenantID)
		require.Nil(t, oerr)
		assert.False(t, codeIssued, "no code without the consent the app asked for")
		assert.True(t, verifier.consumed)
		u, err := url.Parse(res.RedirectURL)
		require.NoError(t, err)
		assert.True(t, strings.HasSuffix(u.Path, "/oauth/authorize"), u.Path)
		assert.Equal(t, "consent", u.Query().Get("prompt"))
		assert.Equal(t, "app-client", u.Query().Get("client_id"))
		assert.Equal(t, "https://example.com/callback", u.Query().Get("redirect_uri"))
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
