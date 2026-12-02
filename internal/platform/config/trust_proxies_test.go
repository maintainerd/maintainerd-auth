package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-005: TRUST_ALL_PROXIES lets any caller choose its client IP; production
// refuses to start with it.
func TestCheckTrustAllProxies(t *testing.T) {
	assert.Error(t, checkTrustAllProxies("production", "true"))
	assert.Error(t, checkTrustAllProxies("production", " TRUE "))
	assert.NoError(t, checkTrustAllProxies("production", ""))
	assert.NoError(t, checkTrustAllProxies("development", "true"))
}
