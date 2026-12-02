package oauth

import (
	"context"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-032: a plain OAuth grant (no openid scope) must get no ID token, so the
// user's profile claims are not handed to a client that never asked for them.
func TestGenerateTokens_IDTokenOnlyForOpenID(t *testing.T) {
	initTestJWTKeysService(t)
	client := &Client{ClientID: 10, TenantID: 1, Identifier: ptr.Ptr("my-client")}
	user := &User{UserUUID: uuid.New(), Email: "a@b.com"}
	svc := &oauthTokenService{minter: jwt.Minter{}}

	plain, oerr := svc.generateTokens(context.Background(), "sub", user, client, "api:read", nil, "", false, nil, "", nil)
	require.Nil(t, oerr)
	assert.NotEmpty(t, plain.AccessToken)
	assert.Empty(t, plain.IDToken)

	oidc, oerr := svc.generateTokens(context.Background(), "sub", user, client, "openid api:read", nil, "", false, nil, "", nil)
	require.Nil(t, oerr)
	assert.NotEmpty(t, oidc.IDToken)
}
