//go:build load

// Package load_test holds the load tier: query plans checked against a
// production-sized database (DAT-011 test-plan row 3).
//
// TestHotPathPlans seeds about one million users across four tenants, with
// proportional profiles, identities, sessions, refresh tokens, authorization
// codes and auth events, on the real migrations. It then captures the SQL the
// real repositories send (a GORM dry-run session, never hand-written SQL),
// runs EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) on it, and fails if a plan
// sequentially scans a large table or misses the index the query relies on.
//
//	go test -tags load -run TestHotPathPlans -timeout 60m -v ./tests/load/
//
// LOAD_USERS overrides the user count (default 1,000,000).
package load_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// largeTables are the tables the seed fills with hundreds of thousands of
// rows; a sequential scan of any of them on a hot path is a regression.
var largeTables = map[string]bool{
	"users": true, "user_identities": true, "profiles": true, "user_sessions": true,
	"oauth_refresh_tokens": true, "oauth_authorization_codes": true, "auth_events": true,
}

// seeded is what the plan checks need to address real rows.
type seeded struct {
	bigTenant, smallTenant int64
	userID                 int64
	username               string
	sessionUUID            uuid.UUID
	refreshHash, codeHash  string
	clientID               int64
	eventCursor            int64
}

func TestHotPathPlans(t *testing.T) {
	ctx := context.Background()
	env, err := harness.Boot(ctx)
	require.NoError(t, err)
	t.Cleanup(env.Close)

	users := 1_000_000
	if v := os.Getenv("LOAD_USERS"); v != "" {
		users, err = strconv.Atoi(v)
		require.NoError(t, err)
	}
	s := seed(t, ctx, env, users)

	rec := &recorder{}
	rec.register(t, env.DB)
	dry := env.DB.Session(&gorm.Session{DryRun: true})
	userRepo := user.NewUserRepository(dry)
	sessionRepo := authn.NewUserSessionRepository(dry)
	refreshRepo := oauth.NewOAuthRefreshTokenRepository(dry)
	codeRepo := oauth.NewOAuthAuthorizationCodeRepository(dry)
	eventRepo := authevent.NewAuthEventRepository(dry)
	noTotal := pagination.WithoutTotal(ctx)
	str := func(v string) *string { return &v }

	// Each case names the repository call and the indexes its plan may use:
	// at least one must appear. A sequential scan of a large table always fails.
	cases := []struct {
		name  string
		call  func() error
		index []string
	}{
		{"users list, first page, no total", func() error {
			_, err := userRepo.FindPaginated(noTotal, user.UserRepositoryGetFilter{TenantID: &s.bigTenant, Page: 1, Limit: 20})
			return err
		}, []string{"idx_users_created_at"}},
		{"users list, page 50, no total", func() error {
			_, err := userRepo.FindPaginated(noTotal, user.UserRepositoryGetFilter{TenantID: &s.bigTenant, Page: 50, Limit: 20})
			return err
		}, []string{"idx_users_created_at"}},
		{"users list, small tenant, with total", func() error {
			_, err := userRepo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &s.smallTenant, Page: 1, Limit: 20})
			return err
			// The capped count walks the page's own index since DAT-026.
		}, []string{"idx_users_created_at", "idx_users_live_id"}},
		{"users list, status filter, no total", func() error {
			_, err := userRepo.FindPaginated(noTotal, user.UserRepositoryGetFilter{TenantID: &s.bigTenant, Status: []string{"suspended"}, Page: 1, Limit: 20})
			return err
		}, []string{"idx_users_created_at"}},
		{"users list, username filter, with total", func() error {
			_, err := userRepo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &s.bigTenant, Username: str(s.username), Page: 1, Limit: 20})
			return err
		}, []string{"idx_users_username_trgm"}},
		{"users list, email filter, with total", func() error {
			_, err := userRepo.FindPaginated(ctx, user.UserRepositoryGetFilter{TenantID: &s.bigTenant, Email: str(s.username + "@"), Page: 1, Limit: 20})
			return err
		}, []string{"idx_users_email_trgm"}},
		// Sign-in resolves the identifier by username, then by email when it
		// holds an @: both must probe the unique index. With First's ORDER BY
		// user_id the planner walked users_pkey and filtered every user, which
		// no Seq Scan check sees; an unknown identifier paid it twice.
		{"login: user by username", func() error {
			_, err := userRepo.FindByUsernameAndTenantID(ctx, s.username, s.bigTenant)
			return err
		}, []string{"uq_users_tenant_username"}},
		{"login: unknown username", func() error {
			_, err := userRepo.FindByUsernameAndTenantID(ctx, "nobody@load.test", s.bigTenant)
			return err
		}, []string{"uq_users_tenant_username"}},
		{"login: unknown email", func() error {
			_, err := userRepo.FindByEmailAndTenantID(ctx, "nobody@load.test", s.bigTenant)
			return err
		}, []string{"uq_users_tenant_email"}},
		{"token: authorization code by hash", func() error {
			_, err := codeRepo.FindByCodeHash(ctx, s.codeHash)
			return err
		}, []string{"oauth_authorization_codes_code_hash_key"}},
		{"token: refresh token by hash", func() error {
			_, err := refreshRepo.FindByTokenHash(ctx, s.refreshHash)
			return err
		}, []string{"oauth_refresh_tokens_token_hash_key"}},
		{"token: active refresh tokens of a user and client", func() error {
			_, err := refreshRepo.FindActiveByUserAndClient(ctx, s.userID, s.clientID)
			return err
		}, []string{"idx_oauth_refresh_user_client"}},
		{"session: active session by uuid", func() error {
			_, err := sessionRepo.FindActiveByUUID(ctx, s.userID, s.sessionUUID)
			return err
		}, []string{"user_sessions_user_session_uuid_key", "idx_user_sessions_user_id_fk", "idx_user_sessions_user_active", "idx_user_sessions_last_active_at"}},
		{"session: active sessions of a user", func() error {
			_, err := sessionRepo.FindActiveByUserID(ctx, s.userID)
			return err
		}, []string{"idx_user_sessions_user_active", "idx_user_sessions_user_id_fk", "idx_user_sessions_last_active_at"}},
		{"session: count active sessions", func() error {
			_, err := sessionRepo.CountActive(ctx, s.userID)
			return err
		}, []string{"idx_user_sessions_user_active", "idx_user_sessions_user_id_fk", "idx_user_sessions_last_active_at"}},
		{"auth events: keyset page, no total", func() error {
			_, err := eventRepo.FindPaginated(noTotal, authevent.AuthEventRepositoryGetFilter{TenantID: &s.smallTenant, Cursor: &s.eventCursor, Limit: 50})
			return err
		}, []string{"idx_auth_events_tenant_event_id"}},
		{"auth events: first page by offset, no total", func() error {
			_, err := eventRepo.FindPaginated(noTotal, authevent.AuthEventRepositoryGetFilter{TenantID: &s.bigTenant, Page: 1, Limit: 50})
			return err
		}, []string{"idx_auth_events_tenant_created"}},
		{"auth events: first page, with total", func() error {
			_, err := eventRepo.FindPaginated(ctx, authevent.AuthEventRepositoryGetFilter{TenantID: &s.bigTenant, Page: 1, Limit: 50})
			return err
			// The capped count (DAT-025) may stop early on any index of the tenant.
		}, []string{"idx_auth_events_tenant_created"}},
	}

	// A partition's index is named after the partition; map it to the
	// partitioned index the migration created.
	parentIndex := map[string]string{}
	rows, err := env.DB.Raw(`SELECT c.relname, p.relname FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid JOIN pg_class p ON p.oid = i.inhparent WHERE c.relkind = 'i'`).Rows()
	require.NoError(t, err)
	for rows.Next() {
		var child, parent string
		require.NoError(t, rows.Scan(&child, &parent))
		parentIndex[child] = parent
	}
	require.NoError(t, rows.Close())

	var report []string
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stmts := rec.capture(t, c.call)
			require.NotEmpty(t, stmts, "the repository sent no query")
			used := map[string]bool{}
			for _, st := range stmts {
				plan, err := explain(ctx, env.DB, st)
				require.NoError(t, err, st.sql)
				n := plan.walk(func(node planNode) {
					if node.Index != "" {
						used[parentIndex[node.Index]] = true
						used[node.Index] = true
					}
					// Scanning an empty partition (next month's) reads no block.
					if node.Type == "Seq Scan" && largeTables[baseTable(node.Relation)] && node.SharedHit+node.SharedRead > 0 {
						t.Errorf("sequential scan of %s (%d rows) in:\n%s", node.Relation, node.ActualRows, st.sql)
					}
				})
				report = append(report, fmt.Sprintf("%-50s %8.1f ms  %6d shared buffers  %s",
					c.name, plan.ExecutionTime, plan.Plan.SharedHit+plan.Plan.SharedRead, strings.Join(n, " > ")))
			}
			hit := false
			for _, idx := range c.index {
				hit = hit || used[idx]
			}
			require.True(t, hit, "the plan uses none of %v; it used %v", c.index, keys(used))
		})
	}
	sort.Strings(report)
	t.Logf("plans on %d users:\n%s", users, strings.Join(report, "\n"))
}

