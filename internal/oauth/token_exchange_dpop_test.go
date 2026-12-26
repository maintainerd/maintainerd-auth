package oauth

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-038: token exchange turned a DPoP-bound subject token into a bearer one.
func TestTokenExchange_KeepsTheDPoPBinding(t *testing.T) {
	ctx := context.Background()
	exchange := func(t *testing.T, proofJKT string) (*OAuthTokenExchangeResponseDTO, string) {
		t.Helper()
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		subject := exchangeSubjectToken(t, &jwt.AccessTokenOptions{DPoPThumbprint: "jkt-1"})
		res, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(ctx, OAuthTokenExchangeRequestDTO{
			SubjectToken: subject, SubjectTokenType: tokenTypeAccessToken, DPoPThumbprint: proofJKT,
		}, OAuthClientCredentials{ClientID: "my-client"})
		if oerr != nil {
			return nil, oerr.Code
		}
		return res, ""
	}

	_, code := exchange(t, "")
	assert.Equal(t, "invalid_grant", code, "no proof")

	_, code = exchange(t, "other-key")
	assert.Equal(t, "invalid_grant", code, "proof over another key")

	res, code := exchange(t, "jkt-1")
	require.Empty(t, code)
	claims, err := jwt.ValidateTokenWithContext(context.Background(), res.AccessToken)
	require.NoError(t, err)
	cnf, _ := claims["cnf"].(map[string]any)
	assert.Equal(t, "jkt-1", cnf["jkt"])
	assert.Equal(t, "DPoP", res.TokenType)
}
