//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// plantToken stores a one-time credential the way the services do (only its
// SHA-256 hash) and returns the raw value a user would receive by email.
func plantToken(t *testing.T, username, tokenType string, expires time.Time) string {
	t.Helper()
	return plantRaw(t, username, tokenType, uuid.NewString()+uuid.NewString(), expires)
}

// plantOTP stores a six-digit code, the shape of an email verification OTP.
func plantOTP(t *testing.T, username, tokenType string, expires time.Time) string {
	t.Helper()
	return plantRaw(t, username, tokenType, fmt.Sprintf("%06d", (time.Now().UnixNano()/1000+int64(agentSeq.Add(7)))%1_000_000), expires)
}

func plantRaw(t *testing.T, username, tokenType, raw string, expires time.Time) string {
	t.Helper()
	require.NoError(t, env.DB.Exec(`INSERT INTO user_tokens (user_token_uuid, user_id, token_type, token, expires_at)
		SELECT ?, user_id, ?, ?, ? FROM users WHERE username = ?`,
		uuid.New(), tokenType, storedToken(username, tokenType, raw), expires, username).Error)
	return raw
}

// storedToken is what the server keeps for a raw credential: its SHA-256, and for
// an email verification code the digest of the address and the code, so two people
// who draw the same six digits do not collide on the unique token column.
func storedToken(username, tokenType, raw string) string {
	if tokenType == shared.TokenTypeEmailVerification {
		return crypto.HashAuthorizationCode(strings.ToLower(username+"@e2e.test") + "\n" + raw)
	}
	return crypto.HashAuthorizationCode(raw)
}

// signedQuery returns the signed link parameters the email would carry.
func signedQuery(t *testing.T, purpose string, params map[string]string) string {
	t.Helper()
	s, err := signedurl.NewSigner(config.HMACSecretKey)
	require.NoError(t, err)
	link, err := s.GenerateSignedURL(purpose, "https://identity.example/link", params, 10*time.Minute)
	require.NoError(t, err)
	u, err := url.Parse(link)
	require.NoError(t, err)
	return u.RawQuery
}

func resetWith(t *testing.T, clientID, raw string) response {
	t.Helper()
	q := signedQuery(t, signedurl.PurposeResetPassword, map[string]string{"client_id": clientID, "token": raw})
	return newAgent(t).do(http.MethodPost, pub("/api/v1/reset-password?"+q), "",
		map[string]string{"new_password": fmt.Sprintf("Reset-Passw0rd!-%d", agentSeq.Add(1))})
}

func magicWith(t *testing.T, clientID, raw string) response {
	t.Helper()
	q := signedQuery(t, signedurl.PurposeMagicLink, map[string]string{"client_id": clientID, "token": raw})
	return newAgent(t).do(http.MethodPost, pub("/api/v1/magic-link/verify?"+q), "", map[string]any{})
}

// secondTenantClient creates a regular tenant through the management API and
// returns its hosted-login client identifier.
func secondTenantClient(t *testing.T, op string) string {
	t.Helper()
	slug := fmt.Sprintf("e2e%d", time.Now().UnixNano()%1_000_000_000)
	res := newAgent(t).do(http.MethodPost, internal("/api/v1/tenants"), op, map[string]string{
		"name": slug, "display_name": slug, "description": "TST-010 other tenant", "status": shared.StatusActive,
	})
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, res.status, string(res.body))
	var tn struct {
		UUID string `json:"tenant_id"`
	}
	res.decode(t, &tn)
	var id string
	require.NoError(t, env.DB.Raw(`SELECT c.identifier FROM clients c JOIN tenants t ON t.tenant_id = c.tenant_id
		WHERE t.tenant_uuid = ? AND c.is_system AND c.name = ?`, tn.UUID, shared.SystemClientNameAuthIdentity).Scan(&id).Error)
	require.NotEmpty(t, id)
	// Same registrable-domain placement as the system tenant's hosted login.
	require.NoError(t, env.DB.Exec(`UPDATE clients SET domain = '127.0.0.1' WHERE identifier = ?`, id).Error)
	// A tenant is created pending and an owner activates it (MTN-018); this
	// fixture needs only a live login surface, so it activates it directly.
	require.NoError(t, env.DB.Exec(`UPDATE tenants SET status = ? WHERE tenant_uuid = ?`, shared.StatusActive, tn.UUID).Error)
	return id
}

