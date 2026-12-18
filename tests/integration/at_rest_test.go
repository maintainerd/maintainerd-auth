//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// currentKeyID is the key id an at-rest value written with the configured
// APP_ENCRYPTION_KEY carries (crypto.atRestKeyID).
func currentKeyID() string {
	sum := sha256.Sum256(config.AppEncryptionKey())
	return hex.EncodeToString(sum[:4])
}

// requireEncryptedAtRest checks a raw column value: envelope present, current
// key id, plaintext absent, and it opens under its row context to plaintext.
func requireEncryptedAtRest(t *testing.T, raw, plaintext, aad string) {
	t.Helper()
	require.NotEmpty(t, raw)
	assert.True(t, crypto.IsEncryptedAtRest(raw), "not an at-rest envelope: %.40q", raw)
	assert.Contains(t, raw, currentKeyID(), "written under the current key id")
	assert.NotContains(t, raw, plaintext)
	got, err := crypto.DecryptAtRest(raw, aad)
	require.NoError(t, err)
	assert.Equal(t, plaintext, got)
}

// TestAtRest_SecretsAreEncryptedInTheirRows (TST-025 cases 1 and 4): entities
// created through the real API store their secrets as at-rest envelopes bound
// to their row context, the API returns a secret once at creation and never
// on read, and the signing key row holds no plaintext private key.
func TestAtRest_SecretsAreEncryptedInTheirRows(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	op, err := harness.StepUp(session)
	require.NoError(t, err)

	// client_secret_basic verifies against a one-way hash and stores no
	// reversible copy; client_secret_jwt must HMAC with the plaintext, so it
	// keeps an at-rest envelope bound to its tenant.
	for _, method := range []string{"client_secret_basic", "client_secret_jwt"} {
		t.Run("confidential client secret, "+method, func(t *testing.T) {
			status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients", op, map[string]any{
				"name": "at-rest-" + method, "display_name": "At rest M2M client", "client_type": "m2m", "domain": "m2m.external.test",
				"status": "active", "identity_provider_id": admin.IdentityProvUUID,
				"config": map[string]any{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": method,
					"allowed_scopes": []string{"svc:read"}},
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusCreated, status, string(body))
			var out struct {
				Client struct {
					UUID       string `json:"client_id"`
					Identifier string `json:"identifier"`
				} `json:"client"`
				Credentials struct {
					ClientSecret string `json:"client_secret"`
				} `json:"credentials"`
			}
			require.NoError(t, json.Unmarshal(unwrap(body), &out))
			secret := out.Credentials.ClientSecret
			require.NotEmpty(t, secret, "the secret is shown once at creation")

			var row struct {
				TenantID        int64
				SecretHash      string
				SecretEncrypted string
			}
			require.NoError(t, env.DB.Raw(`SELECT tenant_id, secret_hash, coalesce(secret_encrypted, '') AS secret_encrypted FROM clients WHERE identifier = ?`,
				out.Client.Identifier).Scan(&row).Error)
			require.NotEmpty(t, row.SecretHash)
			assert.NotContains(t, row.SecretHash, secret, "the hash column never holds the secret")
			if method == "client_secret_jwt" {
				requireEncryptedAtRest(t, row.SecretEncrypted, secret, crypto.AtRestContext(crypto.PurposeClientSecret, row.TenantID))
				_, err := crypto.DecryptAtRest(row.SecretEncrypted, crypto.AtRestContext(crypto.PurposeClientSecret, row.TenantID+1))
				assert.Error(t, err, "the envelope is bound to its tenant: it does not open under another row context")
			} else {
				assert.Empty(t, row.SecretEncrypted, "no reversible copy for a hash-verified method")
			}

			// Never on read.
			for _, path := range []string{"/api/v1/clients/" + out.Client.UUID, "/api/v1/clients/" + out.Client.UUID + "/config", "/api/v1/clients"} {
				status, body, err := harness.Do(http.MethodGet, env.Internal.URL+path, op, nil)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, status, string(body))
				assert.NotContains(t, string(body), secret, path)
				if row.SecretEncrypted != "" {
					assert.NotContains(t, string(body), row.SecretEncrypted, path)
				}
			}
		})
	}

	t.Run("signing key private half", func(t *testing.T) {
		var keys []struct {
			KID                 string
			PrivateKeyEncrypted []byte
		}
		require.NoError(t, env.DB.Raw(`SELECT kid, private_key_encrypted FROM signing_keys`).Scan(&keys).Error)
		require.NotEmpty(t, keys, "InitSigningKeys persisted the active key")
		for _, k := range keys {
			if len(k.PrivateKeyEncrypted) == 0 {
				continue // a verify-only (retired) row
			}
			assert.False(t, bytes.Contains(k.PrivateKeyEncrypted, []byte("PRIVATE KEY")), "kid %s stored as plaintext PEM", k.KID)
			_, err := crypto.DecryptSigningKey(k.PrivateKeyEncrypted, config.AppEncryptionKey())
			assert.NoError(t, err, "kid %s opens under the configured key", k.KID)
		}
	})
}

