//go:build integration

package repository_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// explainAnalyze runs sql under EXPLAIN (ANALYZE, FORMAT JSON) and returns its plan.
func explainAnalyze(t *testing.T, sql string) map[string]any {
	t.Helper()
	var raw string
	require.NoError(t, env.DB.Raw("EXPLAIN (ANALYZE, FORMAT JSON) "+sql).Scan(&raw).Error, sql)
	var plans []map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &plans))
	return plans[0]["Plan"].(map[string]any)
}

// explainText is the text EXPLAIN (ANALYZE, BUFFERS) of sql, logged when a plan
// assertion fails so a regression can be read from the CI log.
func explainText(t *testing.T, sql string) string {
	t.Helper()
	var lines []string
	require.NoError(t, env.DB.Raw("EXPLAIN (ANALYZE, BUFFERS) "+sql).Scan(&lines).Error, sql)
	return strings.Join(lines, "\n")
}

// rowsRead is the largest number of rows any node of the plan walked over all
// its loops, the rows its filter dropped included: how much of a table the
// statement read.
func rowsRead(node map[string]any) float64 {
	rows, _ := node["Actual Rows"].(float64)
	removed, _ := node["Rows Removed by Filter"].(float64)
	loops, _ := node["Actual Loops"].(float64)
	most := (rows + removed) * loops
	subs, _ := node["Plans"].([]any)
	for _, s := range subs {
		most = max(most, rowsRead(s.(map[string]any)))
	}
	return most
}

// TestAuthEventList_CountStopsAtTheCap (DAT-025): the auth-event list of a
// tenant with three times database.CountCap events returns a capped total
// marked as an estimate, and its count stops near the cap. The exact count it
// replaced read all 30,000 of them (and every other tenant's in a seq scan) on
// each call. Other tests' events share the partition, so a scan may filter a
// few of them: the bound leaves room for that, not for the tenant's 30,000.
func TestAuthEventList_CountStopsAtTheCap(t *testing.T) {
	small, large := seedTenant(t), seedTenant(t)
	for tenant, n := range map[int64]int{small.tenant: 25, large.tenant: 3 * database.CountCap} {
		require.NoError(t, env.DB.Exec(`INSERT INTO auth_events (tenant_id, ip_address, category, event_type, severity, result)
			SELECT ?, '10.0.0.1', 'AUTHN', 'authn_login_success', 'INFO', 'success' FROM generate_series(1, ?)`, tenant, n).Error)
	}
	require.NoError(t, env.DB.Exec(`ANALYZE auth_events`).Error)

	repo := authevent.NewAuthEventRepository(env.DB)
	res, err := repo.FindPaginated(context.Background(), authevent.AuthEventRepositoryGetFilter{TenantID: &small.tenant, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 25, res.Total)
	assert.False(t, res.TotalIsEstimate)
	assert.Equal(t, 3, res.TotalPages)

	rec := &sqlRecorder{}
	repo = authevent.NewAuthEventRepository(env.DB.Session(&gorm.Session{Logger: rec}))
	res, err = repo.FindPaginated(context.Background(), authevent.AuthEventRepositoryGetFilter{TenantID: &large.tenant, Page: 1, Limit: 50})
	require.NoError(t, err)
	assert.EqualValues(t, database.CountCap, res.Total)
	assert.True(t, res.TotalIsEstimate)
	assert.Equal(t, database.CountCap/50, res.TotalPages)
	assert.Len(t, res.Data, 50)

	counted := false
	for _, sql := range rec.sql {
		if strings.HasPrefix(sql, "SELECT count(*)") {
			counted = true
			assert.LessOrEqual(t, rowsRead(explainAnalyze(t, sql)), float64(2*(database.CountCap+1)), "the count walks past the cap: %s", sql)
		}
	}
	assert.True(t, counted, "the list counts its total")
}

// TestUserList_FirstPageIsBounded (DAT-026): the default first page of a tenant
// (no search, newest first), its capped count and the keyset page after it stay
// inside the tenant. The planned tenant's users have the higher ids and the
// older created_at, as for a tenant that signed up before another one grew. The
// old plans walked the other tenant's users in id order (the count's merge) or
// newest first (the page): 160,002 and 86,485 rows here, and 1,010,002 and
// 1,000,052 at 1.1M users, where the first page cost about 1.1 s.
//
// The plans are checked twice: freshly loaded, before any vacuum has set the
// visibility map (as in CI, where the test finishes before autovacuum wakes),
// and after a VACUUM (as on a settled production table). An index-only scan is
// costed cheap only in the second state, and with the IN semi-join the first
// one merged over idx_user_identities_user_id and users_pkey with tenant_id as
// a filter: 160,002 rows for the capped count.
func TestUserList_FirstPageIsBounded(t *testing.T) {
	for _, table := range []string{"users", "user_identities"} {
		require.NoError(t, env.DB.Exec(`ALTER TABLE `+table+` SET (autovacuum_enabled = off)`).Error)
		t.Cleanup(func() { env.DB.Exec(`ALTER TABLE ` + table + ` RESET (autovacuum_enabled)`) })
	}
	other := seedBigTenant(t, 150000)
	tenant := seedBigTenant(t, 100000)
	require.NoError(t, env.DB.Exec(`UPDATE users SET created_at = created_at - interval '1 day' WHERE tenant_id = ?`, tenant).Error)
	require.NoError(t, env.DB.Exec(`ANALYZE users`).Error)

	t.Run("fresh", func(t *testing.T) { assertFirstPageBounded(t, tenant, other) })
	require.NoError(t, env.DB.Exec(`VACUUM (ANALYZE) users, user_identities`).Error)
	t.Run("vacuumed", func(t *testing.T) { assertFirstPageBounded(t, tenant, other) })
}

func assertFirstPageBounded(t *testing.T, tenant, other int64) {
	rec := &sqlRecorder{}
	repo := user.NewUserRepository(env.DB.Session(&gorm.Session{Logger: rec}))
	res, err := repo.FindPaginated(context.Background(), user.UserRepositoryGetFilter{TenantID: &tenant, Page: 1, Limit: 50})
	require.NoError(t, err)
	require.Len(t, res.Data, 50)
	assert.True(t, res.TotalIsEstimate)
	require.NotEmpty(t, res.Cursor)
	for _, u := range res.Data {
		require.NotEqual(t, other, u.TenantID, "another tenant's user listed")
	}
	// The keyset page after it, as deep pages use.
	_, err = repo.FindPaginated(context.Background(), user.UserRepositoryGetFilter{TenantID: &tenant, Cursor: res.Cursor, Limit: 50})
	require.NoError(t, err)

	planned := 0
	for _, sql := range rec.sql {
		if !strings.HasPrefix(sql, "SELECT") || !strings.Contains(sql, `FROM "users"`) {
			continue
		}
		planned++
		plan := explainAnalyze(t, sql)
		ok := assert.Empty(t, seqScans(plan), "seq scan in: %s", sql)
		ok = assert.LessOrEqual(t, rowsRead(plan), float64(database.CountCap+1+50), "walks past the tenant: %s", sql) && ok
		if !ok {
			t.Logf("plan of %s\n%s", sql, explainText(t, sql))
		}
	}
	assert.Equal(t, 4, planned, "the capped count and the page, then both again after the cursor")
}
