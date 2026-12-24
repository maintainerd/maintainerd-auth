//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

var agentSeq atomic.Int32

// agent is one user agent: its own client IP (X-Forwarded-For through the
// trusted loopback hop) and, when it is a browser, its own cookie store.
//
// The harness serves plain http, and every auth cookie is Secure (__Host-), so
// a standard cookie jar would never send them back. The agent keeps cookies by
// name and replays them itself, and on unsafe methods echoes the __Host-csrf
// cookie in X-CSRF-Token exactly as the hosted login's axios client does.
type agent struct {
	t       *testing.T
	ip      string
	cookies map[string]*http.Cookie
	// setCookies is every Set-Cookie seen, in order, for attribute assertions.
	setCookies []*http.Cookie
}

func newAgent(t *testing.T) *agent {
	n := agentSeq.Add(1)
	return &agent{t: t, ip: fmt.Sprintf("198.51.100.%d", n%250+1), cookies: map[string]*http.Cookie{}}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

// data returns the standard envelope's data, or the body for RFC-shaped
// responses that are not enveloped.
func (r response) data() []byte {
	var e harness.Envelope
	if json.Unmarshal(r.body, &e) == nil && len(e.Data) > 0 && string(e.Data) != "null" {
		return e.Data
	}
	return r.body
}

func (r response) decode(t *testing.T, v any) {
	t.Helper()
	require.NoError(t, json.Unmarshal(r.data(), v), string(r.body))
}

// do sends one request. body is nil, url.Values (form) or a JSON value.
// Extra headers are given as alternating name, value pairs.
func (a *agent) do(method, rawURL, bearer string, body any, headers ...string) response {
	a.t.Helper()
	var r io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case url.Values:
		r, contentType = strings.NewReader(b.Encode()), "application/x-www-form-urlencoded"
	default:
		buf, err := json.Marshal(b)
		require.NoError(a.t, err)
		r, contentType = bytes.NewReader(buf), "application/json"
	}
	req, err := http.NewRequestWithContext(context.Background(), method, rawURL, r)
	require.NoError(a.t, err)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("X-Forwarded-For", a.ip)
	for _, c := range a.cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	if c, ok := a.cookies["__Host-csrf"]; ok && method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
		req.Header.Set("X-CSRF-Token", c.Value)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	require.NoError(a.t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(a.t, err)
	for _, c := range resp.Cookies() {
		a.setCookies = append(a.setCookies, c)
		if c.MaxAge < 0 || c.Value == "" {
			delete(a.cookies, c.Name)
			continue
		}
		a.cookies[c.Name] = c
	}
	return response{status: resp.StatusCode, header: resp.Header, body: out}
}

// lastSetCookie returns the most recent Set-Cookie for name.
func (a *agent) lastSetCookie(name string) *http.Cookie {
	for i := len(a.setCookies) - 1; i >= 0; i-- {
		if a.setCookies[i].Name == name {
			return a.setCookies[i]
		}
	}
	return nil
}

func pub(path string) string      { return env.Public.URL + path }
func internal(path string) string { return env.Internal.URL + path }

// admin returns the bootstrap admin and a step-up (acr=2) operator token for
// the management API, signed in through the real public login.
func admin(t *testing.T) (*harness.Admin, string) {
	t.Helper()
	adm, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	a := newAgent(t)
	res := a.do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(adm.ConsoleClientID)), "",
		map[string]string{"username": adm.Username, "password": adm.Password})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	res.decode(t, &tok)
	op, err := harness.StepUp(tok.AccessToken)
	require.NoError(t, err)
	return adm, op
}

// clientSpec is what a test registers on the control plane.
type clientSpec struct {
	name, clientType, authMethod string
	grants, scopes               []string
	redirectURIs, corsOrigins    []string
	logoutURIs                   []string
	domain                       string
	config                       map[string]any // extra client config, e.g. "jwks"
}