// ── Seeding ─────────────────────────────────────────────────────────────────

func seed(t *testing.T, ctx context.Context, env *harness.Env, users int) seeded {
	t.Helper()
	_, err := env.Bootstrap(ctx)
	require.NoError(t, err)
	for _, name := range []string{"load-b", "load-c", "load-d"} {
		_, err := env.App.TenantService.Create(ctx, name, name, "load tier")
		require.NoError(t, err)
	}
	var tenants []struct {
		TenantID, IdentityProviderID, ClientID int64
	}
	require.NoError(t, env.DB.Raw(`
		SELECT t.tenant_id,
		       (SELECT identity_provider_id FROM identity_providers i WHERE i.tenant_id = t.tenant_id AND i.is_system) AS identity_provider_id,
		       (SELECT min(client_id) FROM clients c WHERE c.tenant_id = t.tenant_id) AS client_id
		  FROM tenants t ORDER BY t.tenant_id`).Scan(&tenants).Error)
	require.Len(t, tenants, 4)
	ids := func(f func(i int) int64) string {
		parts := make([]string, len(tenants))
		for i := range tenants {
			parts[i] = strconv.FormatInt(f(i), 10)
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	tenantIDs, idpIDs, clientIDs := ids(func(i int) int64 { return tenants[i].TenantID }),
		ids(func(i int) int64 { return tenants[i].IdentityProviderID }), ids(func(i int) int64 { return tenants[i].ClientID })

	start := time.Now()
	steps := []string{
		// 50 / 30 / 19 / 1 % of the users per tenant (the last one small, so a
		// tenant-filtered keyset must not walk the other tenants' rows);
		// 5 % suspended, 5 % inactive.
		fmt.Sprintf(`INSERT INTO users (user_uuid, tenant_id, username, email, status, is_email_verified, created_at, updated_at)
			SELECT gen_random_uuid(), ('%s'::bigint[])[CASE WHEN g %% 100 < 50 THEN 1 WHEN g %% 100 < 80 THEN 2 WHEN g %% 100 < 99 THEN 3 ELSE 4 END],
			       'user' || g, 'user' || g || '@load.test',
			       CASE WHEN g %% 20 = 0 THEN 'suspended' WHEN g %% 20 = 1 THEN 'inactive' ELSE 'active' END,
			       true, now() - make_interval(secs => g * 30), now()
			  FROM generate_series(1, %d) g`, tenantIDs, users),
		fmt.Sprintf(`INSERT INTO user_identities (user_identity_uuid, tenant_id, user_id, identity_provider_id, sub, provider)
			SELECT gen_random_uuid(), u.tenant_id, u.user_id, m.idp, u.user_uuid::text, 'maintainerd'
			  FROM users u JOIN unnest('%s'::bigint[], '%s'::bigint[]) AS m(tenant_id, idp) ON m.tenant_id = u.tenant_id
			 WHERE u.username LIKE 'user%%'`, tenantIDs, idpIDs),
		`INSERT INTO profiles (profile_uuid, user_id, first_name, last_name, display_name, is_default)
			SELECT gen_random_uuid(), user_id, 'First' || user_id, 'Last' || user_id, 'User ' || user_id, true
			  FROM users WHERE username LIKE 'user%'`,
		// 60 % of users hold a session, a third of those revoked.
		fmt.Sprintf(`INSERT INTO user_sessions (user_session_uuid, user_id, tenant_id, client_id, expires_at, revoked_at, revoked_reason, last_active_at)
			SELECT gen_random_uuid(), u.user_id, u.tenant_id, m.client, now() + interval '1 day',
			       CASE WHEN u.user_id %% 3 = 0 THEN now() END, CASE WHEN u.user_id %% 3 = 0 THEN 'logout' END,
			       now() - make_interval(secs => u.user_id %% 3600)
			  FROM users u JOIN unnest('%s'::bigint[], '%s'::bigint[]) AS m(tenant_id, client) ON m.tenant_id = u.tenant_id
			 WHERE u.username LIKE 'user%%' AND u.user_id %% 5 < 3`, tenantIDs, clientIDs),
		// Every session holds a refresh token; a quarter of them revoked.
		`INSERT INTO oauth_refresh_tokens (token_hash, family_id, client_id, user_id, tenant_id, expires_at, is_revoked, revoked_at, user_session_uuid)
			SELECT md5('rt' || s.user_session_id), gen_random_uuid(), s.client_id, s.user_id, s.tenant_id, now() + interval '30 days',
			       s.user_session_id % 4 = 0, CASE WHEN s.user_session_id % 4 = 0 THEN now() END, s.user_session_uuid
			  FROM user_sessions s`,
		// Authorization codes awaiting cleanup: one per ten users.
		`INSERT INTO oauth_authorization_codes (code_hash, client_id, user_id, tenant_id, redirect_uri, code_challenge, used, expires_at)
			SELECT md5('ac' || s.user_session_id), s.client_id, s.user_id, s.tenant_id, 'https://app.load.test/cb', 'challenge',
			       true, now() - interval '1 minute'
			  FROM user_sessions s WHERE s.user_session_id % 6 = 0`,
		// Three auth events per user, in the current month's partition.
		fmt.Sprintf(`INSERT INTO auth_events (tenant_id, target_user_id, ip_address, category, event_type, severity, result, created_at)
			SELECT u.tenant_id, u.user_id, '10.0.0.1', 'AUTHN',
			       CASE WHEN k = 3 THEN 'authn_login_fail' ELSE 'authn_login_success' END, 'INFO',
			       CASE WHEN k = 3 THEN 'failure' ELSE 'success' END,
			       date_trunc('month', now()) + (now() - date_trunc('month', now())) * random()
			  FROM users u CROSS JOIN generate_series(1, 3) k WHERE u.username LIKE 'user%%'`),
	}
	// One connection with the app's statement timeout lifted: the bulk
	// inserts and VACUUM run for minutes, not the seconds a request gets.
	sqlDB, err := env.DB.DB()
	require.NoError(t, err)
	conn, err := sqlDB.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	for _, q := range append([]string{"SET statement_timeout = 0"}, append(steps, "VACUUM ANALYZE")...) {
		_, err := conn.ExecContext(ctx, q)
		require.NoError(t, err, q)
	}
	t.Logf("seeded %d users in %s", users, time.Since(start).Round(time.Second))

	var s seeded
	s.bigTenant, s.smallTenant = tenants[0].TenantID, tenants[3].TenantID
	require.NoError(t, env.DB.Raw(`SELECT s.user_id, u.username, s.user_session_uuid, s.client_id, md5('rt' || s.user_session_id) AS rt,
	        (SELECT md5('ac' || min(user_session_id)) FROM user_sessions WHERE user_session_id % 6 = 0) AS ac
	   FROM user_sessions s JOIN users u USING (user_id) WHERE s.revoked_at IS NULL ORDER BY s.user_session_id DESC LIMIT 1`).
		Row().Scan(&s.userID, &s.username, &s.sessionUUID, &s.clientID, &s.refreshHash, &s.codeHash))
	require.NoError(t, env.DB.Raw(`SELECT percentile_disc(0.5) WITHIN GROUP (ORDER BY auth_event_id) FROM auth_events WHERE tenant_id = ?`,
		s.smallTenant).Row().Scan(&s.eventCursor))
	return s
}

// ── Capturing the real SQL ──────────────────────────────────────────────────

type statement struct {
	sql  string
	vars []any
}

// recorder collects what dry-run sessions would have sent. The callbacks run
// on every statement but keep only dry-run ones, so the seed is unaffected.
type recorder struct {
	mu    sync.Mutex
	stmts []statement
}

func (r *recorder) register(t *testing.T, db *gorm.DB) {
	t.Helper()
	keep := func(tx *gorm.DB) {
		// GORM renders an `IN (?)` subquery through a dry run of its own with
		// the Discard logger; that SQL is part of the outer statement, not sent.
		if tx.DryRun && tx.Logger != logger.Discard && tx.Statement.SQL.Len() > 0 {
			r.mu.Lock()
			r.stmts = append(r.stmts, statement{sql: tx.Statement.SQL.String(), vars: append([]any(nil), tx.Statement.Vars...)})
			r.mu.Unlock()
			// A real run resets the built SQL after executing; a dry run keeps
			// it, so a Find after a Count on the same statement would re-send
			// the COUNT. Reset as execution would.
			tx.Statement.SQL.Reset()
			tx.Statement.Vars = nil
		}
	}
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("load:capture_query", keep))
	require.NoError(t, db.Callback().Row().After("gorm:row").Register("load:capture_row", keep))
}

func (r *recorder) capture(t *testing.T, call func() error) []statement {
	t.Helper()
	r.mu.Lock()
	r.stmts = nil
	r.mu.Unlock()
	require.NoError(t, call())
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stmts
}

// ── EXPLAIN ─────────────────────────────────────────────────────────────────

type planNode struct {
	Type       string     `json:"Node Type"`
	Relation   string     `json:"Relation Name"`
	Index      string     `json:"Index Name"`
	ActualRows int64      `json:"Actual Rows"`
	SharedHit  int64      `json:"Shared Hit Blocks"`
	SharedRead int64      `json:"Shared Read Blocks"`
	Plans      []planNode `json:"Plans"`
}

type explained struct {
	Plan          planNode `json:"Plan"`
	ExecutionTime float64  `json:"Execution Time"`
}

// walk visits every node and returns a compact outline of the plan.
func (e explained) walk(visit func(planNode)) []string {
	var outline []string
	var rec func(planNode)
	rec = func(n planNode) {
		visit(n)
		label := n.Type
		if n.Index != "" {
			label += " " + n.Index
		} else if n.Relation != "" {
			label += " " + n.Relation
		}
		outline = append(outline, label)
		for _, c := range n.Plans {
			rec(c)
		}
	}
	rec(e.Plan)
	return outline
}

func explain(ctx context.Context, db *gorm.DB, st statement) (explained, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return explained{}, err
	}
	var raw []byte
	if err := sqlDB.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+st.sql, st.vars...).Scan(&raw); err != nil {
		return explained{}, err
	}
	var out []explained
	if err := json.Unmarshal(raw, &out); err != nil || len(out) != 1 {
		return explained{}, fmt.Errorf("unexpected EXPLAIN output: %s", raw)
	}
	return out[0], nil
}

// baseTable maps a partition (auth_events_y2026m12) to its parent table.
func baseTable(relation string) string {
	if strings.HasPrefix(relation, "auth_events_y") {
		return "auth_events"
	}
	return relation
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
