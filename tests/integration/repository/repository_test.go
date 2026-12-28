//go:build integration

// Package repository_test runs the production repositories against a real,
// fully migrated Postgres 17 (TST-011). It replaces the former mock-based
// suites, which only checked that SQL text was emitted.
package repository_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

var env *harness.Env

func TestMain(m *testing.M) {
	var err error
	env, err = harness.Boot(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration harness:", err)
		os.Exit(1)
	}
	code := m.Run()
	env.Close()
	os.Exit(code)
}

// tenantRows is one tenant with one of each row the tests reference.
type tenantRows struct {
	tenant, user, role, client, service, api, perm int64
	roleUUID, clientUUID                           uuid.UUID
}

// seedTenant inserts a tenant and its rows with a unique name, so tests do not
// depend on each other's data.
func seedTenant(t *testing.T) tenantRows {
	t.Helper()
	name := "t-" + uuid.NewString()[:8]
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		require.NoError(t, env.DB.Raw(sql, args...).Scan(&v).Error, sql)
		return v
	}
	var r tenantRows
	r.roleUUID, r.clientUUID = uuid.New(), uuid.New()
	r.tenant = id(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), ?) RETURNING tenant_id`, name)
	r.user = id(`INSERT INTO users (user_uuid, tenant_id, username) VALUES (gen_random_uuid(), ?, 'u') RETURNING user_id`, r.tenant)
	r.role = id(`INSERT INTO roles (role_uuid, tenant_id, name) VALUES (?, ?, 'r') RETURNING role_id`, r.roleUUID, r.tenant)
	r.service = id(`INSERT INTO services (service_uuid, tenant_id, name, display_name, version) VALUES (gen_random_uuid(), ?, 's', 's', '1') RETURNING service_id`, r.tenant)
	r.client = id(`INSERT INTO clients (client_uuid, tenant_id, name, display_name, client_type, identifier)
		VALUES (?, ?, 'c', 'c', 'spa', ?) RETURNING client_id`, r.clientUUID, r.tenant, name+"-client")
	r.api = id(`INSERT INTO apis (api_uuid, tenant_id, service_id, name, display_name, identifier)
		VALUES (gen_random_uuid(), ?, ?, 'a', 'a', ?) RETURNING api_id`, r.tenant, r.service, "https://"+name+".example")
	r.perm = id(`INSERT INTO permissions (permission_uuid, tenant_id, api_id, name) VALUES (gen_random_uuid(), ?, ?, 'p:read') RETURNING permission_id`, r.tenant, r.api)
	return r
}

// dbAuditRecorder is a service's required audit recorder (ARC-002), writing to
// the real management audit table.
func dbAuditRecorder(t *testing.T) *auditlog.Recorder {
	t.Helper()
	rec, err := auditlog.NewRecorder(auditlog.NewManagementAuditLogger(auditlog.NewManagementAuditLogRepository(env.DB)), nil)
	require.NoError(t, err)
	return rec
}

func requireFKViolation(t *testing.T, name string, err error) {
	t.Helper()
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return
	}
	t.Errorf("%s: want foreign_key_violation, got %v", name, err)
}

// TestTenantFK_CrossTenantReferencesRejected: Postgres itself refuses a row in
// one tenant that points at another tenant's row. The same-tenant control
// proves the inserts are otherwise valid.
func TestTenantFK_CrossTenantReferencesRejected(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	exec := func(sql string, args ...any) error { return env.DB.Exec(sql, args...).Error }

	require.NoError(t, exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, a.role))
	require.NoError(t, exec(`INSERT INTO role_permissions (role_permission_uuid, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, a.role, a.perm))

	requireFKViolation(t, "user_roles", exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, b.role))
	requireFKViolation(t, "role_permissions", exec(`INSERT INTO role_permissions (role_permission_uuid, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, a.role, b.perm))
	requireFKViolation(t, "client_roles", exec(`INSERT INTO client_roles (client_role_uuid, client_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.client, b.role))
	requireFKViolation(t, "client_apis", exec(`INSERT INTO client_apis (client_api_uuid, client_id, api_id) VALUES (gen_random_uuid(), ?, ?)`, a.client, b.api))

	// Through the production repository and GORM's TranslateError: binding
	// tenant A's new client to tenant B's service is refused by the database.
	_, err := client.NewClientRepository(env.DB).Create(context.Background(), &client.Client{
		TenantID: a.tenant, ServiceID: &b.service, Name: "cross", DisplayName: "cross",
		ClientType: "m2m", Status: "active",
	})
	requireFKViolation(t, "clients.service_id via ClientRepository.Create", err)
}