type registered struct {
	UUID     string // management handle
	ClientID string // OAuth client_id
	Secret   string // only for confidential clients, shown once at creation
}

// registerClient creates a client through POST /api/v1/clients and adds its
// URIs, the way an operator does in the console.
func registerClient(t *testing.T, op string, adm *harness.Admin, s clientSpec) registered {
	t.Helper()
	a := newAgent(t)
	if s.domain == "" {
		s.domain = "app.external.test"
	}
	cfg := map[string]any{"grant_types": s.grants, "token_endpoint_auth_method": s.authMethod, "allowed_scopes": s.scopes}
	for k, v := range s.config {
		cfg[k] = v
	}
	res := a.do(http.MethodPost, internal("/api/v1/clients"), op, map[string]any{
		"name": fmt.Sprintf("%s-%d", s.name, agentSeq.Add(1)), "display_name": "E2E client " + s.name, "client_type": s.clientType, "domain": s.domain, "status": "active",
		"config": cfg, "identity_provider_id": adm.IdentityProvUUID,
	})
	require.Equal(t, http.StatusCreated, res.status, string(res.body))
	var out struct {
		Client struct {
			UUID       string `json:"client_id"`
			Identifier string `json:"identifier"`
		} `json:"client"`
		Credentials struct {
			ClientSecret string `json:"client_secret"`
		} `json:"credentials"`
	}
	res.decode(t, &out)
	reg := registered{UUID: out.Client.UUID, ClientID: out.Client.Identifier, Secret: out.Credentials.ClientSecret}
	require.NotEmpty(t, reg.ClientID, string(res.body))
	for typ, uris := range map[string][]string{"redirect_uri": s.redirectURIs, "cors_origin_uri": s.corsOrigins, "logout_uri": s.logoutURIs} {
		for _, u := range uris {
			res := a.do(http.MethodPost, internal("/api/v1/clients/"+reg.UUID+"/uris"), op, map[string]string{"uri": u, "type": typ})
			require.Contains(t, []int{http.StatusOK, http.StatusCreated}, res.status, string(res.body))
		}
	}
	return reg
}

// identityClientID is the system tenant's seeded hosted-login (auth-identity)
// client: the first-party client a browser session on the identity app belongs
// to. Every tenant gets its own client with this name (secondTenantClient makes
// more), so the lookup must name the tenant; without it the row returned was
// whichever Postgres produced first and, once a second tenant existed, logins
// went to that tenant, where the test's users are unknown (401).
func identityClientID(t *testing.T) string {
	t.Helper()
	var id string
	require.NoError(t, env.DB.Raw(`SELECT c.identifier FROM clients c JOIN tenants t ON t.tenant_id = c.tenant_id
		WHERE t.is_system AND c.is_system AND c.name = ?`, shared.SystemClientNameAuthIdentity).Scan(&id).Error)
	require.NotEmpty(t, id)
	return id
}

// hostedLogin signs the admin in on the hosted login (auth-identity client).
func hostedLogin(t *testing.T, adm *harness.Admin) *agent {
	t.Helper()
	return browserLogin(t, identityClientID(t), adm.Username, adm.Password)
}

// browserLogin signs a user in with cookie delivery, as the identity app
// does, and returns the browser holding that session.
func browserLogin(t *testing.T, clientID, username, password string) *agent {
	t.Helper()
	b := newAgent(t)
	res := b.do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(clientID)), "",
		map[string]string{"username": username, "password": password}, "X-Token-Delivery", "cookie")
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	require.Contains(t, b.cookies, "__Host-access_token", "login delivered no session cookie: %s", res.body)
	// The account pages' first safe request issues the CSRF cookie (the
	// bootstrap admin has no profile row, so this answers 404; the cookie is
	// set before the handler runs).
	b.do(http.MethodGet, pub("/api/v1/profile"), "", nil)
	require.Contains(t, b.cookies, "__Host-csrf")
	return b
}
