package jwt

import (
	"context"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// RFC 9068 §2.1: an access token says it is one in its header, so a verifier
// expecting an ID token (typ JWT) cannot be handed an access token, and back.
func TestAccessTokenHeaderTypIsAtJWT(t *testing.T) {
	initTestJWTKeys(t)
	header := func(tok string) map[string]any {
		parsed, _, err := jwtlib.NewParser().ParseUnverified(tok, jwtlib.MapClaims{})
		require.NoError(t, err)
		return parsed.Header
	}

	at, err := GenerateAccessToken("user-uuid", "openid", "https://auth.example.com", "api", "client-1", "provider-1")
	require.NoError(t, err)
	assert.Equal(t, "at+jwt", header(at)["typ"])

	id, err := GenerateIDTokenWithContext(context.Background(), "user-uuid", "https://auth.example.com", "client-1", "provider-1", nil, "", nil)
	require.NoError(t, err)
	assert.NotEqual(t, "at+jwt", header(id)["typ"])

	// TOK-008: logout tokens are explicitly typed too.
	lt, err := GenerateLogoutToken("https://auth.example.com", "client-1", "user-uuid", "sid-1")
	require.NoError(t, err)
	assert.Equal(t, "logout+jwt", header(lt)["typ"])
}
