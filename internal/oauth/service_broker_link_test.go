package oauth

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-057: connecting an account comes back through the sign-in callback and is
// passed on to the page that holds the session, with nothing but the code or a
// known error.
func TestOAuthAuthorizeService_LinkReturnURL(t *testing.T) {
	config.AppFrontendIdentityHostname = "https://identity.example.test"
	const page = "https://globex.identity.example.test/account/identities"
	cases := map[string]struct {
		purpose, provider, code, errCode string
		noTenant                         bool
		want                             string
	}{
		"a code":             {purpose: BrokerPurposeLink, provider: "idp-1", code: "c", want: page + "?code=c&state=st"},
		"declined":           {purpose: BrokerPurposeLink, provider: "idp-1", errCode: "access_denied", want: page + "?error=access_denied"},
		"an unknown error":   {purpose: BrokerPurposeLink, provider: "idp-1", errCode: "<b>", want: page + "?error=access_denied"},
		"neither":            {purpose: BrokerPurposeLink, provider: "idp-1", want: page + "?error=access_denied"},
		"another provider":   {purpose: BrokerPurposeLink, provider: "idp-2", code: "c"},
		"a sign-in":          {purpose: BrokerPurposeLogin, provider: "idp-1", code: "c"},
		"a tenant that went": {purpose: BrokerPurposeLink, provider: "idp-1", code: "c", noTenant: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockDB(t)
			mock.ExpectQuery(`FROM "oauth_broker_sessions"`).WillReturnRows(sqlmock.NewRows(
				[]string{"oauth_broker_session_id", "oauth_broker_session_uuid", "tenant_id", "identity_provider_identifier", "purpose", "idp_state", "expires_at"}).
				AddRow(int64(1), uuid.New(), int64(2), tc.provider, tc.purpose, "st", time.Now().Add(time.Minute)))
			tenants := sqlmock.NewRows([]string{"name", "is_system"})
			if !tc.noTenant {
				tenants.AddRow("globex", false)
			}
			mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(tenants)
			svc := &oauthAuthorizeService{db: db}
			assert.Equal(t, tc.want, svc.LinkReturnURL(context.Background(), "idp-1", "st", tc.code, tc.errCode))
		})
	}
	db, mock := newMockDB(t)
	assert.Empty(t, (&oauthAuthorizeService{db: db}).LinkReturnURL(context.Background(), "idp-1", "", "c", ""))
	require.NoError(t, mock.ExpectationsWereMet())
}
