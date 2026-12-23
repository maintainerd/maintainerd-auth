//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// enableSelfService turns on magic link and self-registration for the hosted
// login, restoring both afterwards, and drops cached client and settings rows.
func enableSelfService(t *testing.T) {
	t.Helper()
	identity := identityClientID(t)
	const sys = `(SELECT tenant_id FROM tenants WHERE is_system)`
	var before string
	require.NoError(t, env.DB.Raw(`SELECT registration_config::text FROM security_settings WHERE tenant_id = `+sys).Scan(&before).Error)
	require.NoError(t, env.DB.Exec(`UPDATE clients SET allow_magic_link = true, allow_registration = true WHERE identifier = ?`, identity).Error)
	require.NoError(t, env.DB.Exec(`UPDATE security_settings SET registration_config = registration_config || '{"self_registration_enabled": true}' WHERE tenant_id = `+sys).Error)
	flushCache := func() {
		ctx := context.Background()
		for _, p := range []string{"*security*", "*client*"} {
			if keys, err := env.Redis.Keys(ctx, p).Result(); err == nil && len(keys) > 0 {
				_ = env.Redis.Del(ctx, keys...).Err()
			}
		}
	}
	flushCache()
	t.Cleanup(func() {
		_ = env.DB.Exec(`UPDATE clients SET allow_magic_link = false WHERE identifier = ?`, identity).Error
		_ = env.DB.Exec(`UPDATE security_settings SET registration_config = ?::jsonb WHERE tenant_id = `+sys, before).Error
		flushCache()
	})
}

// TestEnumeration_Stance (TST-001 cases 10-12): what each public credential
// endpoint tells an anonymous caller about whether an account exists. Each
// row is either indistinguishable or a documented, accepted exception.
func TestEnumeration_Stance(t *testing.T) {
	_, op := admin(t)
	known, _ := newUser(t, op)
	inactive, inactivePass := newUser(t, op)
	require.NoError(t, env.DB.Exec(`UPDATE users SET status = 'inactive' WHERE username = ?`, inactive).Error)
	require.NoError(t, env.DB.Exec(`UPDATE users SET phone = '+15555550123', is_phone_verified = true WHERE username = ?`, known).Error)
	enableSelfService(t)
	id := url.QueryEscape(identityClientID(t))
	post := func(path string, body map[string]string) response {
		return newAgent(t).do(http.MethodPost, pub(path+"?client_id="+id), "", body)
	}
	same := func(t *testing.T, a, b response) {
		t.Helper()
		assert.Equal(t, a.status, b.status)
		assert.JSONEq(t, string(a.body), string(b.body))
	}

	t.Run("case 10: login failures are indistinguishable", func(t *testing.T) {
		wrong := post("/api/v1/login", map[string]string{"username": known, "password": "Wrong-Passw0rd!-1"})
		unknown := post("/api/v1/login", map[string]string{"username": "nobody-" + known, "password": "Wrong-Passw0rd!-1"})
		inactiveWrong := post("/api/v1/login", map[string]string{"username": inactive, "password": "Wrong-Passw0rd!-1"})
		assert.Equal(t, http.StatusUnauthorized, wrong.status)
		same(t, wrong, unknown)
		same(t, wrong, inactiveWrong)
		// Accepted exception: only the CORRECT password learns the account is
		// not active, which proves the caller already owns it.
		res := post("/api/v1/login", map[string]string{"username": inactive, "password": inactivePass})
		assert.Equal(t, http.StatusUnauthorized, res.status)
		assert.Contains(t, string(res.body), "not active")
	})

	t.Run("case 11: magic link answers the same for known, unknown and inactive", func(t *testing.T) {
		k := post("/api/v1/magic-link/send", map[string]string{"email": known + "@e2e.test"})
		require.Equal(t, http.StatusOK, k.status, string(k.body))
		same(t, k, post("/api/v1/magic-link/send", map[string]string{"email": "nobody-" + known + "@e2e.test"}))
		same(t, k, post("/api/v1/magic-link/send", map[string]string{"email": inactive + "@e2e.test"}))
	})

	t.Run("case 12: forgot-password and SMS sign-in answer generically", func(t *testing.T) {
		k := post("/api/v1/forgot-password", map[string]string{"email": known + "@e2e.test"})
		require.Equal(t, http.StatusOK, k.status, string(k.body))
		same(t, k, post("/api/v1/forgot-password", map[string]string{"email": "nobody-" + known + "@e2e.test"}))

		s := post("/api/v1/sms-login/send", map[string]string{"phone": "+15555550123"})
		require.Equal(t, http.StatusOK, s.status, string(s.body))
		same(t, s, post("/api/v1/sms-login/send", map[string]string{"phone": "+15555550199"}))
	})

	// Registration (AUN-027): a registered email answers exactly like a new
	// one, so sign-up does not reveal which emails have an account. Only a
	// taken username is named (usernames are chosen, public handles).
	t.Run("case 12: registration", func(t *testing.T) {
		fresh := fmt.Sprintf("fresh-%d", agentSeq.Add(1))
		pw := "E2e-Strong-Passw0rd!-x9"
		emailTaken := post("/api/v1/register", map[string]string{"username": fresh + "-a", "email": known + "@e2e.test", "password": pw})
		newEmail := post("/api/v1/register", map[string]string{"username": fresh + "-b", "email": fresh + "-b@e2e.test", "password": pw})
		assert.Equal(t, http.StatusCreated, emailTaken.status, string(emailTaken.body))
		assert.Equal(t, newEmail.status, emailTaken.status, "a taken email answers like a new one")
		assert.Contains(t, string(emailTaken.body), "email_verification_required")
		assertSameShape(t, newEmail.body, emailTaken.body)
		assert.NotContains(t, string(emailTaken.body), known, "nothing in the answer names the email")
		assert.NotContains(t, string(emailTaken.body), "@e2e.test")
		userTaken := post("/api/v1/register", map[string]string{"username": known, "email": fresh + "@e2e.test", "password": "E2e-Strong-Passw0rd!-x9"})
		assert.Equal(t, http.StatusConflict, userTaken.status, string(userTaken.body))
		assert.Contains(t, string(userTaken.body), "username already taken")
	})
}

// assertSameShape fails unless two JSON bodies have the same keys, recursively
// (values may differ: a new account and a taken email carry different data).
func assertSameShape(t *testing.T, a, b []byte) {
	t.Helper()
	var shape func(v any) any
	shape = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, e := range x {
				out[k] = shape(e)
			}
			return out
		case []any:
			return []any{}
		default:
			return nil
		}
	}
	var ja, jb any
	require.NoError(t, json.Unmarshal(a, &ja))
	require.NoError(t, json.Unmarshal(b, &jb))
	assert.Equal(t, shape(ja), shape(jb), "the two answers have the same body shape")
}
