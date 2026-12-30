package oauth

import (
	"context"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-005: a code, refresh token, device code or CIBA request saved before an
// account was disabled, or before its session was revoked, must mint nothing.

func suspendedUserRepo() *mockUserRepo {
	return &mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com", Status: "suspended"}, nil
	}}
}

func reachableIdentity() *mockUserIdentityRepo {
	return &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
		return &UserIdentity{Sub: "sub-1"}, nil
	}}
}

func TestTokenGrants_RefuseInactiveUserOrEndedSession(t *testing.T) {
	ctx := context.Background()
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sid := uuid.New()
	codeRepo := func() *mockOAuthAuthCodeRepo {
		return &mockOAuthAuthCodeRepo{findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
			return &OAuthAuthorizationCode{
				OAuthAuthorizationCodeID: 1, ClientID: 10, UserID: 1, TenantID: 1,
				RedirectURI: "https://example.com/callback", Scope: parseScopeFields("openid offline_access"),
				CodeChallenge: crypto.ComputeS256Challenge(verifier), CodeChallengeMethod: "S256",
				ExpiresAt: time.Now().Add(time.Minute), UserSessionUUID: &sid,
			}, nil
		}}
	}
	codeReq := OAuthTokenRequestDTO{GrantType: "authorization_code", Code: "c", RedirectURI: "https://example.com/callback", CodeVerifier: verifier}

	t.Run("code grant for a suspended user", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, codeRepo(), &mockOAuthRefreshTokenRepo{},
			suspendedUserRepo(), reachableIdentity(), &mockAuthEventService{})

		_, oerr := svc.Exchange(ctx, codeReq, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("code grant whose session was revoked", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, codeRepo(), &mockOAuthRefreshTokenRepo{},
			&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Status: "active"}, nil
			}}, reachableIdentity(), &mockAuthEventService{})
		svc.SetSessionValidator(&fakeSessionValidator{err: apperror.NewUnauthorized("session has been revoked")})

		_, oerr := svc.Exchange(ctx, codeReq, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("refresh grant for a suspended user", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthRefreshTokenRepo{
				findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
					return &OAuthRefreshToken{OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
						Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Hour)}, nil
				},
				revokeByIDFn: func(int64) error { return nil },
			},
			suspendedUserRepo(), reachableIdentity(), &mockAuthEventService{})

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{GrantType: "refresh_token", RefreshToken: "raw"}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	userID := int64(1)
	client := func() *Client {
		return &Client{ClientUUID: uuid.New(), Identifier: ptr.Ptr("my-client"), IdentityProvider: &IdentityProvider{IdentityProviderUUID: uuid.New()}}
	}

	t.Run("device grant for a suspended user", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectDeviceClientLookup(mock)
		svc := &oauthDeviceService{
			minter: jwt.Minter{},
			db:     db, clientRepo: &mockClientRepo{},
			deviceCodeRepo: &mockOAuthDeviceCodeRepo{findByDeviceCodeHashFn: func(string) (*OAuthDeviceCode, error) {
				return &OAuthDeviceCode{OAuthDeviceCodeID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid"), Status: DeviceCodeStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: suspendedUserRepo(), userIdentityRepo: reachableIdentity(), authEventService: &mockAuthEventService{},
		}
		_, oerr := svc.ExchangeToken(ctx, OAuthDeviceTokenRequestDTO{DeviceCode: "x"}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("CIBA grant for a suspended user", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db, clientRepo: &mockClientRepo{},
			cibaRepo: &mockOAuthCIBARepo{findCIBAReqByHashFn: func(string) (*OAuthCIBARequest, error) {
				return &OAuthCIBARequest{OAuthCIBARRequestID: 1, ClientID: 10, TenantID: 1, UserID: &userID,
					Scope: parseScopeFields("openid"), Status: CIBAStatusApproved, Interval: 5,
					ExpiresAt: time.Now().Add(5 * time.Minute), Client: client()}, nil
			}},
			userRepo: suspendedUserRepo(), userIdentityRepo: reachableIdentity(), authEventService: &mockAuthEventService{},
		}
		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "x"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})
}
