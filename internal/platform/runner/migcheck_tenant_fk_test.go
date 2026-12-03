package runner_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm/clause"
)

// unconstrainedTenantRefs are references from a tenant-owned row to another
// tenant-owned table that deliberately do NOT include tenant_id (DAT-001).
// Each is attribution or audit history, not ownership: the referenced actor may
// be a system-tenant operator working on another tenant, and the column is
// ON DELETE SET NULL (or history, see DAT-006).
var unconstrainedTenantRefs = map[string]string{
	"created_by":                                   "audit attribution",
	"updated_by":                                   "audit attribution",
	"tenant_members.user_id":                       "super-admin membership may be cross-tenant by design",
	"management_audit_log.actor_user_id":           "system-tenant operators manage other tenants",
	"management_audit_log.actor_client_id":         "system-tenant operators manage other tenants",
	"auth_events.actor_user_id":                    "append-only audit history",
	"auth_events.target_user_id":                   "append-only audit history",
	"oauth_token_revocations.revoked_by_user_id":   "attribution",
	"oauth_token_revocations.revoked_by_client_id": "attribution",
	"oauth_token_exchanges.actor_client_id":        "append-only exchange history (DAT-006)",
	"oauth_token_exchanges.subject_client_id":      "append-only exchange history (DAT-006)",
	"oauth_token_exchanges.subject_user_id":        "append-only exchange history (DAT-006)",
	"data_erasure_requests.requested_by_user_id":   "attribution",
	"data_erasure_requests.requested_by_admin_id":  "attribution",
	"invites.invited_by_user_id":                   "attribution",
}

