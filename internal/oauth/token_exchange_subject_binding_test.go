package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-019: any same-tenant access token was exchangeable by any client holding
// the grant, and the result got a full new TTL.
func TestTokenExchange_SubjectTokenMustBeTheRequesters(t *testing.T) {
	ctx := context.Background()

	t.Run("a token issued to and addressed to another client is refused", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		other, err := jwt.GenerateAccessTokenWithOptionsContext(ctx, "user-sub", "openid",
			"https://auth.example.com", "other-client", "other-client", testExchangeRealm, nil)
		require.NoError(t, err)

		_, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(ctx, OAuthTokenExchangeRequestDTO{
			SubjectToken: other, SubjectTokenType: tokenTypeAccessToken,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("the exchanged token never outlives the subject token", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		subject := exchangeSubjectToken(t, &jwt.AccessTokenOptions{AccessTokenTTL: time.Minute})
		subjectClaims, err := jwt.ValidateTokenWithContext(context.Background(), subject)
		require.NoError(t, err)

		res, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(ctx, OAuthTokenExchangeRequestDTO{
			SubjectToken: subject, SubjectTokenType: tokenTypeAccessToken,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		claims, err := jwt.ValidateTokenWithContext(context.Background(), res.AccessToken)
		require.NoError(t, err)
		assert.LessOrEqual(t, claims["exp"].(float64), subjectClaims["exp"].(float64))
		assert.LessOrEqual(t, res.ExpiresIn, int64(60))
	})
}

// OAU-019: the exchange audit row names the subject's user and client and the
// issued token's jti.
func TestTokenExchange_AuditRecordsSubject(t *testing.T) {
	initTestJWTKeysService(t)
	svc := &oauthTokenExchangeService{
		clientRepo: &mockClientRepo{findByIdentifierFn: func(id string) (*Client, error) {
			return &Client{ClientID: 7, TenantID: 1}, nil
		}},
		userRepo: &mockUserRepo{findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
			assert.Equal(t, "user-sub", sub)
			assert.Equal(t, "web-app", clientID)
			return &User{UserID: 42}, nil
		}},
	}
	record := &OAuthTokenExchange{TenantID: 1}
	svc.fillExchangeSubject(context.Background(), record, map[string]any{"client_id": "web-app"}, "user-sub")
	require.NotNil(t, record.SubjectClientID)
	require.NotNil(t, record.SubjectUserID)
	assert.Equal(t, int64(7), *record.SubjectClientID)
	assert.Equal(t, int64(42), *record.SubjectUserID)

	token, err := jwt.GenerateAccessTokenWithOptionsContext(context.Background(), "user-sub", "openid",
		"https://auth.example.com", "web-app", "web-app", testExchangeRealm, nil)
	require.NoError(t, err)
	claims, err := jwt.ValidateTokenWithContext(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, claims["jti"], tokenJTI(token))
}
