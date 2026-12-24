//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// hostedLoginToken signs in with cookie delivery, as the identity app does,
// and returns the session's access token: the first-party token the
// self-service surface accepts.
func hostedLoginToken(t *testing.T, clientID, username, password string) string {
	t.Helper()
	ctx := context.Background()
	if keys, err := env.Redis.Keys(ctx, "rl:ip:*").Result(); err == nil && len(keys) > 0 {
		require.NoError(t, env.Redis.Del(ctx, keys...).Err())
	}
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req, err := http.NewRequest(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(clientID), bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Token-Delivery", "cookie")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	for _, c := range res.Cookies() {
		if c.Name == "__Host-access_token" {
			return c.Value
		}
	}
	t.Fatal("login delivered no session cookie")
	return ""
}

// serveHostedLoginOnAPISite places the seeded hosted-login client on the API's
// own site (127.0.0.1), as the e2e suite does, so its session is first-party
// to the account surface. The original domain and redirect URIs come back in
// t.Cleanup, so later tests in the package see the seeded client.
func serveHostedLoginOnAPISite(t *testing.T) {
	t.Helper()
	var client struct {
		ClientID int64
		Domain   *string
	}
	require.NoError(t, env.DB.Raw(`SELECT c.client_id, c.domain FROM clients c JOIN tenants t ON t.tenant_id = c.tenant_id
		WHERE t.is_system AND c.is_system AND c.name = ?`,
		shared.SystemClientNameAuthIdentity).Scan(&client).Error)
	require.NotZero(t, client.ClientID)
	var uris []struct {
		ClientURIID int64 `gorm:"column:client_uri_id"`
		URI         string
	}
	require.NoError(t, env.DB.Raw(`SELECT client_uri_id, uri FROM client_uris WHERE type = 'redirect_uri' AND client_id = ?`,
		client.ClientID).Scan(&uris).Error)

	t.Cleanup(func() {
		assert.NoError(t, env.DB.Exec(`UPDATE clients SET domain = ? WHERE client_id = ?`, client.Domain, client.ClientID).Error)
		for _, u := range uris {
			assert.NoError(t, env.DB.Exec(`UPDATE client_uris SET uri = ? WHERE client_uri_id = ?`, u.URI, u.ClientURIID).Error)
		}
	})
	require.NoError(t, env.DB.Exec(`UPDATE clients SET domain = '127.0.0.1' WHERE client_id = ?`, client.ClientID).Error)
	require.NoError(t, env.DB.Exec(`UPDATE client_uris SET uri = 'https://127.0.0.1/callback' WHERE type = 'redirect_uri' AND client_id = ?`,
		client.ClientID).Error)
}