// TestTenantOwnedReferencesIncludeTenantID asserts, from the catalog, that every
// foreign key between two tenant-owned tables carries tenant_id on both sides,
// so the database itself rejects a row in tenant B pointing at tenant A's row.
// Postgres refuses a composite FK without a matching unique key on the parent,
// so a clean migration run also proves every UNIQUE (tenant_id, pk) exists.
func TestTenantOwnedReferencesIncludeTenantID(t *testing.T) {
	db := freshMigratedDB(t)

	var rows []struct {
		Child, Parent, Cols string
	}
	if err := db.Raw(`
SELECT COALESCE(pp.relname, ch.relname) AS child, c.confrelid::regclass::text AS parent,
       (SELECT string_agg(a.attname, ',' ORDER BY k.ord)
          FROM unnest(c.conkey) WITH ORDINALITY k(n, ord)
          JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.n) AS cols
  FROM pg_constraint c
  JOIN pg_class ch ON ch.oid = c.conrelid
  LEFT JOIN pg_inherits i ON i.inhrelid = c.conrelid
  LEFT JOIN pg_class pp ON pp.oid = i.inhparent
 WHERE c.contype = 'f'
   AND c.confrelid <> 'tenants'::regclass
   AND EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = c.confrelid AND attname = 'tenant_id')
   AND EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = c.conrelid AND attname = 'tenant_id')`).
		Scan(&rows).Error; err != nil {
		t.Fatalf("read foreign keys: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("no foreign keys found; the catalog query is wrong")
	}
	for _, r := range rows {
		cols := strings.Split(r.Cols, ",")
		if len(cols) > 1 && cols[0] == "tenant_id" {
			continue
		}
		col := cols[len(cols)-1]
		if _, ok := unconstrainedTenantRefs[col]; ok {
			continue
		}
		if _, ok := unconstrainedTenantRefs[r.Child+"."+col]; ok {
			continue
		}
		t.Errorf("%s(%s) -> %s does not include tenant_id", r.Child, r.Cols, r.Parent)
	}

	// Join tables had no tenant at all, so no FK could be tenant-consistent.
	for _, table := range []string{
		"service_policies", "role_permissions", "client_apis", "client_permissions",
		"client_roles", "user_roles", "registration_flow_roles", "webhook_endpoint_events", "role_policies",
	} {
		var notNull bool
		if err := db.Raw(`SELECT attnotnull FROM pg_attribute WHERE attrelid = ?::regclass AND attname = 'tenant_id'`, table).
			Scan(&notNull).Error; err != nil {
			t.Fatalf("read %s.tenant_id: %v", table, err)
		}
		if !notNull {
			t.Errorf("%s has no NOT NULL tenant_id", table)
		}
	}
}

// TestCrossTenantReferencesAreRejected exercises the constraints with real rows:
// a same-tenant link works (and a join row inherits its tenant), a cross-tenant
// one fails with foreign_key_violation, and deleting a parent behind a nullable
// reference clears only that column.
func TestCrossTenantReferencesAreRejected(t *testing.T) {
	db := freshMigratedDB(t)
	exec := func(sql string, args ...any) error { return db.Exec(sql, args...).Error }
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := db.Raw(sql, args...).Scan(&v).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	mustFK := func(name string, err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
			t.Errorf("%s: want foreign_key_violation (23503), got %v", name, err)
		}
	}

	type tenantRows struct{ tenant, user, role, idp, client, service, api, perm int64 }
	seed := func(name string) tenantRows {
		var r tenantRows
		r.tenant = id(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), ?) RETURNING tenant_id`, name)
		r.user = id(`INSERT INTO users (user_uuid, tenant_id, username) VALUES (gen_random_uuid(), ?, 'u') RETURNING user_id`, r.tenant)
		r.role = id(`INSERT INTO roles (role_uuid, tenant_id, name) VALUES (gen_random_uuid(), ?, 'r') RETURNING role_id`, r.tenant)
		r.idp = id(`INSERT INTO identity_providers (identity_provider_uuid, tenant_id, provider_type, provider, name, display_name)
			VALUES (gen_random_uuid(), ?, 'system', 'maintainerd', ?, 'i') RETURNING identity_provider_id`, r.tenant, name+"-idp")
		r.service = id(`INSERT INTO services (service_uuid, tenant_id, name, display_name, version) VALUES (gen_random_uuid(), ?, 's', 's', '1') RETURNING service_id`, r.tenant)
		r.client = id(`INSERT INTO clients (client_uuid, tenant_id, name, display_name, client_type, service_id)
			VALUES (gen_random_uuid(), ?, 'c', 'c', 'spa', ?) RETURNING client_id`, r.tenant, r.service)
		r.api = id(`INSERT INTO apis (api_uuid, tenant_id, service_id, name, display_name, identifier)
			VALUES (gen_random_uuid(), ?, ?, 'a', 'a', ?) RETURNING api_id`, r.tenant, r.service, "https://"+name+".example")
		r.perm = id(`INSERT INTO permissions (permission_uuid, tenant_id, api_id, name) VALUES (gen_random_uuid(), ?, ?, 'p:read') RETURNING permission_id`, r.tenant, r.api)
		return r
	}
	a, b := seed("tenant-a"), seed("tenant-b")

	// Same tenant: accepted, and the join row's tenant is filled from its parent.
	if err := exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, a.role); err != nil {
		t.Fatalf("same-tenant user_roles insert: %v", err)
	}
	if got := id(`SELECT tenant_id FROM user_roles WHERE user_id = ?`, a.user); got != a.tenant {
		t.Fatalf("user_roles.tenant_id = %d, want %d", got, a.tenant)
	}
	caID := id(`INSERT INTO client_apis (client_api_uuid, client_id, api_id) VALUES (gen_random_uuid(), ?, ?) RETURNING client_api_id`, a.client, a.api)
	if err := exec(`INSERT INTO client_permissions (client_permission_uuid, client_api_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, caID, a.perm); err != nil {
		t.Fatalf("same-tenant client_permissions insert: %v", err)
	}

	// Cross tenant: rejected.
	mustFK("user_identities user", exec(`INSERT INTO user_identities (user_identity_uuid, tenant_id, user_id, identity_provider_id, sub, provider)
		VALUES (gen_random_uuid(), ?, ?, ?, 'x', 'maintainerd')`, b.tenant, a.user, b.idp))
	mustFK("user_identities idp", exec(`INSERT INTO user_identities (user_identity_uuid, tenant_id, user_id, identity_provider_id, sub, provider)
		VALUES (gen_random_uuid(), ?, ?, ?, 'y', 'maintainerd')`, a.tenant, a.user, b.idp))
	mustFK("user_roles", exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, b.role))
	mustFK("role_permissions", exec(`INSERT INTO role_permissions (role_permission_uuid, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, a.role, b.perm))
	mustFK("client_roles", exec(`INSERT INTO client_roles (client_role_uuid, client_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.client, b.role))
	mustFK("client_apis", exec(`INSERT INTO client_apis (client_api_uuid, client_id, api_id) VALUES (gen_random_uuid(), ?, ?)`, a.client, b.api))
	mustFK("client_permissions", exec(`INSERT INTO client_permissions (client_permission_uuid, client_api_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, caID, b.perm))
	mustFK("client_identity_providers", exec(`INSERT INTO client_identity_providers (client_identity_provider_uuid, tenant_id, client_id, identity_provider_id)
		VALUES (gen_random_uuid(), ?, ?, ?)`, a.tenant, a.client, b.idp))
	mustFK("user_sessions", exec(`INSERT INTO user_sessions (user_session_uuid, tenant_id, user_id, client_id, expires_at)
		VALUES (gen_random_uuid(), ?, ?, ?, now() + interval '1 hour')`, b.tenant, a.user, b.client))
	mustFK("clients.service_id", exec(`UPDATE clients SET service_id = ? WHERE client_id = ?`, b.service, a.client))
	mustFK("join row with a missing parent", exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), -1, ?)`, a.role))

	// Deleting a parent behind a nullable reference clears that column only.
	if err := exec(`DELETE FROM apis WHERE service_id = ?`, b.service); err != nil {
		t.Fatalf("delete apis: %v", err)
	}
	if err := exec(`DELETE FROM services WHERE service_id = ?`, b.service); err != nil {
		t.Fatalf("delete service: %v", err)
	}
	var after struct {
		TenantID  int64
		ServiceID *int64
	}
	if err := db.Raw(`SELECT tenant_id, service_id FROM clients WHERE client_id = ?`, b.client).Scan(&after).Error; err != nil {
		t.Fatalf("read client: %v", err)
	}
	if after.ServiceID != nil || after.TenantID != b.tenant {
		t.Fatalf("after service delete: tenant_id=%d service_id=%v, want %d and NULL", after.TenantID, after.ServiceID, b.tenant)
	}
}

