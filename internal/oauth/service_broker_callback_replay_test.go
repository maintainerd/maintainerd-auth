package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-005 case 11: a broker callback is honoured only for a live, unconsumed
// broker session started for that identity provider. Every refusal happens
// before the upstream code is exchanged (the resolver is never called), so a
// replayed or foreign callback cannot sign anyone in.
func TestOAuthAuthorizeService_HandleCallback_RefusesReplayedOrForeignState(t *testing.T) {
	cols := []string{"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "client_id",
		"identity_provider_id", "identity_provider_identifier", "app_redirect_uri", "app_state", "app_scope",
		"idp_state", "expires_at"}
	session := func(idp string, expires time.Time) *sqlmock.Rows {
		return sqlmock.NewRows(cols).AddRow(int64(1), uuid.New(), int64(1), int64(10), int64(100), idp,
			"https://example.com/callback", "app-state", pq.StringArray{"openid"}, "state-1", expires)
	}
	// The lookup only ever matches an unconsumed session: that predicate is
	// what makes a second use of the same state find nothing.
	const lookup = `SELECT \* FROM "oauth_broker_sessions" WHERE idp_state = .*consumed_at IS NULL`

	cases := []struct {
		name string
		rows *sqlmock.Rows
	}{
		{"unknown or already consumed state", sqlmock.NewRows(cols)},
		{"expired broker session", session("google", time.Now().Add(-time.Second))},
		{"state started for another identity provider", session("github", time.Now().Add(time.Minute))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			mock.ExpectQuery(lookup).WillReturnRows(tc.rows)

			resolved := false
			orig := brokerCallbackResolver
			brokerCallbackResolver = &mockBrokerCallbackResolver{
				resolveFn: func(context.Context, int64, string, string, string, string, int64, bool) (*BrokerResolvedUser, error) {
					resolved = true
					return &BrokerResolvedUser{UserID: 50}, nil
				},
			}
			t.Cleanup(func() { brokerCallbackResolver = orig })

			codeIssued := false
			svc := newOAuthAuthorizeSvc(db,
				&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
				&mockClientURIRepo{},
				&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codeIssued = true; return c, nil }},
				&mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

			redirect, _, oerr := svc.HandleCallback(context.Background(), "google", "provider-code", "state-1")
			require.NotNil(t, oerr)
			assert.Equal(t, "invalid_request", oerr.Code)
			assert.Empty(t, redirect)
			assert.False(t, resolved, "the upstream code must not be exchanged")
			assert.False(t, codeIssued)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
