package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func accessTokenSubject(t *testing.T, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Sub string `json:"sub"`
	}
	require.NoError(t, json.Unmarshal(raw, &claims))
	return claims.Sub
}

// OAU-009: a user whose provider is not connected to the client gets no
// device or CIBA token, as resolveUserSub refuses the code grant.
func TestDeviceAndCIBAExchange_UnreachableIdentity(t *testing.T) {
	ctx := context.Background()
	userID := int64(1)
	client := func() *Client {
		return &Client{ClientUUID: uuid.New(), Identifier: ptr.Ptr("my-client"), IdentityProvider: &IdentityProvider{IdentityProviderUUID: uuid.New()}}
	}
	users := &mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
	}}

	t.Run("device", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectDeviceClientLookup(mock)
		svc := &oauthDeviceService{
			minter:     jwt.Minter{},
			db:         db,
			clientRepo: &mockClientRepo{},
			deviceCodeRepo: &mockOAuthDeviceCodeRepo{findByDeviceCodeHashFn: func(_ string) (*OAuthDeviceCode, error) {
				return &OAuthDeviceCode{OAuthDeviceCodeID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid"), Status: DeviceCodeStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo:         users,
			userIdentityRepo: &mockUserIdentityRepo{},
			authEventService: &mockAuthEventService{},
		}
		_, oerr := svc.ExchangeToken(ctx, OAuthDeviceTokenRequestDTO{DeviceCode: "xxxx"}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("ciba", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		svc := &oauthCIBAService{
			minter:     jwt.Minter{},
			db:         db,
			clientRepo: &mockClientRepo{},
			cibaRepo: &mockOAuthCIBARepo{findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
				return &OAuthCIBARequest{OAuthCIBARRequestID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid"), Status: CIBAStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo:         users,
			userIdentityRepo: &mockUserIdentityRepo{},
			authEventService: &mockAuthEventService{},
		}
		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})
}