// requestDeletion signs username in on the hosted login and calls DELETE
// /account on the public listener; it returns the scheduled erasure time.
func requestDeletion(t *testing.T, identityClient, username, password string) time.Time {
	t.Helper()
	token := hostedLoginToken(t, identityClient, username, password)

	status, body, err := harness.Do(http.MethodDelete, env.Public.URL+"/api/v1/account/", token, map[string]string{"current_password": "wrong-password"})
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, status, "a wrong password schedules nothing: %s", body)

	status, body, err = harness.Do(http.MethodDelete, env.Public.URL+"/api/v1/account/", token, map[string]string{"current_password": password})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var res struct {
		ScheduledFor time.Time `json:"scheduled_for"`
		Erased       bool      `json:"erased"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &res))
	require.False(t, res.Erased)

	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, userinfoStatus(t, token),
		"the deletion revokes the live session")
	_, err = env.Login(identityClient, username, password)
	assert.Error(t, err, "a pending-deletion account cannot sign in")
	return res.ScheduledFor
}

// TestAccountDeletion_RequestCancelAndErase (D1): DELETE /account disables the
// account and files a pending erasure 14 days out (the default grace); the
// emailed link cancels it once; a second request that is left to run is
// erased by the worker only when due.
func TestAccountDeletion_RequestCancelAndErase(t *testing.T) {
	_, op := operator(t)
	var identityClient string
	require.NoError(t, env.DB.Raw(`SELECT c.identifier FROM clients c JOIN tenants t ON t.tenant_id = c.tenant_id
		WHERE t.is_system AND c.is_system AND c.name = ?`,
		shared.SystemClientNameAuthIdentity).Scan(&identityClient).Error)
	require.NotEmpty(t, identityClient)
	serveHostedLoginOnAPISite(t)

	username := fmt.Sprintf("delete-me-%d", time.Now().UnixNano())
	userUUID, password := createUser(t, op, username)

	scheduled := requestDeletion(t, identityClient, username, password)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 14), scheduled, time.Hour)

	var row struct {
		Status               string
		DeletionScheduledFor *time.Time
		Requests             int64
	}
	require.NoError(t, env.DB.Raw(`SELECT u.status, u.deletion_scheduled_for,
		(SELECT count(*) FROM data_erasure_requests r WHERE r.user_id = u.user_id AND r.status = 'pending') AS requests
		FROM users u WHERE u.user_uuid = ?`, userUUID).Scan(&row).Error)
	assert.Equal(t, shared.StatusInactive, row.Status)
	require.NotNil(t, row.DeletionScheduledFor)
	assert.EqualValues(t, 1, row.Requests)

	// The raw link only exists in the email; plant a known token in its row.
	const link = "integration-cancel-link"
	require.NoError(t, env.DB.Exec(`UPDATE user_tokens SET token = ? WHERE token_type = ? AND user_id = (SELECT user_id FROM users WHERE user_uuid = ?)`,
		crypto.HashAuthorizationCode(link), shared.TokenTypeAccountDeletionCancel, userUUID).Error)

	t.Run("cancel with the emailed link", func(t *testing.T) {
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/account/deletion/cancel", "", map[string]string{"token": link})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))

		status, _, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/account/deletion/cancel", "", map[string]string{"token": link})
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, status, "the link is single-use")

		_, err = env.Login(identityClient, username, password)
		require.NoError(t, err, "a cancelled deletion restores sign-in")
		var cancelled int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM data_erasure_requests r JOIN users u ON u.user_id = r.user_id
			WHERE u.user_uuid = ? AND r.status = 'cancelled'`, userUUID).Scan(&cancelled).Error)
		assert.EqualValues(t, 1, cancelled)
	})

	t.Run("the worker erases only due requests", func(t *testing.T) {
		requestDeletion(t, identityClient, username, password)

		// Another account whose deletion is still inside its grace period.
		other := fmt.Sprintf("delete-later-%d", time.Now().UnixNano())
		otherUUID, otherPass := createUser(t, op, other)
		requestDeletion(t, identityClient, other, otherPass)

		// Bring only the first one's erasure due.
		require.NoError(t, env.DB.Exec(`UPDATE data_erasure_requests SET scheduled_at = now() - interval '1 minute'
			WHERE status = 'pending' AND user_id = (SELECT user_id FROM users WHERE user_uuid = ?)`, userUUID).Error)
		require.NoError(t, env.App.DataErasureService.ProcessPendingErasureRequests(context.Background()))

		var erased struct {
			Username             string
			DeletionScheduledFor *time.Time
			Completed            int64
		}
		require.NoError(t, env.DB.Raw(`SELECT u.username, u.deletion_scheduled_for,
			(SELECT count(*) FROM data_erasure_requests r WHERE r.user_id = u.user_id AND r.status = 'completed') AS completed
			FROM users u WHERE u.user_uuid = ?`, userUUID).Scan(&erased).Error)
		assert.NotEqual(t, username, erased.Username, "the due account is anonymized")
		assert.Nil(t, erased.DeletionScheduledFor)
		assert.EqualValues(t, 1, erased.Completed)

		var kept string
		require.NoError(t, env.DB.Raw(`SELECT username FROM users WHERE user_uuid = ?`, otherUUID).Scan(&kept).Error)
		assert.Equal(t, other, kept, "an account inside its grace period is not erased")

		var events int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM auth_events e JOIN users u ON u.user_id = e.target_user_id
			WHERE u.user_uuid = ? AND e.event_type IN ('user_deletion_requested', 'user_deletion_cancelled', 'user_erased')`,
			userUUID).Scan(&events).Error)
		assert.GreaterOrEqual(t, events, int64(4), "request, cancel, request and erase are each recorded")
	})
}
