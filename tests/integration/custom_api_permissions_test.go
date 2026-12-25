//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestCustomAPI_PermissionsReachItsTokens (IAM-045) is the journey of
// docs/integration/api.md: a super-admin registers an API with its own
// permission, grants it to a user through a role and to an m2m client, and both
// get it in the token for that API. It used to end at the grant: nobody held a
// permission that had just been created, so nobody could give it. An admin with
// a lesser role still cannot give what they do not hold.
func TestCustomAPI_PermissionsReachItsTokens(t *testing.T) {
	admin, op := operator(t)
	api := env.Internal.URL + "/api/v1"
	tag := fmt.Sprintf("shop%d", time.Now().UnixNano()%1_000_000_000)
	audience := "https://" + tag + ".example.com"
	do := func(as, method, path string, body any) (int, map[string]any) {
		t.Helper()
		status, raw, err := harness.Do(method, api+path, as, body)
		require.NoError(t, err)
		var out map[string]any
		_ = json.Unmarshal(unwrap(raw), &out)
		if status >= http.StatusMultipleChoices {
			out = map[string]any{"error": string(raw)}
		}
		return status, out
	}
	must := func(method, path string, body any) map[string]any {
		t.Helper()
		status, out := do(op, method, path, body)
		require.Less(t, status, http.StatusMultipleChoices, "%s %s: %v", method, path, out)
		return out
	}

	service := must(http.MethodPost, "/services", map[string]any{"name": tag, "display_name": "Shop service", "description": "shop", "version": "v1", "status": "active"})["service_id"]
	apiID := must(http.MethodPost, "/apis", map[string]any{"name": tag, "display_name": "Shop API", "description": "the shop", "status": "active", "service_id": service, "identifier": audience})["api_id"].(string)
	permission := must(http.MethodPost, "/permissions", map[string]any{"name": "orders:read", "description": "read orders", "status": "active", "api_id": apiID})["permission_id"].(string)

	// To a user, through a role.
	role := must(http.MethodPost, "/roles", map[string]any{"name": tag + "-staff", "description": "shop staff", "status": "active"})["role_id"].(string)
	must(http.MethodPost, "/roles/"+role+"/permissions", map[string]any{"permissions": []string{permission}})
	username := tag + "-user"
	userUUID, pass := createUser(t, op, username)
	must(http.MethodPost, "/users/"+userUUID+"/roles", map[string]any{"role_ids": []string{role}})
	redirect := "https://" + tag + "-app.example.com/cb"
	app := must(http.MethodPost, "/clients", map[string]any{"name": tag + "-app", "display_name": "Shop web app", "client_type": "spa", "domain": tag + "-app.example.com", "status": "active", "identity_provider_id": admin.IdentityProvUUID,
		"config": map[string]any{"grant_types": []string{"authorization_code"}, "token_endpoint_auth_method": "none", "allowed_scopes": []string{"openid", "orders:read"}}})["client"].(map[string]any)
	appUUID, appID := app["client_id"].(string), app["identifier"].(string)
	must(http.MethodPost, "/clients/"+appUUID+"/uris", map[string]any{"uri": redirect, "type": "redirect_uri"})
	must(http.MethodPost, "/clients/"+appUUID+"/apis", map[string]any{"api_ids": []string{apiID}})

	session, err := env.Login(admin.ConsoleClientID, username, pass)
	require.NoError(t, err)
	userClaims := func(scope string) map[string]any {
		t.Helper()
		verifier := "custom-api-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
		q := url.Values{"response_type": {"code"}, "client_id": {appID}, "redirect_uri": {redirect}, "scope": {scope}, "audience": {audience},
			"state": {"s"}, "code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
		status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), session, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		var authz struct {
			RedirectURI      string `json:"redirect_uri"`
			ConsentChallenge string `json:"consent_challenge"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
		if authz.ConsentChallenge != "" {
			status, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", session, map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, status, string(body))
			require.NoError(t, json.Unmarshal(unwrap(body), &authz))
		}
		back, err := url.Parse(authz.RedirectURI)
		require.NoError(t, err)
		tokens := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "redirect_uri": {redirect}, "client_id": {appID}, "code_verifier": {verifier}})
		claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tokens.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, audience, claims["aud"])
		return claims
	}
	assert.Nil(t, userClaims("openid")["permissions"], "a client that asks for consent gets only what was asked for as a scope")
	assert.Equal(t, []any{"orders:read"}, userClaims("openid orders:read")["permissions"], "the user's token for the shop API")

	// To a machine, directly.
	m2m := must(http.MethodPost, "/clients", map[string]any{"name": tag + "-job", "display_name": "Shop night job", "client_type": "m2m", "domain": tag + "-job.example.com", "status": "active",
		"identity_provider_id": admin.IdentityProvUUID, "config": map[string]any{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": "client_secret_basic", "allowed_scopes": []string{"shop"}}})
	client, credentials := m2m["client"].(map[string]any), m2m["credentials"].(map[string]any)
	must(http.MethodPost, "/clients/"+client["client_id"].(string)+"/apis", map[string]any{"api_ids": []string{apiID}})
	must(http.MethodPost, "/clients/"+client["client_id"].(string)+"/apis/"+apiID+"/permissions", map[string]any{"permission_ids": []string{permission}})
	req, err := http.NewRequest(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", strings.NewReader(url.Values{"grant_type": {"client_credentials"}, "audience": {audience}}.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(client["identifier"].(string)+":"+credentials["client_secret"].(string))))
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var machine tokenSet
	require.NoError(t, json.Unmarshal(raw, &machine))
	claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), machine.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, []any{"orders:read"}, claims["permissions"], "the machine's token for the shop API")

	// The super-admin may manage a user who holds it.
	status, out := do(op, http.MethodPatch, "/users/"+userUUID+"/status", map[string]any{"status": "active"})
	assert.Less(t, status, http.StatusMultipleChoices, "%v", out)

	// A lesser admin creates permissions and edits roles, and still cannot give
	// out one they do not hold, their own creation included.
	var editing []string
	require.NoError(t, env.DB.Raw(`SELECT permission_uuid FROM permissions WHERE tenant_id = ? AND is_system AND name IN ('permission:create', 'role:create', 'role:permission:create')`, admin.TenantID).Scan(&editing).Error)
	require.Len(t, editing, 3)
	editor := must(http.MethodPost, "/roles", map[string]any{"name": tag + "-editor", "description": "edits roles", "status": "active"})["role_id"].(string)
	must(http.MethodPost, "/roles/"+editor+"/permissions", map[string]any{"permissions": editing})
	lesserUUID, lesserPass := createUser(t, op, tag+"-lesser")
	must(http.MethodPost, "/users/"+lesserUUID+"/roles", map[string]any{"role_ids": []string{editor}})
	lesser, err := env.Login(admin.ConsoleClientID, tag+"-lesser", lesserPass)
	require.NoError(t, err)
	lesser, err = harness.StepUp(lesser)
	require.NoError(t, err)
	status, out = do(lesser, http.MethodPost, "/permissions", map[string]any{"name": "refunds:write", "description": "refund", "status": "active", "api_id": apiID})
	require.Equal(t, http.StatusCreated, status, "%v", out)
	for _, p := range []string{permission, out["permission_id"].(string)} {
		status, refused := do(lesser, http.MethodPost, "/roles/"+editor+"/permissions", map[string]any{"permissions": []string{p}})
		assert.Equal(t, http.StatusForbidden, status, "%v", refused)
	}

	// Nor can anyone create a permission that a route guard would take for a
	// seeded one, by create or by rename.
	for _, name := range []string{"tenant:delete", "user:read", "root:anything"} {
		status, _ := do(op, http.MethodPost, "/permissions", map[string]any{"name": name, "description": "sneaky", "status": "active", "api_id": apiID})
		assert.Equal(t, http.StatusBadRequest, status, "create %s", name)
		status, _ = do(op, http.MethodPut, "/permissions/"+permission, map[string]any{"name": name, "description": "sneaky", "status": "active"})
		assert.Equal(t, http.StatusBadRequest, status, "rename to %s", name)
	}
}
