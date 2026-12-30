package oauth

import (
	"context"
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

// ARC-022: device and CIBA take `audience` / `resource` at initiation (RFC
// 8707), verify it with the client→API rule, store it on the request row, and
// stamp it as the token's `aud`.

const testAPIAudience = "https://api.example.com"

// expectClientThenAudience expects the client lookup (client row, Tenant
// preload) and then the client→API link count.
func expectClientThenAudience(t *testing.T, mock sqlmock.Sqlmock, grant string, linked bool) {
	rows := sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
		"client_type", "domain", "identifier", "secret_hash", "status",
		"is_default", "is_system", "token_endpoint_auth_method",
		"grant_types", "response_types", "require_consent", "created_at", "updated_at",
	}).AddRow(
		10, uuid.New(), 1, int64(100), "test-client", "Test Client",
		"traditional", nil, "my-client", testM2MSecretHash(t), "active",
		false, false, TokenAuthMethodSecretBasic,
		pq.StringArray{grant}, pq.StringArray{ResponseTypeCode}, false, time.Now(), time.Now(),
	)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
	mock.ExpectQuery(`FROM "tenants"`).WillReturnRows(sqlmock.NewRows(nil))
	n := 0
	if linked {
		n = 1
	}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(n))
}

func TestDeviceAuthorize_Audience(t *testing.T) {
	ctx := context.Background()

	t.Run("a linked API is stored on the device code", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectClientThenAudience(t, mock, GrantTypeDeviceCode, true)
		var created *OAuthDeviceCode
		svc := newOAuthDeviceSvc(db, &mockOAuthDeviceCodeRepo{createFn: func(e *OAuthDeviceCode) (*OAuthDeviceCode, error) {
			created = e
			return e, nil
		}}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.Authorize(ctx, OAuthDeviceAuthorizationRequestDTO{Scope: "openid", Resource: testAPIAudience}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, created)
		require.NotNil(t, created.Audience)
		assert.Equal(t, testAPIAudience, *created.Audience)
	})

	t.Run("an API the client is not linked to is invalid_target", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectClientThenAudience(t, mock, GrantTypeDeviceCode, false)
		svc := newOAuthDeviceSvc(db, &mockOAuthDeviceCodeRepo{}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.Authorize(ctx, OAuthDeviceAuthorizationRequestDTO{Scope: "openid", Audience: testAPIAudience}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})
}

func TestCIBAInitiate_Audience(t *testing.T) {
	ctx := context.Background()
	users := &mockUserRepo{findByEmailFn: func(string) (*User, error) { return &User{UserID: 1, Email: "a@b.com"}, nil }}

	t.Run("a linked API is stored on the request", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectClientThenAudience(t, mock, GrantTypeCIBA, true)
		var created *OAuthCIBARequest
		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{createFn: func(e *OAuthCIBARequest) (*OAuthCIBARequest, error) {
			created = e
			return e, nil
		}}, users, &mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Audience: testAPIAudience}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, created)
		require.NotNil(t, created.Audience)
		assert.Equal(t, testAPIAudience, *created.Audience)
	})

	t.Run("an API the client is not linked to is invalid_target", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectClientThenAudience(t, mock, GrantTypeCIBA, false)
		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{}, users, &mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Audience: testAPIAudience}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})
}

func TestDeviceAndCIBAExchange_StoredAudienceIsTheTokenAud(t *testing.T) {
	ctx := context.Background()
	userID := int64(1)
	client := func() *Client { return &Client{ClientUUID: uuid.New(), Identifier: ptr.Ptr("my-client")} }
	users := &mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
	}}
	aud := func(t *testing.T, tok string) any {
		t.Helper()
		claims, err := jwt.ValidateTokenWithContext(context.Background(), tok)
		require.NoError(t, err)
		return claims["aud"]
	}
	expectPermissions := func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(`permissions`).WillReturnRows(sqlmock.NewRows([]string{"name"}))
	}

	t.Run("device", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectDeviceClientLookup(mock)
		expectPermissions(mock)
		svc := &oauthDeviceService{
			minter: jwt.Minter{}, db: db, clientRepo: &mockClientRepo{},
			deviceCodeRepo: &mockOAuthDeviceCodeRepo{findByDeviceCodeHashFn: func(string) (*OAuthDeviceCode, error) {
				return &OAuthDeviceCode{OAuthDeviceCodeID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("profile"), Audience: ptr.Ptr(testAPIAudience), Status: DeviceCodeStatusApproved,
					Interval: 5, ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: users, userIdentityRepo: reachableIdentity(), authEventService: &mockAuthEventService{},
		}
		res, oerr := svc.ExchangeToken(ctx, OAuthDeviceTokenRequestDTO{DeviceCode: "x"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		assert.Equal(t, testAPIAudience, aud(t, res.AccessToken))
	})

	t.Run("ciba", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		expectPermissions(mock)
		svc := &oauthCIBAService{
			minter: jwt.Minter{}, db: db, clientRepo: &mockClientRepo{},
			cibaRepo: &mockOAuthCIBARepo{findCIBAReqByHashFn: func(string) (*OAuthCIBARequest, error) {
				return &OAuthCIBARequest{OAuthCIBARRequestID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("profile"), Audience: ptr.Ptr(testAPIAudience), Status: CIBAStatusApproved,
					Interval: 5, ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: users, userIdentityRepo: reachableIdentity(), authEventService: &mockAuthEventService{},
		}
		res, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "x"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		assert.Equal(t, testAPIAudience, aud(t, res.AccessToken))
	})
}
