//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAtRest_ProviderSecretsAreEncryptedInTheirRows (TST-025 case 1, the rest):
// a webhook signing secret, the SMTP password, the SMS auth token and an
// upstream IdP client secret, each written through the real API, sit in their
// row as an at-rest envelope under the current key id, bound to the tenant,
// and are never returned on read.
func TestAtRest_ProviderSecretsAreEncryptedInTheirRows(t *testing.T) {
	admin, op := operator(t)
	tenant := admin.TenantID
	n := time.Now().UnixNano() % 1_000_000_000
	neverOnRead := func(t *testing.T, path string, values ...string) {
		t.Helper()
		status, body, err := harness.Do(http.MethodGet, env.Internal.URL+path, op, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		for _, v := range values {
			assert.NotContains(t, string(body), v, path)
		}
	}
	boundToTenant := func(t *testing.T, raw, purpose string) {
		t.Helper()
		_, err := crypto.DecryptAtRest(raw, crypto.AtRestContext(purpose, tenant+1))
		assert.Error(t, err, "the envelope must not open under another tenant's context")
	}

	t.Run("webhook signing secret", func(t *testing.T) {
		status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/webhook-endpoints/", op, map[string]any{
			"url": "https://93.184.216.34/hook", "subscribe_all": true, "status": "inactive",
		})
		require.NoError(t, err)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
		var out map[string]any
		require.NoError(t, json.Unmarshal(unwrap(body), &out))
		id, _ := out["webhook_endpoint_id"].(string)
		secret, _ := out["signing_secret"].(string)
		require.NotEmpty(t, id, string(body))
		require.NotEmpty(t, secret, "the signing secret is shown once at creation: %s", body)
		raw := scalar(t, `SELECT secret_encrypted FROM webhook_endpoints WHERE webhook_endpoint_uuid = ?`, id)
		requireEncryptedAtRest(t, raw, secret, crypto.AtRestContext(crypto.PurposeWebhookSecret, tenant))
		boundToTenant(t, raw, crypto.PurposeWebhookSecret)
		neverOnRead(t, "/api/v1/webhook-endpoints/"+id, secret, raw)
		neverOnRead(t, "/api/v1/webhook-endpoints/", secret, raw)
	})

	t.Run("SMTP password", func(t *testing.T) {
		password := fmt.Sprintf("smtp-pass-%d-Zq9", n)
		status, body, err := harness.Do(http.MethodPut, env.Internal.URL+"/api/v1/email-config/", op, map[string]any{
			"provider": "smtp", "host": "smtp.example.com", "port": 587, "username": "mailer", "password": password,
			"from_address": "noreply@example.com", "from_name": "Auth", "encryption": "tls",
		})
		require.NoError(t, err)
		require.Less(t, status, 300, string(body))
		raw := scalar(t, `SELECT password_encrypted FROM email_config WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 1`, tenant)
		requireEncryptedAtRest(t, raw, password, crypto.AtRestContext(crypto.PurposeEmailPassword, tenant))
		boundToTenant(t, raw, crypto.PurposeEmailPassword)
		assert.NotContains(t, string(body), password, "not echoed by the update")
		neverOnRead(t, "/api/v1/email-config/", password, raw)
	})

	t.Run("SMS auth token", func(t *testing.T) {
		token := fmt.Sprintf("sms-token-%d-Kp4", n)
		status, body, err := harness.Do(http.MethodPut, env.Internal.URL+"/api/v1/sms-config/", op, map[string]any{
			"provider": "twilio", "account_sid": "AC00000000000000000000000000000000", "auth_token": token, "from_number": "+15005550006",
		})
		require.NoError(t, err)
		require.Less(t, status, 300, string(body))
		raw := scalar(t, `SELECT auth_token_encrypted FROM sms_config WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 1`, tenant)
		requireEncryptedAtRest(t, raw, token, crypto.AtRestContext(crypto.PurposeSMSAuthToken, tenant))
		boundToTenant(t, raw, crypto.PurposeSMSAuthToken)
		assert.NotContains(t, string(body), token, "not echoed by the update")
		neverOnRead(t, "/api/v1/sms-config/", token, raw)
	})

	t.Run("upstream IdP client secret", func(t *testing.T) {
		secret := fmt.Sprintf("idp-secret-%d-Wm2", n)
		status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/identity_providers/", op, map[string]any{
			"name": fmt.Sprintf("google-%d", n), "display_name": "Google sign-in", "provider": "google", "provider_type": "social",
			"issuer": "https://accounts.google.com", "provider_client_id": "client-123.apps.example",
			"provider_client_secret": secret, "status": "inactive",
		})
		require.NoError(t, err)
		require.Less(t, status, 300, string(body))
		assert.NotContains(t, string(body), secret, "not echoed by the create")
		var out map[string]any
		require.NoError(t, json.Unmarshal(unwrap(body), &out))
		id, _ := out["identity_provider_id"].(string)
		require.NotEmpty(t, id, string(body))
		raw := scalar(t, `SELECT provider_client_secret_encrypted FROM identity_providers WHERE identity_provider_uuid = ?`, id)
		requireEncryptedAtRest(t, raw, secret, crypto.AtRestContext(crypto.PurposeIdPClientSecret, tenant))
		boundToTenant(t, raw, crypto.PurposeIdPClientSecret)
		neverOnRead(t, "/api/v1/identity_providers/"+id, secret, raw)
	})
}
