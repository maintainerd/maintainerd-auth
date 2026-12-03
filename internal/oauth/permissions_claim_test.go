package oauth

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-011: a client_credentials request naming permission scopes gets only
// those permissions; an oversized claim is refused.
func TestExchangeClientCredentials_PermissionsFollowScope(t *testing.T) {
	ctx := context.Background()
	exchange := func(t *testing.T, scope string, perms ...string) (*OAuthTokenResult, map[string]any, string) {
		t.Helper()
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret_hash", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "allowed_scopes", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "m2m-client", "M2M Client",
			"m2m", "https://auth.example.com", "m2m-client", testM2MSecretHash(t), "active",
			false, false, "client_secret_basic",
			`{client_credentials}`, `{}`, nil, nil,
			false, pq.StringArray{"reports:read", "billing:write"}, time.Now(), time.Now(),
		)
		expectClientLookup(mock, rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{}, &mockUserRepo{},
			&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil }},
			&mockAuthEventService{})
		svc.(interface {
			SetClientPermissionResolver(ClientPermissionResolver)
		}).SetClientPermissionResolver(staticPermResolver(perms))

		result, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "client_credentials",
			Audience:  "https://api.example.com",
			Scope:     scope,
		}, OAuthClientCredentials{ClientID: "m2m-client", ClientSecret: testM2MSecret})
		if oerr != nil {
			return nil, nil, oerr.Code
		}
		claims, err := jwt.ValidateTokenWithContext(ctx, result.AccessToken)
		require.NoError(t, err)
		return result, claims, ""
	}

	t.Run("permission scope narrows the claim", func(t *testing.T) {
		_, claims, code := exchange(t, "reports:read", "reports:read", "billing:write")
		require.Empty(t, code)
		assert.ElementsMatch(t, []any{"reports:read"}, claims["permissions"])
	})

	t.Run("omitted scope keeps every grant", func(t *testing.T) {
		_, claims, code := exchange(t, "", "reports:read", "billing:write")
		require.Empty(t, code)
		assert.ElementsMatch(t, []any{"reports:read", "billing:write"}, claims["permissions"])
	})

	t.Run("oversized claim is refused", func(t *testing.T) {
		many := make([]string, maxPermissionsClaim+1)
		for i := range many {
			many[i] = fmt.Sprintf("p%d:read", i)
		}
		_, _, code := exchange(t, "", many...)
		assert.Equal(t, "invalid_target", code)
	})
}

// IAM-012: a user token's permissions follow the requested permission scopes,
// and the query limits them to the client's grants on the API.
func TestGenerateTokens_UserPermissionsFollowScopeAndClientGrants(t *testing.T) {
	issue := func(t *testing.T, scope string) map[string]any {
		t.Helper()
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT DISTINCT permissions\.name FROM "permissions".*NOT EXISTS \(SELECT 1 FROM client_permissions cp .*cp\.permission_id = permissions\.permission_id`).
			WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("orders:read").AddRow("orders:delete"))
		svc := &oauthTokenService{minter: jwt.Minter{}, db: db}
		client := &Client{ClientID: 10, TenantID: 1, Identifier: ptr.Ptr("first-party")}
		res, oerr := svc.generateTokens(context.Background(), "sub", &User{UserID: 42, UserUUID: uuid.New()}, client,
			scope, nil, "", false, nil, "https://orders.example.com", nil)
		require.Nil(t, oerr)
		claims, err := jwt.ValidateToken(res.AccessToken)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
		return claims
	}

	t.Run("permission scope narrows the claim", func(t *testing.T) {
		assert.ElementsMatch(t, []any{"orders:read"}, issue(t, "openid orders:read")["permissions"])
	})
	t.Run("OIDC-only scope keeps the client-limited set", func(t *testing.T) {
		assert.ElementsMatch(t, []any{"orders:read", "orders:delete"}, issue(t, "openid profile")["permissions"])
	})
}
