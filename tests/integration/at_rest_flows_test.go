//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// identityClient is the hosted-login client of tenantID, placed on the API's
// own site for the test (tests/e2e does this for its whole run): first-party
// is decided by registrable domain and the harness serves the API on
// 127.0.0.1, so the seeded host would keep the hosted login off the account
// surface. The original domain and redirect URIs come back on cleanup.
func identityClient(t *testing.T, tenantID int64) string {
	t.Helper()
	var c struct {
		ClientID   int64
		Identifier string
		Domain     string
	}
	require.NoError(t, env.DB.Raw(`SELECT client_id, identifier, domain FROM clients WHERE tenant_id = ? AND is_system AND name = ?`,
		tenantID, shared.SystemClientNameAuthIdentity).Scan(&c).Error)
	require.NotEmpty(t, c.Identifier)
	var uris []struct {
		ClientURIID int64
		URI         string
	}
	require.NoError(t, env.DB.Raw(`SELECT client_uri_id, uri FROM client_uris WHERE client_id = ? AND type = 'redirect_uri'`, c.ClientID).Scan(&uris).Error)
	require.NoError(t, env.DB.Exec(`UPDATE clients SET domain = '127.0.0.1' WHERE client_id = ?`, c.ClientID).Error)
	require.NoError(t, env.DB.Exec(`UPDATE client_uris SET uri = 'https://127.0.0.1/callback' WHERE client_id = ? AND type = 'redirect_uri'`, c.ClientID).Error)
	t.Cleanup(func() {
		env.DB.Exec(`UPDATE clients SET domain = ? WHERE client_id = ?`, c.Domain, c.ClientID)
		for _, u := range uris {
			env.DB.Exec(`UPDATE client_uris SET uri = ? WHERE client_uri_id = ?`, u.URI, u.ClientURIID)
		}
	})
	return c.Identifier
}

// enrolTOTP enrols TOTP for the bearer of token through the public API and
// returns the seed the user was shown.
func enrolTOTP(t *testing.T, token string) string {
	t.Helper()
	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/mfa/totp/enroll", token, map[string]any{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var enrol struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &enrol))
	require.NotEmpty(t, enrol.Secret, string(body))
	code, err := totp.GenerateCode(enrol.Secret, time.Now())
	require.NoError(t, err)
	status, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/mfa/totp/verify", token, map[string]string{"code": code})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	return enrol.Secret
}

// TestAtRest_TOTPSeedAndDCRSecretsAreEncrypted (TST-025 case 1, TOTP and DCR):
// a TOTP seed enrolled through the public API sits in its row as an at-rest
// envelope under the current key id, bound to that user; a DCR client's secret
// is stored only as a hash, shown once in the registration response and never
// on read.
func TestAtRest_TOTPSeedAndDCRSecretsAreEncrypted(t *testing.T) {
	admin, op := operator(t)

	t.Run("TOTP seed", func(t *testing.T) {
		userUUID, password := createUser(t, op, fmt.Sprintf("totp-at-rest-%d", time.Now().UnixNano()%1_000_000_000))
		username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, userUUID)
		token, err := env.Login(identityClient(t, admin.TenantID), username, password)
		require.NoError(t, err)
		seed := enrolTOTP(t, token)

		userID := scalarInt(t, `SELECT user_id FROM users WHERE user_uuid = ?`, userUUID)
		raw := scalar(t, `SELECT secret FROM user_mfa_totp_secrets WHERE user_id = ?`, userID)
		requireEncryptedAtRest(t, raw, seed, crypto.AtRestContext(crypto.PurposeTOTPSecret, userID))
		_, err = crypto.DecryptAtRest(raw, crypto.AtRestContext(crypto.PurposeTOTPSecret, userID+1))
		assert.Error(t, err, "the seed is bound to its user: it does not open under another user's context")
		assert.True(t, scalarInt(t, `SELECT count(*) FROM user_mfa_totp_secrets WHERE user_id = ? AND is_enabled`, userID) == 1, "enrolment completed")

		status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/mfa/status", token, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		assert.NotContains(t, string(body), seed)
		assert.NotContains(t, string(body), raw)
	})

	// DCR offers client_secret_basic, client_secret_post and none; both secret
	// methods verify against a hash and must keep no reversible copy.
	for _, method := range []string{"client_secret_basic", "client_secret_post"} {
		t.Run("DCR client secret, "+method, func(t *testing.T) {
			status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/oauth/register", op, map[string]any{
				"client_name":                "DCR at rest " + method,
				"redirect_uris":              []string{"https://dcr-at-rest.external.test/cb"},
				"grant_types":                []string{"authorization_code"},
				"response_types":             []string{"code"},
				"token_endpoint_auth_method": method,
				"identity_provider_id":       admin.IdentityProvID,
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusCreated, status, string(body))
			var reg struct {
				ClientID     string `json:"client_id"`
				ClientSecret string `json:"client_secret"`
			}
			require.NoError(t, json.Unmarshal(unwrap(body), &reg))
			require.NotEmpty(t, reg.ClientSecret, "the secret is shown once in the registration response: %s", body)

			var row struct {
				TenantID        int64
				SecretHash      string
				SecretEncrypted string
			}
			require.NoError(t, env.DB.Raw(`SELECT tenant_id, coalesce(secret_hash, '') AS secret_hash, coalesce(secret_encrypted, '') AS secret_encrypted FROM clients WHERE identifier = ?`,
				reg.ClientID).Scan(&row).Error)
			require.NotEmpty(t, row.SecretHash, "a confidential DCR client verifies against a hash")
			assert.NotContains(t, row.SecretHash, reg.ClientSecret)
			assert.Empty(t, row.SecretEncrypted, "no reversible copy for a hash-verified method")

			status, body, err = harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/oauth/register/"+reg.ClientID, op, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, status, string(body))
			assert.NotContains(t, string(body), reg.ClientSecret, "never on read")
			assert.NotContains(t, string(body), row.SecretHash)
		})
	}
}