// TestTenantScopedFinders_DoNotCrossTenants: the ...AndTenantID finders return
// a row for its own tenant and nothing for another, on real rows.
func TestTenantScopedFinders_DoNotCrossTenants(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)

	clients := client.NewClientRepository(env.DB)
	got, err := clients.FindByUUIDAndTenantID(context.Background(), a.clientUUID, a.tenant)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, a.client, got.ClientID)
	got, err = clients.FindByUUIDAndTenantID(context.Background(), a.clientUUID, b.tenant)
	assert.True(t, got == nil || err != nil, "tenant B must not resolve tenant A's client")

	roles := iam.NewRoleRepository(env.DB)
	role, err := roles.FindByUUIDAndTenantID(context.Background(), a.roleUUID, a.tenant)
	require.NoError(t, err)
	require.NotNil(t, role)
	role, err = roles.FindByUUIDAndTenantID(context.Background(), a.roleUUID, b.tenant)
	assert.True(t, role == nil || err != nil, "tenant B must not resolve tenant A's role")
}

// TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner: 20 concurrent redemptions of
// one authorization code; the conditional UPDATE lets exactly one through and
// the rest get a ConflictError (TST-012 case 1, repository level).
func TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner(t *testing.T) {
	a := seedTenant(t)
	var codeID int64
	require.NoError(t, env.DB.Raw(`INSERT INTO oauth_authorization_codes
		(code_hash, client_id, user_id, tenant_id, redirect_uri, code_challenge, expires_at)
		VALUES (?, ?, ?, ?, 'https://app.example/cb', 'challenge', now() + interval '1 minute')
		RETURNING oauth_authorization_code_id`, "hash-"+uuid.NewString(), a.client, a.user, a.tenant).Scan(&codeID).Error)

	repo := oauth.NewOAuthAuthorizationCodeRepository(env.DB)
	const n = 20
	var wins, conflicts, others int
	var mu sync.Mutex
	race(n, func() {
		err := repo.MarkUsed(context.Background(), codeID)
		var conflict *apperror.ConflictError
		mu.Lock()
		defer mu.Unlock()
		switch {
		case err == nil:
			wins++
		case errors.As(err, &conflict):
			conflicts++
		default:
			others++
		}
	})
	assert.Equal(t, 1, wins)
	assert.Equal(t, n-1, conflicts)
	assert.Zero(t, others)
}

// TestLockoutRecordFailure_ConcurrentAttemptsLockOnce: 2N concurrent failures
// against one identifier; the row lock counts every attempt and exactly one
// call observes the transition to locked (TST-001 case 8).
func TestLockoutRecordFailure_ConcurrentAttemptsLockOnce(t *testing.T) {
	a := seedTenant(t)
	repo := authn.NewUserLockoutRepository(env.DB, nil)
	rules := authn.LockoutRules{MaxAttempts: 5, BaseDuration: 15 * time.Minute, ObservationWindow: time.Hour, AutoUnlock: true}
	identifier := "victim@" + uuid.NewString()[:8] + ".test"

	const n = 10
	var justLocked, errs int
	var mu sync.Mutex
	race(n, func() {
		res, err := repo.RecordFailure(context.Background(), a.tenant, identifier, "203.0.113.7", rules)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			errs++
		}
		if res.JustLocked {
			justLocked++
		}
	})
	require.Zero(t, errs)
	assert.Equal(t, 1, justLocked, "exactly one attempt locks the account")

	var count int
	require.NoError(t, env.DB.Raw(`SELECT failed_count FROM user_lockouts WHERE tenant_id = ? AND identifier = ?`, a.tenant, identifier).Scan(&count).Error)
	assert.Equal(t, n, count, "no attempt is lost")

	locked, err := repo.LockStatus(context.Background(), a.tenant, identifier)
	require.NoError(t, err)
	assert.True(t, locked.Locked)

	// The lock is per tenant: the same identifier elsewhere is not locked (TST-001 case 7).
	other := seedTenant(t)
	locked, err = repo.LockStatus(context.Background(), other.tenant, identifier)
	require.NoError(t, err)
	assert.False(t, locked.Locked)

	require.NoError(t, repo.ClearLockout(context.Background(), a.tenant, identifier))
	locked, err = repo.LockStatus(context.Background(), a.tenant, identifier)
	require.NoError(t, err)
	assert.False(t, locked.Locked)
}

// race runs fn n times concurrently, released together by a start barrier.
func race(n int, fn func()) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn()
		}()
	}
	close(start)
	wg.Wait()
}