// captureLogs swaps the process logger for one that records every line.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&lockedWriter{mu: &mu, w: &buf}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// TestLogs_NoCredentialsInTheLogStream (TST-025 cases 5 and 7): a failed and
// a successful password login, the authorization code + PKCE exchange, a
// refresh and a userinfo call write no password, code, verifier, access,
// refresh or id credential to the log stream; and error responses carry no
// stack trace or SQL.
func TestLogs_NoCredentialsInTheLogStream(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	op, err := harness.StepUp(session)
	require.NoError(t, err)
	reg := registerSPA(t, op, admin, "https://logs.external.test/cb")

	logs := captureLogs(t)
	secrets := []string{admin.Password, "Wrong-Password-For-Log-Scan-1"}

	status, _, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(admin.ConsoleClientID), "",
		map[string]string{"username": admin.Username, "password": secrets[1]})
	require.NoError(t, err)
	require.NotEqual(t, http.StatusOK, status)
	user, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	secrets = append(secrets, user)

	verifier := "log-scan-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {"https://logs.external.test/cb"},
		"scope": {"openid offline_access"}, "state": {"s"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), user, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var authz struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	if authz.ConsentChallenge != "" {
		_, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", user,
			map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	}
	back, err := url.Parse(authz.RedirectURI)
	require.NoError(t, err)
	code := back.Query().Get("code")
	tokens := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {"https://logs.external.test/cb"}, "client_id": {reg.ClientID}, "code_verifier": {verifier}})
	refreshed := tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {reg.ClientID}})
	userinfoSub(t, refreshed.AccessToken)
	secrets = append(secrets, code, verifier, tokens.AccessToken, tokens.RefreshToken, tokens.IDToken, refreshed.AccessToken, refreshed.RefreshToken)

	// Error responses: malformed input must not echo internals.
	for _, c := range []struct{ method, url string }{
		{http.MethodPost, env.Public.URL + "/api/v1/login?client_id=" + url.QueryEscape(admin.ConsoleClientID)},
		{http.MethodPost, env.Internal.URL + "/api/v1/clients"},
		{http.MethodPost, env.Public.URL + "/api/v1/oauth/token"},
	} {
		req, err := http.NewRequest(c.method, c.url, strings.NewReader(`{"username":`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+op)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		resp.Body.Close()
		for _, leak := range []string{"goroutine ", ".go:", "SELECT ", "INSERT ", "pq:", "SQLSTATE", "panic"} {
			assert.NotContains(t, b.String(), leak, "%s %s", c.method, c.url)
		}
	}

	out := logs.String()
	require.NotEmpty(t, out, "the flow must have logged something, or the scan proves nothing")
	for _, s := range secrets {
		if s == "" {
			continue
		}
		assert.NotContains(t, out, s, "a credential reached the log stream: %.12s…", s)
	}
}
