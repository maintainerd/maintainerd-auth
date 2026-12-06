//go:build integration || e2e || load

package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// Admin is the bootstrap administrator of the system tenant, created through
// the real SetupService the way the setup wizard does it.
type Admin struct {
	TenantID         int64
	Username         string
	Password         string
	ConsoleClientID  string // the seeded auth-console client (management API)
	IdentityProvID   int64  // the system tenant's own identity provider
	IdentityProvUUID string // its public handle
}

var (
	bootstrapOnce  sync.Once
	bootstrapAdmin *Admin
	bootstrapErr   error
)

// Bootstrap runs setup once per process: CreateTenant (system tenant + seeders)
// then CreateAdmin, which activates the tenant and closes the setup window.
func (e *Env) Bootstrap(ctx context.Context) (*Admin, error) {
	bootstrapOnce.Do(func() {
		bootstrapAdmin, bootstrapErr = e.bootstrap(ctx)
	})
	return bootstrapAdmin, bootstrapErr
}

func (e *Env) bootstrap(ctx context.Context) (*Admin, error) {
	if _, err := e.App.SetupService.CreateTenant(ctx, setup.CreateTenantRequestDTO{
		Name: "system", DisplayName: "System",
	}); err != nil {
		return nil, fmt.Errorf("setup CreateTenant: %w", err)
	}
	admin := &Admin{Username: "admin", Password: "Integration-Harness-Pass-9!"}
	if _, err := e.App.SetupService.CreateAdmin(ctx, setup.CreateAdminRequestDTO{
		Username: admin.Username, Email: "admin@integration.test", Password: admin.Password,
	}); err != nil {
		return nil, fmt.Errorf("setup CreateAdmin: %w", err)
	}
	var row struct {
		TenantID             int64
		Identifier           string
		IdentityProviderID   int64
		IdentityProviderUUID string
	}
	if err := e.DB.Raw(`SELECT c.tenant_id, c.identifier, cip.identity_provider_id, ip.identity_provider_uuid
		  FROM clients c JOIN client_identity_providers cip ON cip.client_id = c.client_id
		  JOIN identity_providers ip ON ip.identity_provider_id = cip.identity_provider_id
		 WHERE c.is_system AND c.name = ? LIMIT 1`,
		shared.SystemClientNameAuthConsole).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.Identifier == "" {
		return nil, fmt.Errorf("seeded %q client not found", shared.SystemClientNameAuthConsole)
	}
	admin.TenantID, admin.ConsoleClientID = row.TenantID, row.Identifier
	admin.IdentityProvID, admin.IdentityProvUUID = row.IdentityProviderID, row.IdentityProviderUUID
	return admin, nil
}

// Envelope is the standard JSON response body.
type Envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
	Error   json.RawMessage `json:"error"`
}

// Do sends a request and returns the status and raw body. body may be nil, a
// url.Values (form-encoded) or any value (JSON-encoded).
func Do(method, rawURL, bearer string, body any) (int, []byte, error) {
	var r io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case url.Values:
		r, contentType = strings.NewReader(b.Encode()), "application/x-www-form-urlencoded"
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			return 0, nil, err
		}
		r, contentType = bytes.NewReader(buf), "application/json"
	}
	req, err := http.NewRequest(method, rawURL, r)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

// ClearIPRateLimits deletes the per-IP throttle counters: the credential
// routes' (rl:ip:*) and the token endpoints' failed-request buckets
// (rl:oauth_*:fail:ip:*).
//
// Every test runs from 127.0.0.1 against one Redis, and many tests send bad
// secrets or grants on purpose, so the package would throttle itself in an
// order-dependent way. Signing in and fetching tokens are preconditions here;
// the throttles themselves are tested in tests/e2e with a distinct client IP
// per test.
func (e *Env) ClearIPRateLimits() {
	ctx := context.Background()
	for _, pattern := range []string{"rl:ip:*", "rl:oauth_*:fail:ip:*"} {
		if keys, err := e.Redis.Keys(ctx, pattern).Result(); err == nil && len(keys) > 0 {
			_ = e.Redis.Del(ctx, keys...).Err()
		}
	}
}

// Login signs in through POST /api/v1/login on the public router and returns
// the access token, after clearing the per-IP throttles (ClearIPRateLimits).
func (e *Env) Login(clientID, username, password string) (string, error) {
	e.ClearIPRateLimits()
	status, body, err := Do(http.MethodPost, e.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(clientID), "",
		map[string]string{"username": username, "password": password})
	if err != nil {
		return "", err
	}
	var env Envelope
	_ = json.Unmarshal(body, &env)
	var data struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(env.Data, &data)
	if status != http.StatusOK || data.AccessToken == "" {
		return "", fmt.Errorf("login: %d %s", status, body)
	}
	return data.AccessToken, nil
}

// StepUp re-mints a session token with acr=2 and a fresh auth_time, as if the
// user had just completed MFA. Management writes sit behind RequireStepUp;
// enrolling a real factor is its own test, not a precondition of every one.
// The issuer is config.AppPublicHostname, the only one the validator accepts.
func StepUp(token string) (string, error) {
	c, err := jwt.ValidateAccessTokenWithContext(context.Background(), token)
	if err != nil {
		return "", err
	}
	s := func(k string) string { v, _ := c[k].(string); return v }
	return jwt.GenerateAccessTokenWithOptions(s("sub"), s("scope"), config.AppPublicHostname, s("aud"),
		s("client_id"), s("provider_id"), &jwt.AccessTokenOptions{
			ACR: jwt.ACRLevel2, AMR: []string{"pwd", "otp"}, AuthTime: time.Now(), SessionID: s("sid"),
		})
}
