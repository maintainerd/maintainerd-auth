//go:build integration

package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAtRest_KeyRotationKeepsOldRowsReadable (TST-025 case 2): after the app
// encryption key is rotated with the old key kept as decrypt-only, a webhook
// secret written under the old key still signs a real relay delivery, and a
// new secret is written under the new key id. With the old key dropped, the
// same delivery is dead-lettered as undecryptable instead of being sent
// unsigned. After a re-encryption (PLT-074) the old key is not needed anymore.
func TestAtRest_KeyRotationKeepsOldRowsReadable(t *testing.T) {
	admin, op := operator(t)
	oldKey, oldPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(oldKey); config.ReplaceAppEncryptionPreviousKeys(oldPrev) })

	// Written through the real API (inactive, so no event is sent to it).
	create := func() int64 {
		t.Helper()
		status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/webhook-endpoints/", op, map[string]any{
			"url": "https://93.184.216.34/rotation-hook", "subscribe_all": true, "status": "inactive",
		})
		require.NoError(t, err)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
		var out map[string]any
		require.NoError(t, json.Unmarshal(unwrap(body), &out))
		id, _ := out["webhook_endpoint_id"].(string)
		return scalarInt(t, `SELECT webhook_endpoint_id FROM webhook_endpoints WHERE webhook_endpoint_uuid = ?`, id)
	}
	deliver := func(endpointID int64) string {
		t.Helper()
		ev := &event.Outbox{EventID: uuid.New(), EventType: "user.created", TenantID: admin.TenantID, Payload: datatypes.JSON(`{}`), OccurredAt: time.Now()}
		require.NoError(t, env.DB.Create(ev).Error)
		var reason string
		require.Eventually(t, func() bool {
			_ = env.DB.Raw(`SELECT coalesce(error_reason, '') FROM webhook_delivery_history WHERE event_id = ? AND webhook_endpoint_id = ?`,
				ev.EventID, endpointID).Scan(&reason).Error
			return reason != ""
		}, 30*time.Second, 100*time.Millisecond, "the relay attempts the delivery")
		return reason
	}
	keyID := func(k []byte) string { s := sha256.Sum256(k); return hex.EncodeToString(s[:4]) }

	// The delivery target: an active endpoint whose secret is sealed under the
	// current (soon old) key; .invalid never resolves, so nothing is sent.
	sealed, err := crypto.EncryptAtRest("rotation-secret", crypto.AtRestContext(crypto.PurposeWebhookSecret, admin.TenantID))
	require.NoError(t, err)
	require.Contains(t, sealed, keyID(oldKey))
	target := &webhook.WebhookEndpoint{WebhookEndpointUUID: uuid.New(), TenantID: admin.TenantID, URL: "https://rotation.hook.invalid/x",
		SecretEncrypted: sealed, SubscribeAll: true, Status: "active", TimeoutSeconds: 1, Metadata: datatypes.JSON(`{}`)}
	require.NoError(t, env.DB.Create(target).Error)
	t.Cleanup(func() {
		env.DB.Exec(`UPDATE webhook_endpoints SET status = 'inactive' WHERE webhook_endpoint_id = ?`, target.WebhookEndpointID)
	})
	oldID := target.WebhookEndpointID

	newKey := []byte("rotated-at-rest-key-for-tst025!!")
	require.Len(t, newKey, 32)
	config.ReplaceAppEncryptionKey(newKey)
	config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKey})

	assert.NotContains(t, deliver(oldID), "signing secret could not be read", "an old-key secret still opens after rotation")
	raw := scalar(t, `SELECT secret_encrypted FROM webhook_endpoints WHERE webhook_endpoint_id = ?`, create())
	assert.Contains(t, raw, keyID(newKey), "new writes use the new key id")
	assert.NotContains(t, raw, keyID(oldKey))

	config.ReplaceAppEncryptionPreviousKeys(nil)
	assert.Contains(t, deliver(oldID), "signing secret could not be read", "without the retired key the delivery is dead-lettered, not sent unsigned")

	reencrypt := func(key, previous []byte) {
		config.ReplaceAppEncryptionKey(key)
		config.ReplaceAppEncryptionPreviousKeys([][]byte{previous})
		_, failed, err := runner.ReencryptSecrets(t.Context(), env.DB)
		require.NoError(t, err)
		require.Zero(t, failed)
		config.ReplaceAppEncryptionPreviousKeys(nil)
	}
	// The other tests share this database, so everything goes back afterwards.
	defer reencrypt(oldKey, newKey)
	reencrypt(newKey, oldKey)
	assert.NotContains(t, deliver(oldID), "signing secret could not be read", "re-encrypted, the secret opens without the old key")
}
