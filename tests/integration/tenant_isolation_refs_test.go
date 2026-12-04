//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// tenantPair is two fresh regular tenants, each with a stepped-up owner.
type tenantPair struct {
	slugA, slugB         string
	idA, idB             int64
	uuidA, uuidB         string
	opA, opB             string // step-up management tokens of each owner
	consoleA, ownerA     string
	passA                string
	identityA, identityB string // each tenant's seeded hosted-login client_id
}

func newTenantPair(t *testing.T, prefix string) tenantPair {
	t.Helper()
	_, root := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	p := tenantPair{slugA: fmt.Sprintf("%sa%d", prefix, n), slugB: fmt.Sprintf("%sb%d", prefix, n)}
	p.uuidA, p.consoleA, p.ownerA, p.passA = regularTenant(t, root, p.slugA)
	session, err := env.Login(p.consoleA, p.ownerA, p.passA)
	require.NoError(t, err)
	p.opA, err = harness.StepUp(session)
	require.NoError(t, err)
	p.uuidB, p.idB, p.opB = tenantOwnerToken(t, root, p.slugB)
	p.idA = scalarInt(t, `SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, p.uuidA)
	p.identityA = scalar(t, `SELECT identifier FROM clients WHERE tenant_id = ? AND is_system AND name = ?`, p.idA, shared.SystemClientNameAuthIdentity)
	p.identityB = scalar(t, `SELECT identifier FROM clients WHERE tenant_id = ? AND is_system AND name = ?`, p.idB, shared.SystemClientNameAuthIdentity)
	return p
}

func scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v string
	require.NoError(t, env.DB.Raw(sql, args...).Scan(&v).Error)
	require.NotEmpty(t, v, "fixture query returned nothing: %s %v", sql, args)
	return v
}

func scalarInt(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var v int64
	require.NoError(t, env.DB.Raw(sql, args...).Scan(&v).Error)
	return v
}

// created posts body as op and returns the "<key>" field of the created object.
func created(t *testing.T, op, path, key string, body any) string {
	t.Helper()
	status, raw, err := harness.Do(http.MethodPost, env.Internal.URL+path, op, body)
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(raw))
	var out map[string]any
	require.NoError(t, json.Unmarshal(unwrap(raw), &out))
	id, _ := out[key].(string)
	require.NotEmpty(t, id, string(raw))
	return id
}

func policyBody(name string) map[string]any {
	return map[string]any{"name": name, "version": "v1", "status": "active",
		"document": map[string]any{"version": "v1", "statement": []map[string]any{{"effect": "allow", "action": []string{"user:read"}, "resource": []string{"auth:*"}}}}}
}

// TestTenantIsolation_ForeignReferencesOnCreate (TST-013 case 3): tenant A's
// owner binds or creates something in A that names one of tenant B's
// resources in the body or path. It must fail exactly like an id that exists
// nowhere (no existence oracle) and create no row; the same request naming A's
// own resource succeeds, so the refusal is the tenant check and nothing else.
func TestTenantIsolation_ForeignReferencesOnCreate(t *testing.T) {
	p := newTenantPair(t, "ref")
	n := time.Now().UnixNano() % 1_000_000_000

	roleA := created(t, p.opA, "/api/v1/roles/", "role_id", map[string]any{"name": fmt.Sprintf("ref-role-%d", n), "description": "TST-013", "status": "active"})
	policyA := created(t, p.opA, "/api/v1/policies/", "policy_id", policyBody(fmt.Sprintf("ref-pol-a-%d", n)))
	policyB := created(t, p.opB, "/api/v1/policies/", "policy_id", policyBody(fmt.Sprintf("ref-pol-b-%d", n)))

	inA := func(sql string) string { return scalar(t, sql, p.idA) }
	inB := func(sql string) string { return scalar(t, sql, p.idB) }
	const (
		perm = `SELECT permission_uuid::text FROM permissions WHERE tenant_id = ? ORDER BY permission_id LIMIT 1`
		role = `SELECT role_uuid::text FROM roles WHERE tenant_id = ? ORDER BY role_id LIMIT 1`
		api  = `SELECT api_uuid::text FROM apis WHERE tenant_id = ? ORDER BY api_id LIMIT 1`
		idp  = `SELECT identity_provider_uuid::text FROM identity_providers WHERE tenant_id = ? ORDER BY identity_provider_id LIMIT 1`
		svc  = `SELECT service_uuid::text FROM services WHERE tenant_id = ? ORDER BY service_id LIMIT 1`
		flow = `SELECT registration_flow_uuid::text FROM registration_flows WHERE tenant_id = ? ORDER BY registration_flow_id LIMIT 1`
	)
	// Not the owner: a role change revokes the target's sessions, opA included.
	userA, _ := createUser(t, p.opA, fmt.Sprintf("ref-user-%d", n))
	clientA := scalar(t, `SELECT client_uuid::text FROM clients WHERE tenant_id = ? AND identifier = ?`, p.idA, p.identityA)
	svcA := inA(svc)
	// A custom flow: the seeded ones are system flows, which refuse role changes.
	flowA := created(t, p.opA, "/api/v1/registration_flows/", "registration_flow_id", map[string]any{"name": fmt.Sprintf("ref-flow-%d", n), "description": "TST-013", "client_id": clientA})

	spa := func(id string) any {
		return map[string]any{"name": "ref-spa-" + uuid.NewString()[:8], "display_name": "Ref SPA client", "client_type": "spa",
			"domain": "ref.external.test", "status": "active", "identity_provider_id": id,
			"config": map[string]any{"grant_types": []string{"authorization_code"}, "token_endpoint_auth_method": "none", "allowed_scopes": []string{"openid"}}}
	}
	cases := []struct {
		name, table   string
		path          func(id string) string
		body          func(id string) any
		foreign, mine string // mine == "": no positive control for this route
	}{
		{"role binds B's permission", "role_permissions",
			func(string) string { return "/api/v1/roles/" + roleA + "/permissions" },
			func(id string) any { return map[string]any{"permissions": []string{id}} }, inB(perm), inA(perm)},
		{"role attaches B's policy", "role_policies",
			func(id string) string { return "/api/v1/roles/" + roleA + "/policies/" + id },
			func(string) any { return map[string]any{} }, policyB, policyA},
		{"service attaches B's policy", "service_policies",
			func(id string) string { return "/api/v1/services/" + svcA + "/policies/" + id },
			func(string) any { return map[string]any{} }, policyB, policyA},
		{"user gets B's role", "user_roles",
			func(string) string { return "/api/v1/users/" + userA + "/roles" },
			func(id string) any { return map[string]any{"role_ids": []string{id}} }, inB(role), roleA},
		{"client gets B's role", "client_roles",
			func(string) string { return "/api/v1/clients/" + clientA + "/roles" },
			func(id string) any { return map[string]any{"role_id": id} }, inB(role), roleA},
		{"client gets B's API", "client_apis",
			func(string) string { return "/api/v1/clients/" + clientA + "/apis" },
			func(id string) any { return map[string]any{"api_ids": []string{id}} }, inB(api), ""},
		{"client connects B's identity provider", "client_identity_providers",
			func(string) string { return "/api/v1/clients/" + clientA + "/identity_providers" },
			func(id string) any { return map[string]any{"identity_provider_id": id} }, inB(idp), ""},
		{"registration flow gets B's role", "registration_flow_roles",
			func(string) string { return "/api/v1/registration_flows/" + flowA + "/roles/" },
			func(id string) any { return map[string]any{"role_ids": []string{id}} }, inB(role), ""}, // A's owner holds only system roles, which a flow may not grant
		{"invite through B's registration flow", "invites",
			func(string) string { return "/api/v1/invite/" },
			func(id string) any {
				return map[string]any{"email": "ref-" + uuid.NewString()[:8] + "@integration.test", "registration_flow_id": id}
			}, inB(flow), ""},
		{"permission under B's API", "permissions",
			func(string) string { return "/api/v1/permissions/" },
			func(id string) any {
				return map[string]any{"name": "ref" + uuid.NewString()[:6] + ":read", "description": "TST-013", "status": "active", "api_id": id}
			}, inB(api), ""},
		{"client on B's identity provider", "clients",
			func(string) string { return "/api/v1/clients/" }, spa, inB(idp), inA(idp)},
		{"API under B's service", "apis",
			func(string) string { return "/api/v1/apis/" },
			func(id string) any {
				name := "ref-api-" + uuid.NewString()[:8]
				return map[string]any{"name": name, "display_name": name, "description": "TST-013", "status": "active", "service_id": id}
			}, inB(svc), svcA},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := func() int64 { return scalarInt(t, `SELECT count(*) FROM `+c.table) }
			before := rows()
			call := func(id string) (int, string) {
				status, raw, err := harness.Do(http.MethodPost, env.Internal.URL+c.path(id), p.opA, c.body(id))
				require.NoError(t, err)
				return status, string(raw)
			}
			got, gotBody := call(c.foreign)
			missing := uuid.NewString()
			none, noneBody := call(missing)
			require.NotEqual(t, http.StatusUnauthorized, got, "A's own session must reach the handler: %s", gotBody)
			assert.False(t, got >= 200 && got < 300, "A bound B's resource: %d %s", got, gotBody)
			assert.Equal(t, none, got, "B's id must answer like a missing one (B: %s / missing: %s)", gotBody, noneBody)
			// Byte-identical apart from the id itself: no wording tells them apart.
			assert.Equal(t, strings.ReplaceAll(noneBody, missing, "<id>"), strings.ReplaceAll(gotBody, c.foreign, "<id>"),
				"B's id must read exactly like a missing one")
			assert.NotContains(t, strings.ToLower(gotBody), "belong", "the answer must not name the tenant boundary")
			assert.Equal(t, before, rows(), "no %s row may be created", c.table)
			if c.mine != "" {
				ok, okBody := call(c.mine)
				assert.True(t, ok >= 200 && ok < 300, "control with A's own resource must succeed: %d %s", ok, okBody)
			}
		})
	}
}

// hostDo is harness.Do with an explicit Host header (the tenant subdomain).
func hostDo(t *testing.T, method, rawURL, host, bearer string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, rawURL, nil)
	require.NoError(t, err)
	req.Host = host
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

// TestTenantIsolation_PublicSurfaceAndHostSpoofing (TST-013 cases 5 and 6).
// Case 5: the public login takes the tenant from client_id only, so naming
// tenant B in tenant_id next to A's client is refused, not resolved. Case 6:
// /oauth/authorize binds the client to the tenant of the request host and of
// the session. A's client on B's subdomain, and B's client driven by A's
// session on B's subdomain, are both refused with no code; the same request
// on A's own subdomain succeeds.
func TestTenantIsolation_PublicSurfaceAndHostSpoofing(t *testing.T) {
	p := newTenantPair(t, "host")

	for _, tenantParam := range []string{p.slugB, p.uuidB} {
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(p.identityA)+"&tenant_id="+url.QueryEscape(tenantParam), "",
			map[string]string{"username": p.ownerA, "password": p.passA})
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, status, "tenant_id=%s next to A's client: %s", tenantParam, body)
		assert.NotContains(t, string(body), "access_token")
	}

	session, err := env.Login(p.consoleA, p.ownerA, p.passA)
	require.NoError(t, err)
	host := func(slug string) string {
		u, _ := url.Parse(shared.FrontendURL(shared.FrontendSurfaceIdentity, slug, false, ""))
		return u.Host
	}
	authorize := func(clientID, slug, onHost string) (int, string) {
		verifier := "host-spoof-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
		q := url.Values{"response_type": {"code"}, "client_id": {clientID},
			"redirect_uri": {shared.FrontendURL(shared.FrontendSurfaceIdentity, slug, false, "/callback")},
			"scope":        {"openid"}, "state": {"s"}, "nonce": {"n"},
			"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
		return hostDo(t, http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), onHost, session)
	}

	status, body := authorize(p.identityA, p.slugA, host(p.slugA))
	require.Equal(t, http.StatusOK, status, "control: A's client on A's own host: %s", body)
	require.True(t, strings.Contains(body, "code=") || strings.Contains(body, "consent_challenge"),
		"control: A's own host proceeds to a code or consent: %s", body)

	// A's client on B's subdomain is not served there: the answer only sends the
	// browser back to A's own login host, with no code and no consent.
	status, body = authorize(p.identityA, p.slugA, host(p.slugB))
	var bounce struct {
		Data struct {
			RedirectURI string `json:"redirect_uri"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(body), &bounce)
	assert.True(t, strings.HasPrefix(bounce.Data.RedirectURI, "https://"+host(p.slugA)+"/oauth/authorize?"),
		"A's client on B's host must bounce to A's own host: %d %s", status, body)
	assert.NotContains(t, body, "code=", "no authorization code may be issued on B's host")
	assert.NotContains(t, body, "consent_challenge")
	assert.NotContains(t, body, host(p.slugB))

	for name, onHost := range map[string]string{"on B's host": host(p.slugB), "no tenant host": ""} {
		t.Run("B's client with A's session "+name, func(t *testing.T) {
			status, body := authorize(p.identityB, p.slugB, onHost)
			assert.NotEqual(t, http.StatusOK, status, body)
			assert.Contains(t, body, "invalid_request", body)
			assert.NotContains(t, body, "code=", "no authorization code may be issued")
			assert.NotContains(t, body, "consent_challenge")
		})
	}
}