// TestEmaillessUsersCoexist: a user without an email or phone is written by the
// Go model as NULL (nullempty serializer), so any number of them fit in one
// tenant, and an empty string is rejected as a second "absent" (DAT-007).
func TestEmaillessUsersCoexist(t *testing.T) {
	db := freshMigratedDB(t)
	var tid int64
	if err := db.Raw(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 't') RETURNING tenant_id`).Scan(&tid).Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		u := &user.User{UserUUID: uuid.New(), TenantID: tid, Username: name, Status: "active"}
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("email-less user %s: %v", name, err)
		}
		u.Fullname = "saved again"
		if err := db.Omit(clause.Associations).Save(u).Error; err != nil {
			t.Fatalf("full-row save of email-less user %s: %v", name, err)
		}
	}
	var blanks int64
	if err := db.Raw(`SELECT count(*) FROM users WHERE tenant_id = ? AND (email IS NOT NULL OR phone IS NOT NULL)`, tid).Scan(&blanks).Error; err != nil {
		t.Fatal(err)
	}
	if blanks != 0 {
		t.Fatalf("%d email-less users stored a non-NULL email or phone", blanks)
	}
	var back user.User
	if err := db.Where("tenant_id = ? AND username = 'a'", tid).First(&back).Error; err != nil || back.Email != "" || back.Phone != "" {
		t.Fatalf("NULL must read back as \"\": %+v, %v", back.Email, err)
	}
	for _, col := range []string{"email", "phone"} {
		err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, `+col+`) VALUES (gen_random_uuid(), ?, 'blank', '')`, tid).Error
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Fatalf("blank %s: got %v, want a CHECK violation", col, err)
		}
	}
	err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, email) VALUES (gen_random_uuid(), ?, 'c', 'x@example.com'), (gen_random_uuid(), ?, 'd', 'x@example.com')`, tid, tid).Error
	if err == nil {
		t.Fatal("duplicate real email accepted")
	}
}
