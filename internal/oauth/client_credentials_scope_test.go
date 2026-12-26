package oauth

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-023: client_credentials ignored `scope`: the token had none and no
// invalid_scope was ever returned, though every M2M client must declare
// allowed_scopes.
func TestClientCredentials_Scope(t *testing.T) {
	run := func(t *testing.T, scope string) (*OAuthTokenResult, string, string) {
		t.Helper()
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "name", "client_type", "domain", "identifier", "secret_hash", "status",
			"token_endpoint_auth_method", "grant_types", "response_types", "allowed_scopes",
		}).AddRow(10, uuid.New(), 1, "m2m-client", "m2m", "https://auth.example.com", "m2m-client", testM2MSecretHash(t), "active",
			"client_secret_basic", `{client_credentials}`, `{}`, `{api:read,api:write}`)
		expectClientLookup(mock, rows)
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{}, &mockUserRepo{},
			&mockUserIdentityRepo{}, &mockAuthEventService{})

		res, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{GrantType: "client_credentials", Scope: scope},
			OAuthClientCredentials{ClientID: "m2m-client", ClientSecret: testM2MSecret})
		if oerr != nil {
			return nil, "", oerr.Code
		}
		claims, err := jwt.ValidateTokenWithContext(context.Background(), res.AccessToken)
		require.NoError(t, err)
		tokenScope, _ := claims["scope"].(string)
		return res, tokenScope, ""
	}

	t.Run("omitted scope gets the client's allowed scopes", func(t *testing.T) {
		res, tokenScope, code := run(t, "")
		require.Empty(t, code)
		assert.Equal(t, "api:read api:write", res.Scope)
		assert.Equal(t, "api:read api:write", tokenScope)
	})

	t.Run("a requested subset is exactly what is granted", func(t *testing.T) {
		res, tokenScope, code := run(t, "api:read")
		require.Empty(t, code)
		assert.Equal(t, "api:read", res.Scope)
		assert.Equal(t, "api:read", tokenScope)
	})

	t.Run("a scope outside the allow-list is invalid_scope", func(t *testing.T) {
		_, _, code := run(t, "api:admin")
		assert.Equal(t, "invalid_scope", code)
	})
}