// recordSpans makes every span the app ends from now on land in rec. The app
// only reads the global provider (the harness installs none), so the global
// delegate forwards to this one.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	return rec
}

// TestEvents_NoCredentialsInOutboxDeliveriesOrSpans (TST-025 cases 6 and 8):
// across user creation, confidential client creation and secret rotation, a
// webhook endpoint, an SMTP password, password logins, TOTP enrolment, the
// authorization code + PKCE exchange, refresh, client_credentials and
// userinfo, no credential reaches an integration event (the outbox row both
// the webhook and the AMQP arm serialise), a webhook delivery record, or any
// OpenTelemetry span attribute or event.
func TestEvents_NoCredentialsInOutboxDeliveriesOrSpans(t *testing.T) {
	admin, op := operator(t)
	rec := recordSpans(t)
	outboxFrom := scalarInt(t, `SELECT coalesce(max(outbox_id), 0) FROM integration_event_outbox`)
	deliveriesFrom := scalarInt(t, `SELECT coalesce(max(delivery_history_id), 0) FROM webhook_delivery_history`)
	n := time.Now().UnixNano() % 1_000_000_000
	secrets := map[string]string{}

	// A subscribe-all webhook endpoint, so the events below fan out to it (the
	// .invalid host never resolves: the attempt is recorded, nothing is sent).
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/webhook-endpoints/", op, map[string]any{
		"url": "https://scan.hook.invalid/x", "subscribe_all": true, "status": "active",
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
	var hook map[string]any
	require.NoError(t, json.Unmarshal(unwrap(body), &hook))
	secrets["webhook signing secret"], _ = hook["signing_secret"].(string)
	hookID, _ := hook["webhook_endpoint_id"].(string)
	t.Cleanup(func() {
		env.DB.Exec(`UPDATE webhook_endpoints SET status = 'inactive' WHERE webhook_endpoint_uuid = ?`, hookID)
	})

	// The write gate caches "this tenant has no listener" (setup emitted before
	// any endpoint existed) and endpoint CRUD does not invalidate it; the cache
	// expires on the gate's 25 s tick (DAT-009). Send the cross-replica
	// invalidation another writer would, until a probe event reaches the outbox.
	require.Eventually(t, func() bool {
		require.NoError(t, env.Redis.Publish(context.Background(), "event:gate:invalidate", admin.TenantID).Err())
		created(t, op, "/api/v1/policies/", "policy_id", policyBody(fmt.Sprintf("scan-probe-%d", time.Now().UnixNano())))
		return scalarInt(t, `SELECT count(*) FROM integration_event_outbox WHERE outbox_id > ?`, outboxFrom) > 0
	}, 30*time.Second, 50*time.Millisecond, "integration events must be emitted for this tenant")

	smtp := fmt.Sprintf("smtp-scan-%d-Zq9", n)
	status, body, err = harness.Do(http.MethodPut, env.Internal.URL+"/api/v1/email-config/", op, map[string]any{
		"provider": "smtp", "host": "smtp.example.com", "port": 587, "username": "mailer", "password": smtp,
		"from_address": "noreply@example.com", "from_name": "Auth", "encryption": "tls",
	})
	require.NoError(t, err)
	require.Less(t, status, 300, string(body))
	secrets["smtp password"] = smtp

	// A user (user.created carries the new account) who signs in and enrols TOTP.
	userUUID, password := createUser(t, op, fmt.Sprintf("scan-user-%d", n))
	secrets["user password"] = password
	username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, userUUID)
	identity := identityClient(t, admin.TenantID)
	status, _, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(identity), "",
		map[string]string{"username": username, "password": "Wrong-Password-For-Scan-1"})
	require.NoError(t, err)
	require.NotEqual(t, http.StatusOK, status)
	secrets["wrong password"] = "Wrong-Password-For-Scan-1"
	userToken, err := env.Login(identity, username, password)
	require.NoError(t, err)
	secrets["user access token"] = userToken
	secrets["totp seed"] = enrolTOTP(t, userToken)

	// A confidential client (client.created) and a rotation (client.secret_rotated).
	status, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients", op, map[string]any{
		"name": fmt.Sprintf("scan-m2m-%d", n), "display_name": "Scan M2M", "client_type": "m2m", "domain": "scan-m2m.external.test",
		"status": "active", "identity_provider_id": admin.IdentityProvUUID,
		"config": map[string]any{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": "client_secret_basic",
			"allowed_scopes": []string{"svc:read"}},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status, string(body))
	var m2m struct {
		Client struct {
			UUID       string `json:"client_id"`
			Identifier string `json:"identifier"`
		} `json:"client"`
		Credentials struct {
			ClientSecret string `json:"client_secret"`
		} `json:"credentials"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &m2m))
	secrets["client secret"] = m2m.Credentials.ClientSecret
	status, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients/"+m2m.Client.UUID+"/rotate-secret", op, map[string]any{"grace_period_hours": 0})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var rotated struct {
		ClientSecret string `json:"client_secret"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &rotated))
	require.NotEmpty(t, rotated.ClientSecret, string(body))
	secrets["rotated client secret"] = rotated.ClientSecret

	basic := base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(m2m.Client.Identifier) + ":" + url.QueryEscape(rotated.ClientSecret)))
	req, err := http.NewRequest(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", strings.NewReader(url.Values{"grant_type": {"client_credentials"}}.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+basic)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	var cc tokenSet
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&cc))
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	secrets["client_credentials access token"] = cc.AccessToken
	secrets["basic authorization"] = basic

	// Authorization code + PKCE, refresh and userinfo for the admin.
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	reg := registerSPA(t, op, admin, "https://span-scan.external.test/cb")
	verifier := "span-scan-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {"https://span-scan.external.test/cb"},
		"scope": {"openid offline_access"}, "state": {"s"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
	status, body, err = harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), session, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var authz struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	if authz.ConsentChallenge != "" {
		_, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", session,
			map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	}
	back, err := url.Parse(authz.RedirectURI)
	require.NoError(t, err)
	code := back.Query().Get("code")
	require.NotEmpty(t, code, authz.RedirectURI)
	tokens := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {"https://span-scan.external.test/cb"}, "client_id": {reg.ClientID}, "code_verifier": {verifier}})
	refreshed := tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {reg.ClientID}})
	userinfoSub(t, refreshed.AccessToken)
	for k, v := range map[string]string{"admin password": admin.Password, "session token": session, "operator token": op,
		"authorization code": code, "code_verifier": verifier, "access token": tokens.AccessToken, "refresh token": tokens.RefreshToken,
		"id token": tokens.IDToken, "refreshed access token": refreshed.AccessToken, "refreshed refresh token": refreshed.RefreshToken} {
		secrets[k] = v
	}

	scan := func(t *testing.T, where, haystack string) {
		t.Helper()
		for name, s := range secrets {
			require.NotEmpty(t, s, "fixture: %s", name)
			assert.NotContains(t, haystack, s, "%s leaks the %s", where, name)
		}
	}

	t.Run("integration events", func(t *testing.T) {
		var rows []string
		require.NoError(t, env.DB.Raw(`SELECT row_to_json(o)::text FROM integration_event_outbox o WHERE outbox_id > ? ORDER BY outbox_id`, outboxFrom).Scan(&rows).Error)
		var types []string
		require.NoError(t, env.DB.Raw(`SELECT DISTINCT event_type FROM integration_event_outbox WHERE outbox_id > ?`, outboxFrom).Scan(&types).Error)
		for _, want := range []string{"user.created", "client.created"} {
			assert.Contains(t, types, want, "the flow must emit %s, or the scan proves nothing", want)
		}
		for _, r := range rows {
			scan(t, "an outbox row", r)
		}
	})

	t.Run("webhook deliveries", func(t *testing.T) {
		require.Eventually(t, func() bool {
			return scalarInt(t, `SELECT count(*) FROM webhook_delivery_history WHERE delivery_history_id > ?`, deliveriesFrom) > 0
		}, 30*time.Second, 50*time.Millisecond, "the relay must attempt a delivery to the subscribe-all endpoint")
		var rows []string
		require.NoError(t, env.DB.Raw(`SELECT row_to_json(d)::text FROM webhook_delivery_history d WHERE delivery_history_id > ?`, deliveriesFrom).Scan(&rows).Error)
		for _, r := range rows {
			scan(t, "a webhook delivery record", r)
		}
	})

	t.Run("span attributes and events", func(t *testing.T) {
		spans := rec.Ended()
		names := map[string]bool{}
		var all strings.Builder
		for _, s := range spans {
			names[s.Name()] = true
			for _, kv := range s.Attributes() {
				fmt.Fprintf(&all, "%s=%s\n", kv.Key, kv.Value.Emit())
			}
			for _, ev := range s.Events() {
				fmt.Fprintf(&all, "event %s\n", ev.Name)
				for _, kv := range ev.Attributes {
					fmt.Fprintf(&all, "%s=%s\n", kv.Key, kv.Value.Emit())
				}
			}
			fmt.Fprintf(&all, "status %s\n", s.Status().Description)
		}
		require.True(t, names["jwt.generate_access_token"], "the token issuance spans were recorded")
		require.Greater(t, len(spans), 20, "the flow must have produced spans, or the scan proves nothing")
		scan(t, "a span", all.String())
	})
}
