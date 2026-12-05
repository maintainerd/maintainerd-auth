package authn

import (
	"context"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
)

// AUN-011: a password + backup-code recovery login gets the tenant's session
// policy and acr 2 / amr pwd+mfa on both the session row and the tokens, like
// every other MFA-completed login.
func TestIssueRecoveryCodeSession_UsesTenantPolicyAndACR2(t *testing.T) {
	initTestJWTKeysService(t)

	var created *UserSession
	sessions := NewSessionService(nil, &mockUserSessionRepo{
		createFn: func(s *UserSession) error {
			s.UserSessionUUID = uuid.New()
			created = s
			return nil
		},
	})
	secRepo := &mockSecuritySettingRepo{
		findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
			return &secpolicy.SecuritySetting{SessionConfig: datatypes.JSON([]byte(`{"idle_timeout_minutes":7}`))}, nil
		},
	}
	user := &User{UserID: 42, UserUUID: uuid.New(), TenantID: 1, Status: shared.StatusActive}
	// No host-to-tenant resolver: recovery is keyed on client_id.
	svc := &loginService{
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			c := buildActiveClient()
			c.Tenant = &Tenant{TenantID: 1, Name: "acme"}
			return c, nil
		}},
		userRepo:             &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return user, nil }},
		userTokenRepo:        &mockUserTokenRepo{},
		userIdentityRepo:     &mockUserIdentityRepo{},
		identityProviderRepo: &mockIdentityProviderRepo{},
		authEventService:     &mockAuthEventService{},
		sessionService:       sessions,
		securitySettingRepo:  secRepo,
		minter:               jwt.Minter{},
	}

	res, err := svc.IssueRecoveryCodeSession(context.Background(), "sub-1", 42, "test-client")
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, "2", created.ACR)
	assert.Equal(t, []string{"pwd", "mfa"}, []string(created.AMR))
	assert.Equal(t, 7*60, created.IdleTimeoutSeconds, "tenant idle timeout applies")
	require.NotNil(t, res.SessionID)

	claims := jwtlib.MapClaims{}
	_, _, err = jwtlib.NewParser().ParseUnverified(res.AccessToken, claims)
	require.NoError(t, err)
	assert.Equal(t, "2", claims["acr"])
	// ARC-022: the standard tenant realm, so token exchange accepts it.
	assert.Equal(t, jwt.TokenRealm("acme", 1), claims["provider_id"])
	assert.Equal(t, *res.SessionID, claims["sid"])
}
