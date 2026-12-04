package authn

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// ARC-020: registration decides "is a CAPTCHA provider configured" from the
// same secret the verifier uses. It used to read CAPTCHA_SECRET from the
// environment only, so with SECRET_PROVIDER=aws/gcp/vault the secret was
// loaded but registration saw no provider and skipped the tenant's CAPTCHA
// policy.
func TestCaptchaProviderConfigured_UsesTheLoadedSecret(t *testing.T) {
	origLoaded, origSecret := config.SecretsLoaded, config.CaptchaSecret
	t.Cleanup(func() { config.SecretsLoaded, config.CaptchaSecret = origLoaded, origSecret })
	t.Setenv("CAPTCHA_SECRET", "")

	config.SecretsLoaded = true
	config.CaptchaSecret = "from-provider"
	assert.True(t, captchaProviderConfigured(), "a secret from the provider is a configured provider")

	config.CaptchaSecret = ""
	t.Setenv("CAPTCHA_SECRET", "env-only")
	assert.False(t, captchaProviderConfigured(), "after Init the provider, not the raw env, is the source")
}
