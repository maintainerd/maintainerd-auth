//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// rootState is everything about the root tenant that must never change after
// setup: its identity, its status, and its owner (MTN-011).
func rootState(t *testing.T, rootID int64) string {
	t.Helper()
	var s string
	require.NoError(t, env.DB.Raw(`SELECT jsonb_build_object(
		  'row', (SELECT jsonb_build_object('id', tenant_id, 'uuid', tenant_uuid, 'name', name, 'is_system', is_system, 'status', status, 'deleted_at', deleted_at)
		            FROM tenants WHERE tenant_id = ?),
		  'roots', (SELECT count(*) FROM tenants WHERE is_system),
		  'owner', (SELECT jsonb_agg(jsonb_build_object('id', tenant_member_id, 'user', user_id, 'deleted_at', deleted_at) ORDER BY tenant_member_id)
		              FROM tenant_members WHERE tenant_id = ? AND role = 'owner'))::text`, rootID, rootID).Scan(&s).Error)
	return s
}

// mutatingRoutes walks the tenant, tenant-settings and setup route trees the
// internal router mounts under /api/v1 and returns every non-GET route.
func mutatingRoutes(t *testing.T) []string {
	t.Helper()
	r := chi.NewRouter()
	tenant.TenantRoute(r, &tenant.TenantHandler{}, nil, nil)
	tenant.TenantSettingRoute(r, &tenant.TenantSettingHandler{}, nil, nil)
	setup.SetupRoute(r, &setup.SetupHandler{}, func(h http.Handler) http.Handler { return h })
	var out []string
	require.NoError(t, chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
			out = append(out, method+" "+route)
		}
		return nil
	}))
	sort.Strings(out)
	return out
}

// mutatingRPCs lists every tenant, tenant-setting and setup RPC that is not a
// read.
func mutatingRPCs() []string {
	var out []string
	for _, sd := range []grpc.ServiceDesc{authv1.TenantService_ServiceDesc, authv1.TenantSettingService_ServiceDesc, authv1.SetupService_ServiceDesc} {
		svc := sd.ServiceName[strings.LastIndex(sd.ServiceName, ".")+1:]
		for _, m := range sd.Methods {
			if !strings.HasPrefix(m.MethodName, "Get") && !strings.HasPrefix(m.MethodName, "List") {
				out = append(out, svc+"/"+m.MethodName)
			}
		}
	}
	sort.Strings(out)
	return out
}

