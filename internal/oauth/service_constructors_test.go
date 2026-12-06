package oauth

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
)

func TestOAuthServiceConstructors(t *testing.T) {
	db, _ := newMockDB(t)

	assert.IsType(t, &oauthCIBAService{}, NewOAuthCIBAService(db, nil, &mockClientRepo{}, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockUserIdentityRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil, nil))
	assert.IsType(t, &oauthDeviceService{}, NewOAuthDeviceService(db, nil, &mockClientRepo{}, &mockOAuthDeviceCodeRepo{}, &mockUserRepo{}, &mockUserIdentityRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil, nil))
	assert.IsType(t, &oauthPARService{}, NewOAuthPARService(db, nil, &mockClientRepo{}, &mockClientURIRepo{}, &mockOAuthPARRepo{}, &mockAuthEventService{}, nil))
	assert.IsType(t, &oauthRegisterService{}, NewOAuthRegisterService(db, &mockClientRepo{}, &mockClientURIRepo{}, &mockTenantRepo{}, &mockAuthEventService{}))
	assert.IsType(t, &oauthSessionService{}, NewOAuthSessionService(db, &mockClientRepo{}, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{}, nil))
	assert.IsType(t, &oauthTokenExchangeService{}, NewOAuthTokenExchangeService(db, &mockClientRepo{}, &mockUserRepo{}, &mockAuthEventService{}, nil, nil, jwt.Minter{}, nil, nil))
}