// TestTenantIsolation_WebhookOutboxStaysInTenant (TST-013 case 11): an
// integration event of tenant A, relayed by the real outbox worker, fans out
// to A's subscribed endpoint only; tenant B's subscribe-all endpoint gets no
// delivery row.
func TestTenantIsolation_WebhookOutboxStaysInTenant(t *testing.T) {
	p := newTenantPair(t, "hook")
	endpoint := func(tenantID int64) *webhook.WebhookEndpoint {
		ep := &webhook.WebhookEndpoint{WebhookEndpointUUID: uuid.New(), TenantID: tenantID,
			URL: "https://hook.invalid/" + uuid.NewString(), SubscribeAll: true, Status: shared.StatusActive,
			TimeoutSeconds: 1, Metadata: datatypes.JSON(`{}`)}
		require.NoError(t, env.DB.Create(ep).Error)
		return ep
	}
	epA, epB := endpoint(p.idA), endpoint(p.idB)

	ev := &event.Outbox{EventID: uuid.New(), EventType: "user.created", TenantID: p.idA, Payload: datatypes.JSON(`{}`), OccurredAt: time.Now()}
	require.NoError(t, env.DB.Create(ev).Error)
	require.Eventually(t, func() bool {
		return scalarInt(t, `SELECT count(*) FROM integration_event_outbox WHERE outbox_id = ? AND webhook_delivered_at IS NOT NULL`, ev.OutboxID) == 1
	}, 30*time.Second, 200*time.Millisecond, "the relay must hand the event to the webhook arm")

	var rows []struct {
		WebhookEndpointID int64
		TenantID          int64
	}
	require.NoError(t, env.DB.Raw(`SELECT webhook_endpoint_id, tenant_id FROM webhook_delivery_history WHERE event_id = ?`, ev.EventID).Scan(&rows).Error)
	require.Len(t, rows, 1, "exactly one delivery: A's endpoint")
	assert.Equal(t, epA.WebhookEndpointID, rows[0].WebhookEndpointID)
	assert.Equal(t, p.idA, rows[0].TenantID)
	assert.Zero(t, scalarInt(t, `SELECT count(*) FROM webhook_delivery_history WHERE webhook_endpoint_id = ?`, epB.WebhookEndpointID),
		"tenant B's endpoint must never see tenant A's event")
}

