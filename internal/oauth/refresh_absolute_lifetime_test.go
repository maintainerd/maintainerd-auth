package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-026: every rotation used to set ExpiresAt = now + refresh TTL, so a family
// refreshed at least once per TTL lived forever. The family now carries an
// absolute expiry, from the session policy's absolute timeout, that rotation
// can never extend.

func TestRefreshFamily_AbsoluteLifetime(t *testing.T) {
	ctx := context.Background()

	t.Run("a new family is capped at the absolute timeout", func(t *testing.T) {
		initTestJWTKeysService(t)
		var created *OAuthRefreshToken
		svc := &oauthTokenService{minter: jwt.Minter{}, refreshTokenRepo: &mockOAuthRefreshTokenRepo{createFn: func(e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
			created = e
			return e, nil
		}}}
		client := &Client{ClientID: 10, TenantID: 1, Identifier: ptr.Ptr("my-client")}

		_, oerr := svc.generateTokens(ctx, "sub", &User{UserID: 1, UserUUID: uuid.New()}, client, "openid offline_access", nil, "", true, nil, "", nil)
		require.Nil(t, oerr)
		require.NotNil(t, created)
		require.NotNil(t, created.AbsoluteExpiresAt)
		abs := time.Duration(oauthEffectiveSessionPolicy(ctx, nil, client).AbsoluteTimeoutSeconds) * time.Second
		assert.WithinDuration(t, time.Now().Add(abs), *created.AbsoluteExpiresAt, 5*time.Second)
		assert.False(t, created.ExpiresAt.After(*created.AbsoluteExpiresAt))
	})

	t.Run("rotation never extends past the family's absolute expiry", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		mock.ExpectBegin()
		mock.ExpectCommit()
		absolute := time.Now().Add(time.Hour)
		var created *OAuthRefreshToken
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthRefreshTokenRepo{
				findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
					return &OAuthRefreshToken{OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
						Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Minute),
						AbsoluteExpiresAt: &absolute}, nil
				},
				revokeByIDFn: func(int64) error { return nil },
				createFn: func(e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
					created = e
					return e, nil
				},
			},
			&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) { return &User{UserID: 1, UserUUID: uuid.New()}, nil }},
			reachableIdentity(), &mockAuthEventService{})

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{GrantType: "refresh_token", RefreshToken: "raw"}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		require.NotNil(t, created)
		assert.True(t, created.ExpiresAt.Equal(absolute), "successor expires with the family, not now + TTL")
		require.NotNil(t, created.AbsoluteExpiresAt)
		assert.True(t, created.AbsoluteExpiresAt.Equal(absolute))
	})
}