// TestRecoveryLinks (TST-010 cases 5, 6, 7, 10 and 11) against the real
// reset-password, magic-link and email-verification routes.
func TestRecoveryLinks(t *testing.T) {
	_, op := admin(t)
	identity := identityClientID(t)
	later := time.Now().Add(10 * time.Minute)

	t.Run("case 5: a magic link is not a reset link, and the reverse", func(t *testing.T) {
		user, pass := newUser(t, op)
		magic := plantToken(t, user, shared.TokenTypeMagicLink, later)
		reset := plantToken(t, user, shared.TokenTypePasswordReset, later)
		res := resetWith(t, identity, magic)
		assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
		assert.Equal(t, http.StatusOK, passwordLogin(t, user, pass).status, "the password is unchanged")
		res = magicWith(t, identity, reset)
		assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
		assert.NotContains(t, string(res.body), "access_token")
		// A link signed for one purpose does not validate for the other.
		q := signedQuery(t, signedurl.PurposeMagicLink, map[string]string{"client_id": identity, "token": reset})
		res = newAgent(t).do(http.MethodPost, pub("/api/v1/reset-password?"+q), "", map[string]string{"new_password": "Reset-Passw0rd!-x"})
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
	})

	t.Run("case 6: a magic link is single use, client-bound, tenant-bound and expires", func(t *testing.T) {
		user, _ := newUser(t, op)
		raw := plantToken(t, user, shared.TokenTypeMagicLink, later)

		// Another client: the signature covers client_id, so it cannot be swapped.
		q, err := url.ParseQuery(signedQuery(t, signedurl.PurposeMagicLink, map[string]string{"client_id": identity, "token": raw}))
		require.NoError(t, err)
		q.Set("client_id", publicSPA(t, "magic-other").ClientID)
		res := newAgent(t).do(http.MethodPost, pub("/api/v1/magic-link/verify?"+q.Encode()), "", map[string]any{})
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))

		// Another tenant's client, correctly signed: the user is not in it.
		res = magicWith(t, secondTenantClient(t, op), raw)
		assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))

		res = magicWith(t, identity, raw)
		require.Equal(t, http.StatusOK, res.status, "the link still works for its own client: %s", res.body)
		assert.Contains(t, string(res.body), "access_token")
		res = magicWith(t, identity, raw)
		assert.Equal(t, http.StatusUnauthorized, res.status, "second use: %s", res.body)

		expired := plantToken(t, user, shared.TokenTypeMagicLink, time.Now().Add(-time.Second))
		assert.Equal(t, http.StatusUnauthorized, magicWith(t, identity, expired).status)
		nearly := plantToken(t, user, shared.TokenTypeMagicLink, time.Now().Add(2*time.Second))
		assert.Equal(t, http.StatusOK, magicWith(t, identity, nearly).status, "valid until its expiry")
	})

	t.Run("case 7: an email verification code is bound to its user, purpose and lifetime, and single use", func(t *testing.T) {
		user, _ := newUser(t, op)
		other, _ := newUser(t, op)
		require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = false, email_verified_at = NULL WHERE username IN (?, ?)`, user, other).Error)
		verify := func(username, otp string) response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/email-verification/verify?client_id="+url.QueryEscape(identity)), "",
				map[string]string{"email": username + "@e2e.test", "otp": otp})
		}
		verified := func(username string) bool {
			var v bool
			require.NoError(t, env.DB.Raw(`SELECT is_email_verified FROM users WHERE username = ?`, username).Scan(&v).Error)
			return v
		}

		otp := plantOTP(t, user, shared.TokenTypeEmailVerification, later)
		assert.Equal(t, http.StatusUnauthorized, verify(other, otp).status, "another user's code")
		assert.False(t, verified(other))

		reset := plantOTP(t, user, shared.TokenTypePasswordReset, later)
		assert.Equal(t, http.StatusUnauthorized, verify(user, reset).status, "a reset token is not a verification code")

		expired := plantOTP(t, user, shared.TokenTypeEmailVerification, time.Now().Add(-time.Second))
		assert.Equal(t, http.StatusUnauthorized, verify(user, expired).status)
		assert.False(t, verified(user))

		require.Equal(t, http.StatusOK, verify(user, otp).status)
		assert.True(t, verified(user))
		require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = false WHERE username = ?`, user).Error)
		assert.Equal(t, http.StatusUnauthorized, verify(user, otp).status, "a used code is spent")
	})

	t.Run("case 10: reset answers give no oracle", func(t *testing.T) {
		user, _ := newUser(t, op)
		unknown := resetWith(t, identity, "no-such-token-"+uuid.NewString())
		revokedRaw := plantToken(t, user, shared.TokenTypePasswordReset, later)
		require.NoError(t, env.DB.Exec(`UPDATE user_tokens SET is_revoked = true WHERE token = ?`, crypto.HashAuthorizationCode(revokedRaw)).Error)
		revoked := resetWith(t, identity, revokedRaw)
		assert.Equal(t, http.StatusUnauthorized, unknown.status)
		assert.Equal(t, unknown.status, revoked.status)
		assert.JSONEq(t, string(unknown.body), string(revoked.body), "unknown and revoked links read the same")
		// Decided: an expired link says so. Only the holder of a real link
		// (a 256-bit secret) can see it, so it tells an attacker nothing.
		expired := resetWith(t, identity, plantToken(t, user, shared.TokenTypePasswordReset, time.Now().Add(-time.Second)))
		assert.Equal(t, http.StatusUnauthorized, expired.status)

		ok := resetWith(t, identity, plantToken(t, user, shared.TokenTypePasswordReset, later))
		require.Equal(t, http.StatusOK, ok.status, string(ok.body))
		var uid string
		require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE username = ?`, user).Scan(&uid).Error)
		assert.NotContains(t, string(ok.body), uid, "the success body names no user")
		assert.NotContains(t, string(ok.body), user+"@e2e.test")
	})

	t.Run("case 11: the issued reset credential is stored only as its hash", func(t *testing.T) {
		user, _ := newUser(t, op)
		res := newAgent(t).do(http.MethodPost, pub("/api/v1/forgot-password?client_id="+url.QueryEscape(identity)), "",
			map[string]string{"email": user + "@e2e.test"})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var stored []string
		require.NoError(t, env.DB.Raw(`SELECT t.token FROM user_tokens t JOIN users u ON u.user_id = t.user_id
			WHERE u.username = ? AND t.token_type = ?`, user, shared.TokenTypePasswordReset).Scan(&stored).Error)
		require.Len(t, stored, 1)
		assert.Regexp(t, regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`), stored[0], "a SHA-256 digest, not the link secret")
		assert.Equal(t, http.StatusUnauthorized, resetWith(t, identity, stored[0]).status,
			"a database reader cannot use the stored value as the link")
	})

}
