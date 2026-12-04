//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestResetPasswordContext_ReadsWithoutSpending (UIX-113): the reset form asks
// which account a live link resets. On the real database the read names the
// account and leaves the token usable; a spent, expired or unknown token gets
// one identical answer.
func TestResetPasswordContext_ReadsWithoutSpending(t *testing.T) {
	admin, op := operator(t)
	username := fmt.Sprintf("reset-ctx-%d", time.Now().UnixNano())
	userUUID, _ := createUser(t, op, username)

	plant := func(expires time.Time) string {
		raw := uuid.NewString() + uuid.NewString()
		require.NoError(t, env.DB.Exec(`INSERT INTO user_tokens (user_token_uuid, user_id, token_type, token, expires_at)
			SELECT ?, user_id, ?, ?, ? FROM users WHERE user_uuid = ?`,
			uuid.New(), shared.TokenTypePasswordReset, crypto.HashAuthorizationCode(raw), expires, userUUID).Error)
		return raw
	}
	signer, err := signedurl.NewSigner(config.HMACSecretKey)
	require.NoError(t, err)
	call := func(path, raw string, body any) (int, []byte) {
		t.Helper()
		// The credential routes share a 10/min per-IP budget; this test is not about it.
		if keys, err := env.Redis.Keys(context.Background(), "rl:ip:*").Result(); err == nil && len(keys) > 0 {
			_ = env.Redis.Del(context.Background(), keys...).Err()
		}
		link, err := signer.GenerateSignedURL(signedurl.PurposeResetPassword, "https://identity.test/reset-password",
			map[string]string{"client_id": admin.ConsoleClientID, "token": raw}, 10*time.Minute)
		require.NoError(t, err)
		u, err := url.Parse(link)
		require.NoError(t, err)
		status, out, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1"+path+"?"+u.RawQuery, "", body)
		require.NoError(t, err)
		return status, out
	}

	raw := plant(time.Now().Add(10 * time.Minute))
	for range 2 {
		status, body := call("/reset-password/context", raw, map[string]any{})
		require.Equal(t, http.StatusOK, status, string(body))
		var got struct {
			Username string `json:"username"`
			Email    string `json:"email"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &got))
		assert.Equal(t, username, got.Username)
		assert.Equal(t, username+"@integration.test", got.Email)
	}
	var revoked bool
	require.NoError(t, env.DB.Raw(`SELECT is_revoked FROM user_tokens WHERE token = ?`, crypto.HashAuthorizationCode(raw)).Scan(&revoked).Error)
	assert.False(t, revoked, "reading the context must not spend the token")

	status, body := call("/reset-password", raw, map[string]string{"new_password": "Reset-Ctx-Passw0rd!-91"})
	require.Equal(t, http.StatusOK, status, "the link still resets after two reads: %s", body)

	spentStatus, spent := call("/reset-password/context", raw, map[string]any{})
	expiredStatus, expired := call("/reset-password/context", plant(time.Now().Add(-time.Minute)), map[string]any{})
	unknownStatus, unknown := call("/reset-password/context", uuid.NewString(), map[string]any{})
	for _, s := range []int{spentStatus, expiredStatus, unknownStatus} {
		assert.Equal(t, http.StatusUnauthorized, s)
	}
	assert.Contains(t, string(spent), "Invalid or expired reset link")
	assert.Equal(t, string(spent), string(expired), "byte-identical answers")
	assert.Equal(t, string(spent), string(unknown), "byte-identical answers")
	assert.NotContains(t, string(spent), username)
}
