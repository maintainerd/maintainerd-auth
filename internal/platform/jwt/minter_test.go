package jwt

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMinter_MintAccessToken(t *testing.T) {
	appDomain := "app.example.com"
	initTestJWTKeys(t)
	ctx := context.Background()

	mint := func(t *testing.T, req AccessTokenRequest) map[string]any {
		t.Helper()
		tok, err := Minter{}.MintAccessToken(ctx, req)
		require.NoError(t, err)
		claims, err := ValidateAccessTokenWithContext(ctx, tok)
		require.NoError(t, err)
		return claims
	}

	t.Run("no audience addresses the token to the client", func(t *testing.T) {
		claims := mint(t, AccessTokenRequest{Subject: "sub-1", Scope: "openid", ClientID: "app", ClientDomain: &appDomain, Realm: "acme"})
		assert.Equal(t, "app", claims["aud"])
		assert.Equal(t, "app", claims["client_id"])
		assert.Equal(t, "acme", claims["provider_id"])
		assert.Equal(t, "sub-1", claims["sub"])
		assert.Equal(t, "openid", claims["scope"])
	})

	t.Run("a verified API audience replaces the client", func(t *testing.T) {
		claims := mint(t, AccessTokenRequest{Subject: "sub-1", ClientID: "app", Audience: "https://api.example.com", Realm: "acme"})
		assert.Equal(t, "https://api.example.com", claims["aud"])
		assert.Equal(t, "app", claims["client_id"])
	})

	t.Run("the issuer is this server, never the client domain", func(t *testing.T) {
		claims := mint(t, AccessTokenRequest{Subject: "sub-1", ClientID: "app", ClientDomain: &appDomain, Realm: "acme"})
		assert.Equal(t, testIssuer, claims["iss"])
	})

	t.Run("options reach the token", func(t *testing.T) {
		claims := mint(t, AccessTokenRequest{Subject: "sub-1", ClientID: "app", Realm: "acme",
			Options: &AccessTokenOptions{SessionID: "sid-1", SigningAlgorithm: "PS256"}})
		assert.Equal(t, "sid-1", claims["sid"])
	})

	t.Run("tenant_id is the request's tenant, never an option or extra claim", func(t *testing.T) {
		claims := mint(t, AccessTokenRequest{Subject: "sub-1", ClientID: "app", Realm: "acme", TenantUUID: "tenant-uuid",
			Options: &AccessTokenOptions{TenantUUID: "other", ExtraClaims: map[string]any{"tenant_id": "forged"}}})
		assert.Equal(t, "tenant-uuid", claims["tenant_id"])
	})

	t.Run("an empty realm is refused", func(t *testing.T) {
		_, err := Minter{}.MintAccessToken(ctx, AccessTokenRequest{Subject: "sub-1", ClientID: "app"})
		assert.Error(t, err)
	})
}

func TestTokenRealm(t *testing.T) {
	assert.Equal(t, "acme", TokenRealm("acme", 7))
	assert.Equal(t, "tenant:7", TokenRealm("", 7))
	assert.Equal(t, "tenant:7", TokenRealm("  ", 7))
}