// TestRootTenant_EveryMutationPathRefusesIt (MTN-011, MTN-001 criterion 2):
// every tenant mutation route and RPC, called on the root tenant by its own
// owner with step-up (REST) or straight past the interceptors (gRPC), leaves
// the root's identity, status and owner exactly as setup left them. Adding a
// mutating route or RPC without a case here fails the test.
func TestRootTenant_EveryMutationPathRefusesIt(t *testing.T) {
	admin, op := operator(t)
	var root struct {
		TenantUUID string
		Name       string
	}
	require.NoError(t, env.DB.Raw(`SELECT tenant_uuid, name FROM tenants WHERE is_system`).Scan(&root).Error)
	var adminUser struct {
		UserID   int64
		UserUUID string
	}
	require.NoError(t, env.DB.Raw(`SELECT user_id, user_uuid FROM users WHERE tenant_id = ? AND username = ?`, admin.TenantID, admin.Username).Scan(&adminUser).Error)
	adminUUID := adminUser.UserUUID
	var ownerMember string
	require.NoError(t, env.DB.Raw(`SELECT tenant_member_uuid FROM tenant_members WHERE tenant_id = ? AND role = 'owner' AND deleted_at IS NULL`, admin.TenantID).Scan(&ownerMember).Error)
	require.NotEmpty(t, ownerMember)

	// A second root user, made a plain member of the root, so a promotion to
	// owner (an ownership transfer) has a target.
	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	candidateUUID, _ := createUser(t, op, "rootcand"+suffix)
	code, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/tenants/"+root.TenantUUID+"/members", op,
		map[string]string{"user_id": candidateUUID, "role": shared.TenantRoleMember})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, code, string(body))
	var m struct {
		UUID string `json:"tenant_member_id"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &m))
	member := m.UUID
	other, _ := createUser(t, op, "rootown"+suffix)

	want := rootState(t, admin.TenantID)
	base := env.Internal.URL + "/api/v1"
	tenants := base + "/tenants/" + root.TenantUUID

	type restCase struct {
		name    string
		method  string
		url     string
		body    any
		refused bool // must answer 4xx; otherwise any non-5xx answer is fine
	}
	update := func(name, status string) map[string]string {
		return map[string]string{"name": name, "display_name": "System", "description": "the root tenant", "status": status}
	}
	// roundTrip PUTs back what GET returns, so the settings walk changes nothing.
	roundTrip := func(path string) any {
		code, body, err := harness.Do(http.MethodGet, base+path, op, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, code, string(body))
		return json.RawMessage(unwrap(body))
	}
	rest := map[string][]restCase{
		"POST /tenants/": {
			{"create a tenant with the root's slug", http.MethodPost, base + "/tenants", map[string]string{"name": root.Name, "display_name": "x", "description": "the root's slug", "status": shared.StatusActive}, true},
		},
		// The harness root's slug is reserved, so a body that keeps it fails DTO
		// validation before the service; a rename reaches the root guard. The
		// status-only change is walked on /status.
		"PUT /tenants/{tenant_uuid}": {
			{"rename", http.MethodPut, tenants, update("renamed"+suffix, shared.StatusActive), true},
			{"rename and suspend", http.MethodPut, tenants, update("renamed"+suffix, shared.StatusSuspended), true},
		},
		"PUT /tenants/{tenant_uuid}/status": {
			{"suspend", http.MethodPut, tenants + "/status", map[string]string{"status": shared.StatusSuspended}, true},
			{"deactivate", http.MethodPut, tenants + "/status", map[string]string{"status": shared.StatusInactive}, true},
			{"reopen setup", http.MethodPut, tenants + "/status", map[string]string{"status": shared.StatusPending}, true},
		},
		"DELETE /tenants/{tenant_uuid}": {
			{"delete", http.MethodDelete, tenants, nil, true},
		},
		"POST /tenants/{tenant_uuid}/members/": {
			{"add a second owner", http.MethodPost, tenants + "/members", map[string]string{"user_id": other, "role": shared.TenantRoleOwner}, true},
		},
		"POST /tenants/{tenant_uuid}/members/invites": {
			{"invite a second owner", http.MethodPost, tenants + "/members/invites", map[string]string{"email": "owner2@integration.test", "role": shared.TenantRoleOwner}, true},
		},
		"PATCH /tenants/{tenant_uuid}/members/{tenant_member_uuid}/role": {
			{"transfer ownership", http.MethodPatch, tenants + "/members/" + member + "/role", map[string]string{"role": shared.TenantRoleOwner}, true},
			{"demote the owner", http.MethodPatch, tenants + "/members/" + ownerMember + "/role", map[string]string{"role": shared.TenantRoleMember}, true},
		},
		"DELETE /tenants/{tenant_uuid}/members/{tenant_member_uuid}": {
			{"remove the owner", http.MethodDelete, tenants + "/members/" + ownerMember, nil, true},
		},
		"PUT /tenant-settings/rate-limit":  {{"settings never touch the row", http.MethodPut, base + "/tenant-settings/rate-limit", roundTrip("/tenant-settings/rate-limit"), false}},
		"PUT /tenant-settings/audit":       {{"settings never touch the row", http.MethodPut, base + "/tenant-settings/audit", roundTrip("/tenant-settings/audit"), false}},
		"PUT /tenant-settings/maintenance": {{"settings never touch the row", http.MethodPut, base + "/tenant-settings/maintenance", roundTrip("/tenant-settings/maintenance"), false}},
		"POST /setup/create_tenant":        {{"setup is locked", http.MethodPost, base + "/setup/create_tenant", map[string]string{"name": "second", "display_name": "Second"}, true}},
		"POST /setup/create_admin":         {{"setup is locked", http.MethodPost, base + "/setup/create_admin", map[string]string{"username": "intruder", "email": "intruder@integration.test", "password": "Integration-Harness-Pass-9!"}, true}},
		"POST /setup/register-control-service": {
			{"setup is locked", http.MethodPost, base + "/setup/register-control-service", map[string]any{"name": "ctl"}, true},
		},
		// Idempotent once setup is done: it may answer 200, but must not move the row.
		"POST /setup/complete": {{"idempotent once done", http.MethodPost, base + "/setup/complete", map[string]any{}, false}},
	}

	var routes []string
	for route := range rest {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	require.Equal(t, mutatingRoutes(t), routes, "every mutating tenant/setup route needs a root-immutability case")

	for _, route := range routes {
		for _, c := range rest[route] {
			t.Run("REST "+route+" "+c.name, func(t *testing.T) {
				code, body, err := harness.Do(c.method, c.url, op, c.body)
				require.NoError(t, err)
				if c.refused {
					assert.True(t, code >= 400 && code < 500, "want 4xx, got %d: %s", code, body)
				} else {
					assert.Less(t, code, 500, string(body))
				}
				assert.Equal(t, want, rootState(t, admin.TenantID), "the root changed")
			})
		}
	}

	// gRPC: the handlers the server registers, called with the root owner's
	// verified claims and no interceptor in front, so only the handler and
	// service guards (and the schema) stand between the call and the row.
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		Sub: adminUUID, UserUUID: uuid.MustParse(adminUUID), TenantID: admin.TenantID, TenantUUID: uuid.MustParse(root.TenantUUID),
		SubjectType: "user", ACR: "2", AuthTime: time.Now().Unix(),
	})
	ctx = middleware.WithAuthContextValue(ctx, &authctx.AuthContext{
		User:   &authctx.AuthUser{UserID: adminUser.UserID, UserUUID: uuid.MustParse(adminUUID), Status: shared.StatusActive},
		Tenant: &authctx.AuthTenant{TenantID: admin.TenantID, TenantUUID: uuid.MustParse(root.TenantUUID), Name: root.Name, Status: shared.StatusActive},
	})
	th := tenant.NewTenantGRPCHandler(env.App.TenantService, env.App.TenantMemberService)
	sh := tenant.NewTenantSettingGRPCHandler(env.App.TenantService, env.App.TenantMemberService, env.App.TenantSettingService)
	su := setup.NewSetupGRPCHandler(env.App.SetupService)
	settingsStruct := func(get func() (*structpb.Struct, error)) *structpb.Struct {
		s, err := get()
		require.NoError(t, err)
		return s
	}
	id := root.TenantUUID
	type rpcCase struct {
		name    string
		call    func() error
		refused bool
	}
	ignore := func(_ any, err error) error { return err }
	rpc := map[string][]rpcCase{
		"TenantService/CreateTenant": {{"the root's slug", func() error {
			return ignore(th.CreateTenant(ctx, &authv1.TenantServiceCreateTenantRequest{Name: root.Name, DisplayName: "x", Description: "the root's slug", Status: shared.StatusActive}))
		}, true}},
		"TenantService/UpdateTenant": {
			{"rename", func() error {
				return ignore(th.UpdateTenant(ctx, &authv1.TenantServiceUpdateTenantRequest{TenantId: id, Name: "renamed" + suffix, DisplayName: "System", Description: "the root tenant", Status: shared.StatusActive}))
			}, true},
			{"rename and suspend", func() error {
				return ignore(th.UpdateTenant(ctx, &authv1.TenantServiceUpdateTenantRequest{TenantId: id, Name: "renamed" + suffix, DisplayName: "System", Description: "the root tenant", Status: shared.StatusSuspended}))
			}, true},
		},
		"TenantService/SetTenantStatus": {
			{"suspend", func() error {
				return ignore(th.SetTenantStatus(ctx, &authv1.SetTenantStatusRequest{TenantId: id, Status: shared.StatusSuspended}))
			}, true},
			{"reopen setup", func() error {
				return ignore(th.SetTenantStatus(ctx, &authv1.SetTenantStatusRequest{TenantId: id, Status: shared.StatusPending}))
			}, true},
		},
		"TenantService/SetTenantBillingStatus": {{"suspend for billing", func() error {
			return ignore(th.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: id, Status: shared.StatusSuspended, Reason: "billing"}))
		}, true}},
		"TenantService/DeleteTenant": {{"delete", func() error {
			return ignore(th.DeleteTenant(ctx, &authv1.DeleteTenantRequest{TenantId: id}))
		}, true}},
		"TenantService/AddTenantMember": {{"add a second owner", func() error {
			return ignore(th.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{TenantId: id, UserId: other, Role: shared.TenantRoleOwner}))
		}, true}},
		"TenantService/UpdateTenantMemberRole": {
			{"transfer ownership", func() error {
				return ignore(th.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: id, TenantMemberId: member, Role: shared.TenantRoleOwner}))
			}, true},
			{"demote the owner", func() error {
				return ignore(th.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: id, TenantMemberId: ownerMember, Role: shared.TenantRoleMember}))
			}, true},
		},
		"TenantService/InviteTenantOwner": {{"invite a second owner", func() error {
			return ignore(th.InviteTenantOwner(ctx, &authv1.InviteTenantOwnerRequest{TenantId: id, Email: "owner2@integration.test"}))
		}, true}},
		"TenantService/RemoveTenantMember": {{"remove the owner", func() error {
			return ignore(th.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{TenantId: id, TenantMemberId: ownerMember}))
		}, true}},
		"TenantSettingService/UpdateRateLimitConfig": {{"settings never touch the row", func() error {
			cfg := settingsStruct(func() (*structpb.Struct, error) {
				r, err := sh.GetRateLimitConfig(ctx, &authv1.GetRateLimitConfigRequest{TenantId: id})
				return r.GetConfig(), err
			})
			return ignore(sh.UpdateRateLimitConfig(ctx, &authv1.UpdateRateLimitConfigRequest{TenantId: id, Config: cfg}))
		}, false}},
		"TenantSettingService/UpdateAuditConfig": {{"settings never touch the row", func() error {
			cfg := settingsStruct(func() (*structpb.Struct, error) {
				r, err := sh.GetAuditConfig(ctx, &authv1.GetAuditConfigRequest{TenantId: id})
				return r.GetConfig(), err
			})
			return ignore(sh.UpdateAuditConfig(ctx, &authv1.UpdateAuditConfigRequest{TenantId: id, Config: cfg}))
		}, false}},
		"TenantSettingService/UpdateMaintenanceConfig": {{"settings never touch the row", func() error {
			cfg := settingsStruct(func() (*structpb.Struct, error) {
				r, err := sh.GetMaintenanceConfig(ctx, &authv1.GetMaintenanceConfigRequest{TenantId: id})
				return r.GetConfig(), err
			})
			return ignore(sh.UpdateMaintenanceConfig(ctx, &authv1.UpdateMaintenanceConfigRequest{TenantId: id, Config: cfg}))
		}, false}},
		"SetupService/CreateTenant": {{"setup is locked", func() error {
			return ignore(su.CreateTenant(ctx, &authv1.CreateTenantRequest{Name: "second", DisplayName: "Second"}))
		}, true}},
		"SetupService/CreateAdmin": {{"setup is locked", func() error {
			return ignore(su.CreateAdmin(ctx, &authv1.CreateAdminRequest{Username: "intruder", Email: "intruder@integration.test", Password: "Integration-Harness-Pass-9!"}))
		}, true}},
		"SetupService/RegisterControlService": {{"setup is locked", func() error {
			return ignore(su.RegisterControlService(ctx, &authv1.RegisterControlServiceRequest{Name: "ctl"}))
		}, true}},
		"SetupService/EnsureControlClient": {{"setup is locked", func() error {
			return ignore(su.EnsureControlClient(ctx, &authv1.EnsureControlClientRequest{Name: "ctl"}))
		}, true}},
		"SetupService/EnsureResourceAPI": {{"setup is locked", func() error {
			return ignore(su.EnsureResourceAPI(ctx, &authv1.EnsureResourceAPIRequest{Name: "api"}))
		}, true}},
		"SetupService/EnsureRole": {{"setup is locked", func() error {
			return ignore(su.EnsureRole(ctx, &authv1.EnsureRoleRequest{Name: "role"}))
		}, true}},
		"SetupService/EnsureConsoleClient": {{"setup is locked", func() error {
			return ignore(su.EnsureConsoleClient(ctx, &authv1.EnsureConsoleClientRequest{Name: "console"}))
		}, true}},
		"SetupService/CompleteSetup": {{"idempotent once done", func() error {
			return ignore(su.CompleteSetup(ctx, &authv1.CompleteSetupRequest{}))
		}, false}},
	}

	var rpcs []string
	for name := range rpc {
		rpcs = append(rpcs, name)
	}
	sort.Strings(rpcs)
	require.Equal(t, mutatingRPCs(), rpcs, "every mutating tenant/setup RPC needs a root-immutability case")

	for _, name := range rpcs {
		for _, c := range rpc[name] {
			t.Run("gRPC "+name+" "+c.name, func(t *testing.T) {
				err := c.call()
				if c.refused {
					assert.Error(t, err)
				}
				assert.Equal(t, want, rootState(t, admin.TenantID), "the root changed")
			})
		}
	}

	// Below every Go guard: the same writes straight through GORM and SQL.
	t.Run("the schema refuses it with the Go guards bypassed", func(t *testing.T) {
		for _, q := range []string{
			`UPDATE tenants SET name = 'renamed' WHERE is_system`,
			`UPDATE tenants SET status = 'suspended' WHERE is_system`,
			`UPDATE tenants SET status = 'pending' WHERE is_system`,
			`UPDATE tenants SET is_system = FALSE WHERE is_system`,
			`UPDATE tenants SET deleted_at = now() WHERE is_system`,
			`DELETE FROM tenants WHERE is_system`,
		} {
			assert.Error(t, env.DB.Exec(q).Error, q)
		}
		assert.Error(t, env.DB.Where("is_system").Delete(&tenant.Tenant{}).Error, "GORM soft delete")
		assert.Error(t, env.DB.Model(&tenant.Tenant{}).Where("is_system").Update("status", shared.StatusInactive).Error)
		assert.Equal(t, want, rootState(t, admin.TenantID), "the root changed")
	})
}
