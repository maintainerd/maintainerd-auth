//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// PLT-059: an explicit 0 is stored as 0, not as the column's default.
func TestExplicitZeroIsStored(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	errUndo := errors.New("undo")
	err = database.RunInTx(context.Background(), env.DB, func(ctx context.Context) error {
		tx := database.Conn(ctx, env.DB)
		ep := &webhook.WebhookEndpoint{TenantID: admin.TenantID, URL: "https://hook.example.com/zero", SecretEncrypted: "x", Status: "active", TimeoutSeconds: 5}
		require.NoError(t, tx.Create(ep).Error)
		h, err := webhook.NewDeliveryHistoryRepository(env.DB).Create(ctx, &webhook.DeliveryHistory{
			WebhookEndpointID: ep.WebhookEndpointID, EventID: uuid.New(), EventType: "user.created", TenantID: admin.TenantID, FinalStatus: "pending",
		})
		require.NoError(t, err)
		assert.Zero(t, h.AttemptCount, "a new delivery has made no attempt yet")

		require.NoError(t, tx.Exec("DELETE FROM sms_config WHERE tenant_id = ?", admin.TenantID).Error)
		sms := &notifier.SMSConfig{TenantID: admin.TenantID, Provider: "twilio", Status: "active"}
		require.NoError(t, tx.Create(sms).Error)
		var limit int
		require.NoError(t, tx.Raw("SELECT daily_send_limit FROM sms_config WHERE sms_config_id = ?", sms.SMSConfigID).Scan(&limit).Error)
		assert.Zero(t, limit, "no limit stays no limit")
		return errUndo
	})
	require.ErrorIs(t, err, errUndo)
}

// PLT-058: the sign-in page of a client with its own theme gets that theme.
func TestClientBrandingReachesTheSignInPage(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	var clientID string
	require.NoError(t, env.DB.Raw("SELECT identifier FROM clients WHERE tenant_id = ? AND name = 'auth-identity'", admin.TenantID).Scan(&clientID).Error)
	theme := &branding.Branding{TenantID: admin.TenantID, Name: "plt-058", CompanyName: "Shop of Wonders"}
	require.NoError(t, env.DB.Create(theme).Error)
	require.NoError(t, env.DB.Exec("UPDATE clients SET branding_id = ? WHERE identifier = ?", theme.BrandingID, clientID).Error)
	t.Cleanup(func() {
		env.DB.Exec("UPDATE clients SET branding_id = NULL WHERE identifier = ?", clientID)
		env.DB.Exec("DELETE FROM branding WHERE branding_id = ?", theme.BrandingID)
	})
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/tenant?domain=identity.integration.test&client_id="+url.QueryEscape(clientID), "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var got struct {
		Data tenant.TenantBootstrapResponseDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &got))
	require.NotNil(t, got.Data.Branding)
	assert.Equal(t, "Shop of Wonders", got.Data.Branding.CompanyName)
}
