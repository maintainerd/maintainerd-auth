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
		subjectClaims, err := jwt.ValidateToken(subject)
		require.NoError(t, err)

		res, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(ctx, OAuthTokenExchangeRequestDTO{
			SubjectToken: subject, SubjectTokenType: tokenTypeAccessToken,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.Nil(t, oerr)
		claims, err := jwt.ValidateToken(res.AccessToken)
		require.NoError(t, err)
		assert.LessOrEqual(t, claims["exp"].(float64), subjectClaims["exp"].(float64))
		assert.LessOrEqual(t, res.ExpiresIn, int64(60))
	})
}
