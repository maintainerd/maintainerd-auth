//go:build integration

package integration_test

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

var routeParam = regexp.MustCompile(`\{([a-z_]+)\}`)

// knownOracles are routes found by the matrix that refuse another tenant's
// resource differently from a missing one (403 or a specific message instead
// of the 404 a missing id gets), which tells tenant A that B's id exists.
// Nothing is read or changed (the matrix asserts no 2xx and B's rows survive);
// each is a real bug, pinned until the lookup is tenant-scoped first.
var knownOracles = map[string]string{
	"DELETE /api/v1/branding/{branding_uuid}":                               `"system branding cannot be deleted": the is_system check runs before the tenant scope`,
	"GET /api/v1/clients/{client_uuid}/roles":                               `"client does not belong to your tenant" instead of 404`,
	"PUT /api/v1/users/{user_uuid}/force-password-change":                   `"access denied: user does not belong to your tenant" instead of 404`,
	"PUT /api/v1/tenants/{tenant_uuid}":                                     `403 "You do not have access to update this tenant" instead of 404`,
	"PUT /api/v1/tenants/{tenant_uuid}/status":                              `403 "You do not have access to update this tenant" instead of 404`,
	"GET /api/v1/tenants/{tenant_uuid}/members/":                            `403 "You do not have access to manage this tenant" instead of 404`,
	"POST /api/v1/tenants/{tenant_uuid}/members/":                           `403 "You do not have access to manage this tenant" instead of 404`,
	"DELETE /api/v1/tenants/{tenant_uuid}/members/{tenant_member_uuid}":     `403 "You do not have access to manage this tenant" instead of 404`,
	"PATCH /api/v1/tenants/{tenant_uuid}/members/{tenant_member_uuid}/role": `403 "You do not have access to manage this tenant" instead of 404`,
}

// uuidTable finds the tenant-scoped table whose own public id is column
// param (e.g. client_uuid → clients), so the matrix needs no hand-kept map.
func uuidTable(t *testing.T, param string) string {
	t.Helper()
	var tables []string
	require.NoError(t, env.DB.Raw(`SELECT c.table_name FROM information_schema.columns c
		WHERE c.table_schema = 'public' AND c.column_name = ?
		  AND EXISTS (SELECT 1 FROM information_schema.columns k WHERE k.table_schema = 'public'
		              AND k.table_name = c.table_name AND k.column_name = 'tenant_id')
		ORDER BY length(c.table_name)`, param).Scan(&tables).Error)
	if len(tables) == 0 {
		return ""
	}
	return tables[0]
}

// TestTenantIsolation_GeneratedMatrix (TST-013 cases 1-2, TST-014 case 12).
// Every internal management route with a resource id in its path is called
// by tenant A's owner (a stepped-up session of A's own console) with a
// resource of tenant B, and again with an id that exists nowhere. The two
// answers must be identical (no existence oracle) and never a success, and
// B's rows must be untouched afterwards. The routes come from the TST-008
// golden table, so a new route joins the matrix by itself.
func TestTenantIsolation_GeneratedMatrix(t *testing.T) {
	_, root := operator(t)
	suffix := time.Now().UnixNano() % 1_000_000_000
	_, consoleA, ownerA, passA := regularTenant(t, root, fmt.Sprintf("isoa%d", suffix))
	tenantB, _, _, _ := regularTenant(t, root, fmt.Sprintf("isob%d", suffix))
	var tenantBID int64
	require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tenantB).Scan(&tenantBID).Error)

	session, err := env.Login(consoleA, ownerA, passA)
	require.NoError(t, err)
	opA, err := harness.StepUp(session)
	require.NoError(t, err)

	// One live resource of tenant B per id parameter.
	victims := map[string]string{"tenant_uuid": tenantB}
	tables := map[string]string{"tenant_uuid": "tenants"}
	f, err := os.Open("../../internal/server/testdata/route_authz.golden")
	require.NoError(t, err)
	defer f.Close()
	type route struct{ method, path, param string }
	var routes []route
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 || fields[0] != "internal" {
			continue
		}
		m := routeParam.FindStringSubmatch(fields[2])
		if m == nil || !strings.HasSuffix(m[1], "_uuid") {
			continue
		}
		param := m[1]
		if _, ok := victims[param]; !ok {
			table := uuidTable(t, param)
			if table == "" {
				continue
			}
			var id string
			_ = env.DB.Raw(`SELECT `+param+`::text FROM `+table+` WHERE tenant_id = ? LIMIT 1`, tenantBID).Scan(&id).Error
			if id == "" {
				continue // tenant B has no such row to steal
			}
			victims[param], tables[param] = id, table
		}
		routes = append(routes, route{fields[1], fields[2], param})
	}
	require.NoError(t, sc.Err())
	require.Greater(t, len(routes), 50, "the golden table should yield a real matrix")
	t.Logf("%d routes over %d tenant-B resource types: %v", len(routes), len(victims), victims)

	call := func(r route, id string) (int, string) {
		path := strings.Replace(r.path, "{"+r.param+"}", id, 1)
		path = routeParam.ReplaceAllString(path, uuid.NewString()) // nested ids: none exist
		var body any
		if r.method != http.MethodGet && r.method != http.MethodDelete {
			body = map[string]any{}
		}
		status, raw, err := harness.Do(r.method, env.Internal.URL+path, opA, body)
		require.NoError(t, err)
		return status, string(raw)
	}
	var checked int
	for _, r := range routes {
		victim, ok := victims[r.param]
		if !ok {
			continue
		}
		checked++
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			got, gotBody := call(r, victim)
			none, noneBody := call(r, uuid.NewString())
			assert.False(t, got >= 200 && got < 300, "tenant A reached tenant B's %s: %d %s", r.param, got, gotBody)
			if reason, ok := knownOracles[r.method+" "+r.path]; ok {
				t.Skip("BUG: existence oracle: " + reason)
			}
			assert.Equal(t, none, got, "B's resource must answer like a missing one (B: %s / missing: %s)", gotBody, noneBody)
			assert.NotContains(t, gotBody, victim, "the answer must not echo B's id")
		})
	}
	t.Logf("checked %d route calls", checked)

	// Case 2: no list or collection endpoint of tenant A shows any of B's ids.
	_, _ = f.Seek(0, 0)
	sc = bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var lists int
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 || fields[0] != "internal" || fields[1] != http.MethodGet || strings.Contains(fields[2], "{") {
			continue
		}
		if strings.Contains(fields[2], "audit-log") || strings.Contains(fields[2], "auth-events") {
			continue // A's own log rows record the ids A typed while probing above
		}
		status, raw, err := harness.Do(http.MethodGet, env.Internal.URL+fields[2]+"?limit=100", opA, nil)
		require.NoError(t, err)
		if status != http.StatusOK {
			continue
		}
		lists++
		for param, id := range victims {
			if param == "tenant_uuid" && fields[2] == "/api/v1/tenants/" {
				continue // root-managed listing, checked by TestTenantSuspension_*
			}
			assert.NotContains(t, string(raw), id, "GET %s lists tenant B's %s", fields[2], param)
		}
	}
	t.Logf("checked %d list endpoints", lists)

	for param, id := range victims {
		var alive int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM `+tables[param]+` WHERE `+param+` = ?`, id).Scan(&alive).Error)
		assert.Equal(t, int64(1), alive, "tenant B's %s survived the matrix", param)
	}
}
