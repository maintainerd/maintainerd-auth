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

// OAU-009: device and CIBA token responses carried an access token only: no ID
// token for openid, no refresh token for offline_access. A refreshed token of
// such a family must keep its sub_type, or session validation rejects it.

func tokenSubType(t *testing.T, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		SubType string `json:"sub_type"`
	}
	require.NoError(t, json.Unmarshal(raw, &claims))
	return claims.SubType
}

func TestSessionlessGrants_IDTokenAndRefreshToken(t *testing.T) {
	ctx := context.Background()
	userID := int64(1)
	client := func() *Client {
		return &Client{ClientUUID: uuid.New(), Identifier: ptr.Ptr("my-client"), IdentityProvider: &IdentityProvider{IdentityProviderUUID: uuid.New()}}
	}
	users := &mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
	}}
	capture := func(created **OAuthRefreshToken) *mockOAuthRefreshTokenRepo {
		return &mockOAuthRefreshTokenRepo{createFn: func(e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
			*created = e
			return e, nil
		}}
	}
	check := func(t *testing.T, res *OAuthTokenResponseDTO, created *OAuthRefreshToken, subType string) {
		t.Helper()
		assert.NotEmpty(t, res.IDToken, "openid gets an ID token")
		assert.NotEmpty(t, res.RefreshToken, "offline_access gets a refresh token")
		assert.Equal(t, subType, tokenSubType(t, res.AccessToken))
		require.NotNil(t, created)
		require.NotNil(t, created.SubjectType)
		assert.Equal(t, subType, *created.SubjectType)
		assert.Nil(t, created.UserSessionUUID)
	}

	t.Run("device", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectDeviceClientLookup(mock)
		var created *OAuthRefreshToken
		svc := &oauthDeviceService{
			minter: jwt.Minter{},
			db:     db, clientRepo: &mockClientRepo{},
			deviceCodeRepo: &mockOAuthDeviceCodeRepo{findByDeviceCodeHashFn: func(string) (*OAuthDeviceCode, error) {
				return &OAuthDeviceCode{OAuthDeviceCodeID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid offline_access"), Status: DeviceCodeStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: users, userIdentityRepo: reachableIdentity(), refreshTokenRepo: capture(&created),
			authEventService: &mockAuthEventService{},
		}
		res, oerr := svc.ExchangeToken(ctx, OAuthDeviceTokenRequestDTO{DeviceCode: "x"}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		check(t, res, created, subjectTypeDevice)
	})

	t.Run("ciba", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		var created *OAuthRefreshToken
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db, clientRepo: &mockClientRepo{},
			cibaRepo: &mockOAuthCIBARepo{findCIBAReqByHashFn: func(string) (*OAuthCIBARequest, error) {
				return &OAuthCIBARequest{OAuthCIBARRequestID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid offline_access"), Status: CIBAStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: users, userIdentityRepo: reachableIdentity(), refreshTokenRepo: capture(&created),
			authEventService: &mockAuthEventService{},
		}
		res, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "x"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		check(t, res, created, subjectTypeCIBA)
	})

	t.Run("refresh of a device family keeps sub_type", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		mock.ExpectBegin()
		mock.ExpectCommit()
		var created *OAuthRefreshToken
		rt := capture(&created)
		rt.findByTokenHashFn = func(string) (*OAuthRefreshToken, error) {
			return &OAuthRefreshToken{OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
				Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Hour),
				SubjectType: ptr.Ptr(subjectTypeDevice), ACR: "1"}, nil
		}
		rt.revokeByIDFn = func(int64) error { return nil }
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, rt, users, reachableIdentity(), &mockAuthEventService{})

		res, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{GrantType: "refresh_token", RefreshToken: "raw"}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		assert.Equal(t, subjectTypeDevice, tokenSubType(t, res.AccessToken))
		require.NotNil(t, created)
		require.NotNil(t, created.SubjectType)
		assert.Equal(t, subjectTypeDevice, *created.SubjectType)
	})
}
