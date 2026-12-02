package security

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// PLT-025: once config.Init has run, CAPTCHA_SECRET comes from the configured
// secret provider (config.CaptchaSecret), not straight from the environment.
func TestVerifyCaptcha_UsesProviderLoadedSecret(t *testing.T) {
	origLoaded, origSecret := config.SecretsLoaded, config.CaptchaSecret
	t.Cleanup(func() { config.SecretsLoaded, config.CaptchaSecret = origLoaded, origSecret })
	t.Setenv("CAPTCHA_SECRET", "from-env")

	config.SecretsLoaded = true
	config.CaptchaSecret = "" // the provider has no captcha secret: captcha is off
	assert.NoError(t, VerifyCaptcha(context.Background(), "", "127.0.0.1"))

	config.CaptchaSecret = "from-provider"
	assert.Error(t, VerifyCaptcha(context.Background(), "", "127.0.0.1"), "a configured secret requires a token")
}