// TestTenantIsolation_LogsIgnoreAQueryTenant (TST-013 case 12): tenant A's
// owner cannot read tenant B's management audit log or auth events by naming B
// in the query string; the filter is ignored and only A's rows come back.
func TestTenantIsolation_LogsIgnoreAQueryTenant(t *testing.T) {
	p := newTenantPair(t, "logs")
	// B has its own activity: a sign-in (auth event) and a policy (audit row).
	created(t, p.opB, "/api/v1/policies/", "policy_id", policyBody("logs-b-"+uuid.NewString()[:8]))
	var auditB, eventsB []string
	require.NoError(t, env.DB.Raw(`SELECT management_audit_log_uuid::text FROM management_audit_log WHERE tenant_id = ?`, p.idB).Scan(&auditB).Error)
	require.NoError(t, env.DB.Raw(`SELECT auth_event_uuid::text FROM auth_events WHERE tenant_id = ?`, p.idB).Scan(&eventsB).Error)
	require.NotEmpty(t, auditB, "fixture: B has audit rows")
	require.NotEmpty(t, eventsB, "fixture: B has auth events")

	for _, tenantParam := range []string{p.uuidB, fmt.Sprint(p.idB), p.slugB} {
		q := "?limit=100&tenant_id=" + url.QueryEscape(tenantParam) + "&tenant_uuid=" + url.QueryEscape(p.uuidB)
		for _, path := range []string{"/api/v1/management-audit-log/", "/api/v1/auth-events/", "/api/v1/auth-events/export"} {
			extra := ""
			if strings.HasSuffix(path, "export") {
				extra = "&format=json"
			}
			status, raw, err := harness.Do(http.MethodGet, env.Internal.URL+path+q+extra, p.opA, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, status, "GET %s%s: %s", path, q, raw)
			for _, id := range append(append([]string{}, auditB...), eventsB...) {
				assert.NotContains(t, string(raw), id, "GET %s with tenant_id=%s leaks B's row", path, tenantParam)
			}
		}
	}
}
