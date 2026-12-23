//go:build integration

package repository_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// sqlRecorder is a GORM logger that keeps every statement a repository sends,
// with its arguments inlined, so a test can EXPLAIN the SQL the code really runs.
type sqlRecorder struct {
	logger.Interface
	sql []string
}

func (r *sqlRecorder) LogMode(logger.LogLevel) logger.Interface { return r }
func (r *sqlRecorder) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	s, _ := fc()
	r.sql = append(r.sql, s)
}

// seedBigTenant inserts n users with identities and default profiles into a new
// tenant, then ANALYZEs, so the planner sees a table worth indexing. The rare
// tokens (qzxku in username, qzxke in email, Qzxkl as last name) each match
// n/5000 rows; phones are +1555<7 digits>.
func seedBigTenant(t *testing.T, n int) int64 {
	t.Helper()
	tenant := seedTenant(t)
	idp := seedIdP(t, tenant.tenant)
	for _, q := range []string{
		fmt.Sprintf(`INSERT INTO users (user_uuid, tenant_id, username, email, phone, status, created_at, updated_at)
			SELECT gen_random_uuid(), %d, 'user' || g || CASE WHEN g %% 5000 = 0 THEN 'qzxku' ELSE '' END,
			       'user' || g || CASE WHEN g %% 5000 = 1 THEN 'qzxke' ELSE '' END || '@list.test',
			       '+1555' || lpad(g::text, 7, '0'), 'active', now() - make_interval(secs => g), now()
			  FROM generate_series(1, %d) g`, tenant.tenant, n),
		fmt.Sprintf(`INSERT INTO user_identities (user_identity_uuid, tenant_id, user_id, identity_provider_id, sub, provider)
			SELECT gen_random_uuid(), tenant_id, user_id, %d, user_uuid::text, 'maintainerd' FROM users WHERE tenant_id = %d`, idp, tenant.tenant),
		fmt.Sprintf(`INSERT INTO profiles (profile_uuid, user_id, first_name, last_name, display_name, is_default)
			SELECT gen_random_uuid(), user_id, 'First' || user_id,
			       CASE WHEN user_id %% 5000 = 2 THEN 'Qzxkl' ELSE 'Last' || user_id END, 'User ' || user_id, true
			  FROM users WHERE tenant_id = %d`, tenant.tenant),
		`ANALYZE users`, `ANALYZE profiles`, `ANALYZE user_identities`,
	} {
		require.NoError(t, env.DB.Exec(q).Error, q)
	}
	return tenant.tenant
}

