package tenant

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
)

// UIX-099: a tenant's details carry its own console and login URLs, so root IT
// reaches another tenant through the listing instead of a console switcher.
func TestToTenantResponseDTO_URLs(t *testing.T) {
	origC, origI := config.AppFrontendConsoleHostname, config.AppFrontendIdentityHostname
	config.AppFrontendConsoleHostname = "console.auth.example.com"
	config.AppFrontendIdentityHostname = "identity.auth.example.com"
	t.Cleanup(func() {
		config.AppFrontendConsoleHostname, config.AppFrontendIdentityHostname = origC, origI
	})

	t.Run("regular tenant is served from its subdomain", func(t *testing.T) {
		dto := toTenantResponseDTO(TenantServiceDataResult{Name: "acme"})
		assert.Equal(t, "https://acme.console.auth.example.com", dto.ConsoleURL)
		assert.Equal(t, "https://acme.identity.auth.example.com", dto.IdentityURL)
	})
	t.Run("root tenant uses the bare hosts", func(t *testing.T) {
		dto := toTenantResponseDTO(TenantServiceDataResult{Name: "system", IsSystem: true})
		assert.Equal(t, "https://console.auth.example.com", dto.ConsoleURL)
		assert.Equal(t, "https://identity.auth.example.com", dto.IdentityURL)
	})
}
