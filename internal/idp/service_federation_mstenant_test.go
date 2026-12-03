package idp

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

// IDP-007: a Microsoft common/organizations authority admits any Entra tenant
// unless the provider sets allowed_tenant_ids; then only those ("*" = any).
func TestCheckMicrosoftTenantAllowed(t *testing.T) {
	const tidA = "11111111-1111-1111-1111-111111111111"
	const tidB = "22222222-2222-2222-2222-222222222222"
	provider := func(issuer, cfg string) *IdentityProvider {
		return &IdentityProvider{Provider: shared.IDPProviderMicrosoft, Issuer: &issuer, Config: datatypes.JSON(cfg)}
	}
	common := "https://login.microsoftonline.com/common/v2.0"
	claims := map[string]any{"tid": tidB}

	assert.NoError(t, checkMicrosoftTenantAllowed(provider(common, `{}`), claims), "no list admits any tenant")
	assert.Error(t, checkMicrosoftTenantAllowed(provider(common, `{"allowed_tenant_ids":["`+tidA+`"]}`), claims), "unlisted tenant")
	assert.NoError(t, checkMicrosoftTenantAllowed(provider(common, `{"allowed_tenant_ids":["`+tidA+`","`+tidB+`"]}`), claims))
	assert.NoError(t, checkMicrosoftTenantAllowed(provider(common, `{"allowed_tenant_ids":["*"]}`), claims))
	assert.Error(t, checkMicrosoftTenantAllowed(provider(common, `{"allowed_tenant_ids":["`+tidA+`"]}`), map[string]any{}), "no tid")
	single := "https://login.microsoftonline.com/" + tidA + "/v2.0"
	assert.NoError(t, checkMicrosoftTenantAllowed(provider(single, `{}`), claims), "a single-tenant issuer is pinned by iss already")
}

func TestValidateExternalProviderConfig_AllowedTenantIDs(t *testing.T) {
	ms := validateExternalProviderConfig(shared.IDPProviderMicrosoft, false)
	assert.NoError(t, ms(map[string]any{"allowed_tenant_ids": []string{"*", "11111111-1111-1111-1111-111111111111"}}))
	assert.Error(t, ms(map[string]any{"allowed_tenant_ids": []string{"not-a-guid"}}))
	assert.Error(t, validateExternalProviderConfig(shared.IDPProviderGoogle, false)(map[string]any{"allowed_tenant_ids": []string{"*"}}))
}
