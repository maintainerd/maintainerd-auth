package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingLinkVerifier struct {
	token, hash string
}

func (v *recordingLinkVerifier) FindConfirmedLink(context.Context, string) (int64, bool, error) {
	return 0, false, nil
}
func (v *recordingLinkVerifier) ConsumeConfirmedLink(context.Context, string) (bool, error) {
	return false, nil
}
func (v *recordingLinkVerifier) BindLinkToBrowser(_ context.Context, token, hash string) error {
	v.token, v.hash = token, hash
	return nil
}

// IDP-003: the account-link request a social sign-in raises is bound to the
// browser that started it, and the link URL carries no email or provider.
func TestOAuthAuthorizeService_HandleCallback_AccountLinkIsBrowserBound(t *testing.T) {
	db, mock := newMockDB(t)
	bindingHash := crypto.HashAuthorizationCode("browser-secret")
	mock.ExpectQuery(`SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{
			"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
			"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
			"idp_state", "browser_binding_hash", "expires_at",
		}).AddRow(
			int64(1), uuid.New(), int64(1), int64(10),
			int64(100), "google", "https://example.com/callback", "app-state", pq.StringArray{"openid"},
			"state-1", bindingHash, time.Now().Add(time.Minute),
		))

	origResolver := brokerCallbackResolver
	brokerCallbackResolver = &mockBrokerCallbackResolver{
		resolveFn: func(context.Context, int64, string, string, string, string, int64, bool) (*BrokerResolvedUser, error) {
			return &BrokerResolvedUser{AccountLinkToken: "link-tok", AccountLinkProvider: "google", AccountLinkEmail: "victim@example.com"}, nil
		},
	}
	t.Cleanup(func() { brokerCallbackResolver = origResolver })
	verifier := &recordingLinkVerifier{}
	origVerifier := brokerAccountLinkVerifier
	brokerAccountLinkVerifier = verifier
	t.Cleanup(func() { brokerAccountLinkVerifier = origVerifier })

	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	linkURL, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
	require.Nil(t, oerr)
	assert.Contains(t, linkURL, "/account-link?token=link-tok&broker_session=")
	assert.NotContains(t, linkURL, "victim")
	assert.NotContains(t, linkURL, "provider=")
	assert.Equal(t, "link-tok", verifier.token)
	assert.Equal(t, bindingHash, verifier.hash, "the link inherits the sign-in's browser binding")
}
