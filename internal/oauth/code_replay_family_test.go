package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-036: replaying a used code revoked EVERY refresh token of the user on
// that client (a sign-out-everywhere lever), not the family the code minted.
func TestCodeReplay_RevokesOnlyTheFamilyTheCodeMinted(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	store := newFakeTokenStore()
	family := uuid.New()
	codeHash := crypto.HashAuthorizationCode("code123")

	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	refresh := &mockOAuthRefreshTokenRepo{}
	svc := newOAuthTokenSvc(db, &mockClientRepo{},
		&mockOAuthAuthCodeRepo{findByCodeHashFn: func(string) (*OAuthAuthorizationCode, error) {
			return &OAuthAuthorizationCode{ClientID: 10, UserID: 1, TenantID: 1, Used: true,
				RedirectURI: "https://example.com/callback", ExpiresAt: time.Now().Add(time.Minute)}, nil
		}},
		refresh, &mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{}).(*oauthTokenService)
	svc.jtiDenylist = store
	issued, err := jwt.GenerateAccessTokenWithContext(ctx, "user-1", "openid", "https://auth.example.com", "my-client", "my-client", "provider-1")
	require.NoError(t, err)
	svc.rememberTokenIssuedFromCode(ctx, codeHash, issued, family)

	_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
		GrantType: "authorization_code", Code: "code123", RedirectURI: "https://example.com/callback", CodeVerifier: "v",
	}, OAuthClientCredentials{ClientID: "my-client"})
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.Equal(t, []uuid.UUID{family}, refresh.revokedFamilies)
	assert.Empty(t, refresh.revokedUserClient, "other refresh families of the user stay valid")
}
