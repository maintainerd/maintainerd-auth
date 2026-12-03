package idp

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// mfaModeSettings serves a tenant security setting with the given MFA mode.
type mfaModeSettings struct {
	secpolicy.SecuritySettingRepository
	mode string
}

func (m mfaModeSettings) FindByTenantID(int64) (*secpolicy.SecuritySetting, error) {
	return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(`{"mode":"` + m.mode + `"}`)}, nil
}

// OAU-006: federated sign-in mints an acr=1 session with no second factor, so a
// tenant that enforces MFA must not get one through it.
func TestFederationService_MFAEnforcedTenantRefusesFederatedLogin(t *testing.T) {
	assertMFARefusal := func(t *testing.T, err error) {
		t.Helper()
		var unauth *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauth)
		assert.Contains(t, err.Error(), "multi-factor")
	}

	t.Run("broker callback refuses before the upstream exchange", func(t *testing.T) {
		sessions := &mockSessionService{}
		svc := &federationService{
			idpRepo:             &mockIdentityProviderRepo{findByIDFn: func(any, ...string) (*IdentityProvider, error) { return activeOIDCProvider("idp-1"), nil }},
			securitySettingRepo: mfaModeSettings{mode: "enforced"},
			sessionService:      sessions,
		}
		resolved, err := svc.ResolveBrokerUser(context.Background(), 1, "code", "", "", "https://example.com/cb", 10)
		assertMFARefusal(t, err)
		assert.Nil(t, resolved)
	})

	t.Run("token-issuing paths (OAuth2 code, external token, SAML) mint nothing", func(t *testing.T) {
		svc := &federationService{securitySettingRepo: mfaModeSettings{mode: "enforced"}}
		resp, err := svc.generateTokens(context.Background(), &User{UserID: 1, UserUUID: uuid.New()}, federationClient(), "", "", true)
		assertMFARefusal(t, err)
		assert.Nil(t, resp)
	})

	t.Run("tenants without enforced MFA keep social login", func(t *testing.T) {
		for _, mode := range []string{"optional", "disabled"} {
			svc := &federationService{securitySettingRepo: mfaModeSettings{mode: mode}}
			assert.NoError(t, svc.refuseWhenMFAEnforced(1), mode)
		}
		assert.NoError(t, (&federationService{}).refuseWhenMFAEnforced(1), "no settings repo")
	})
}
