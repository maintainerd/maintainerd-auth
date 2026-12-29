package oauth

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
)

func TestOAuthServiceConstructors(t *testing.T) {
	db, _ := newMockDB(t)

	assert.IsType(t, &oauthCIBAService{}, NewOAuthCIBAService(db, nil, &mockClientRepo{}, nil, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockUserIdentityRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil, nil))
	assert.IsType(t, &oauthDeviceService{}, NewOAuthDeviceService(db, nil, &mockClientRepo{}, nil, &mockOAuthDeviceCodeRepo{}, &mockUserRepo{}, &mockUserIdentityRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil, nil))
	assert.IsType(t, &oauthPARService{}, NewOAuthPARService(db, nil, &mockClientRepo{}, nil, &mockClientURIRepo{}, &mockOAuthPARRepo{}, &mockAuthEventService{}, nil))
	assert.IsType(t, &oauthRegisterService{}, NewOAuthRegisterService(db, &mockClientRepo{}, &mockClientURIRepo{}, &mockTenantRepo{}, &mockAuthEventService{}))
	assert.IsType(t, &oauthSessionService{}, NewOAuthSessionService(OAuthSessionServiceDeps{DB: db, ClientRepo: &mockClientRepo{}, UserRepo: &mockUserRepo{}, RefreshTokenRepo: &mockOAuthRefreshTokenRepo{}, AuthEventService: &mockAuthEventService{}}))
	assert.IsType(t, &oauthTokenExchangeService{}, NewOAuthTokenExchangeService(db, &mockClientRepo{}, nil, &mockUserRepo{}, nil, &mockAuthEventService{}, nil, nil, jwt.Minter{}, nil, nil))
}