func countUsers(t *testing.T, tenant int64) int {
	t.Helper()
	var n int
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM users WHERE tenant_id = ?`, tenant).Scan(&n).Error)
	return n
}

// seqScans returns the relations a plan reads with a Seq Scan.
func seqScans(node map[string]any) []string {
	var out []string
	if node["Node Type"] == "Seq Scan" {
		out = append(out, fmt.Sprint(node["Relation Name"]))
	}
	subs, _ := node["Plans"].([]any)
	for _, s := range subs {
		out = append(out, seqScans(s.(map[string]any))...)
	}
	return out
}

func explain(t *testing.T, sql string) map[string]any {
	t.Helper()
	var raw string
	require.NoError(t, env.DB.Raw("EXPLAIN (FORMAT JSON) "+sql).Scan(&raw).Error, sql)
	var plans []map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &plans))
	return plans[0]["Plan"]
}

// TestUserList_SearchPlansUseNoSeqScan (DAT-024): the console's search, on a
// 150,000-user tenant, reads `users` and `profiles` only through indexes, in the
// page query, the capped total and the profile preload.
func TestUserList_SearchPlansUseNoSeqScan(t *testing.T) {
	tenant := seedBigTenant(t, 150000)
	for _, search := range []string{"qzxku", "qzxke", "Qzxkl", "5550012"} {
		t.Run(search, func(t *testing.T) {
			rec := &sqlRecorder{}
			repo := user.NewUserRepository(env.DB.Session(&gorm.Session{Logger: rec}))
			res, err := repo.FindPaginated(context.Background(), user.UserRepositoryGetFilter{
				TenantID: &tenant, Search: &search, Page: 1, Limit: 10,
			})
			require.NoError(t, err)
			require.NotEmpty(t, res.Data, "the seeded token must match")

			explained := 0
			for _, sql := range rec.sql {
				if !strings.HasPrefix(sql, "SELECT") || !strings.Contains(sql, "FROM \"users\"") && !strings.Contains(sql, "FROM \"profiles\"") {
					continue
				}
				explained++
				assert.Empty(t, seqScans(explain(t, sql)), "seq scan in: %s", sql)
			}
			assert.GreaterOrEqual(t, explained, 3, "count, page and profile preload are all planned")
		})
	}

	// A name filter used the same OR across a join.
	rec := &sqlRecorder{}
	repo := user.NewUserRepository(env.DB.Session(&gorm.Session{Logger: rec}))
	full := "qzxkl"
	_, err := repo.FindPaginated(context.Background(), user.UserRepositoryGetFilter{TenantID: &tenant, Fullname: &full, Page: 1, Limit: 10})
	require.NoError(t, err)
	for _, sql := range rec.sql {
		if strings.HasPrefix(sql, "SELECT") {
			assert.Empty(t, seqScans(explain(t, sql)), "seq scan in: %s", sql)
		}
	}
}

// TestUserList_TotalIsExactWhenSmallAndCappedWhenLarge (DAT-024).
func TestUserList_TotalIsExactWhenSmallAndCappedWhenLarge(t *testing.T) {
	repo := user.NewUserRepository(env.DB)
	ctx := context.Background()

	small := seedBigTenant(t, 25)
	res, err := repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &small, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, countUsers(t, small), res.Total)
	assert.False(t, res.TotalIsEstimate)
	assert.Equal(t, 3, res.TotalPages) // seedTenant adds one user of its own: 26 rows

	large := seedBigTenant(t, database.CountCap+500)
	res, err = repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &large, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, database.CountCap, res.Total)
	assert.True(t, res.TotalIsEstimate)
	assert.Len(t, res.Data, 10)

	res, err = repo.FindPaginated(pagination.WithoutTotal(ctx), user.UserRepositoryGetFilter{TenantID: &large, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, pagination.TotalOmitted, res.Total)
}

// TestUserList_PagingReturnsEveryRowOnce (DAT-024): offset pages and keyset
// pages each cover a tenant exactly once, in newest-first order, even when many
// users share a created_at.
func TestUserList_PagingReturnsEveryRowOnce(t *testing.T) {
	tenant := seedBigTenant(t, 53)
	// Ties: ten users share the newest created_at.
	require.NoError(t, env.DB.Exec(`UPDATE users SET created_at = now() + interval '1 day'
		WHERE user_id IN (SELECT user_id FROM users WHERE tenant_id = ? LIMIT 10)`, tenant).Error)
	repo := user.NewUserRepository(env.DB)
	ctx := context.Background()
	want := countUsers(t, tenant)

	check := func(t *testing.T, ids []int64) {
		t.Helper()
		seen := map[int64]bool{}
		for _, id := range ids {
			assert.False(t, seen[id], "user %d returned twice", id)
			seen[id] = true
		}
		assert.Len(t, seen, want)
	}

	t.Run("offset", func(t *testing.T) {
		var ids []int64
		for page := 1; page <= 6; page++ {
			res, err := repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Page: page, Limit: 10})
			require.NoError(t, err)
			for _, u := range res.Data {
				ids = append(ids, u.UserID)
			}
		}
		check(t, ids)
	})

	t.Run("keyset", func(t *testing.T) {
		var ids []int64
		cursor := ""
		for pages := 0; pages < 10; pages++ {
			res, err := repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Limit: 10, Cursor: cursor})
			require.NoError(t, err)
			for _, u := range res.Data {
				ids = append(ids, u.UserID)
			}
			if res.Cursor == "" {
				break
			}
			cursor = res.Cursor
		}
		check(t, ids)

		var offset []int64
		for page := 1; page <= 6; page++ {
			res, err := repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Page: page, Limit: 10})
			require.NoError(t, err)
			for _, u := range res.Data {
				offset = append(offset, u.UserID)
			}
		}
		assert.Equal(t, offset, ids, "both walks use the same order")
	})

	t.Run("a cursor needs the default order and must decode", func(t *testing.T) {
		res, err := repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Limit: 10})
		require.NoError(t, err)
		require.NotEmpty(t, res.Cursor)
		_, err = repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Limit: 10, Cursor: res.Cursor, SortBy: "username", SortOrder: "asc"})
		assert.Error(t, err)
		_, err = repo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &tenant, Limit: 10, Cursor: "not-a-cursor"})
		assert.Error(t, err)
	})
}

// TestLogin_UpdatesAreHOT (DAT-023): the update a login makes (last_login_at and
// login_count) touches no indexed column, so Postgres does every one in place,
// and the users list still shows the new values.
func TestLogin_UpdatesAreHOT(t *testing.T) {
	// Logins land on users spread over the table. 100 neighbouring rows share a
	// few pages, whose fillfactor-90 free space runs out after a handful of new
	// versions, so updates on them may leave the page whatever the indexes are.
	// Every 60th user puts at most one update on a page.
	tenant := seedBigTenant(t, 6000)
	repo := user.NewUserRepository(env.DB)
	ctx := context.Background()

	var ids []int64
	require.NoError(t, env.DB.Raw(`SELECT user_id FROM (SELECT user_id, row_number() OVER (ORDER BY user_id) AS rn FROM users WHERE tenant_id = ?) s WHERE rn % 60 = 0 ORDER BY user_id LIMIT 100`, tenant).Scan(&ids).Error)
	require.Len(t, ids, 100)

	type counters struct{ Upd, Hot int64 }
	read := func() counters {
		var c counters
		require.NoError(t, env.DB.Raw(`SELECT n_tup_upd AS upd, n_tup_hot_upd AS hot FROM pg_stat_user_tables WHERE relname = 'users'`).Scan(&c).Error)
		return c
	}
	// Statistics arrive late: let earlier tests' updates land so they are not
	// counted as this test's.
	before := read()
	require.Eventually(t, func() bool {
		time.Sleep(1500 * time.Millisecond)
		now := read()
		settled := now == before
		before = now
		return settled
	}, 30*time.Second, time.Millisecond)

	now := time.Now()
	for _, id := range ids { // the exact update authn.updateLoginTimestamps issues
		_, err := repo.UpdateByID(ctx, id, map[string]any{"last_login_at": now, "login_count": gorm.Expr("login_count + 1")})
		require.NoError(t, err)
	}

	// Statistics reach the shared view asynchronously; wait for all 100.
	var after counters
	require.Eventually(t, func() bool {
		after = read()
		return after.Upd-before.Upd >= 100
	}, 15*time.Second, 200*time.Millisecond, "pg_stat_user_tables never showed the updates")
	assert.EqualValues(t, 100, after.Upd-before.Upd)
	assert.EqualValues(t, 100, after.Hot-before.Hot, "every login update must be HOT")

	var logged struct{ N, Once int64 }
	require.NoError(t, env.DB.Raw(`SELECT count(*) AS n, count(*) FILTER (WHERE login_count = 1) AS once FROM users WHERE tenant_id = ? AND last_login_at IS NOT NULL`, tenant).Scan(&logged).Error)
	assert.EqualValues(t, 100, logged.N)
	assert.EqualValues(t, 100, logged.Once)
}
