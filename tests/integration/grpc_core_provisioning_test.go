//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// controlPlane is a fresh system IAM bootstrapped the way core does
// (core.md §3), with core's control token for it.
type controlPlane struct {
	db       *gorm.DB
	conn     *grpc.ClientConn
	rootUUID string
	control  context.Context
}

func (c controlPlane) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	require.NoError(t, c.db.Raw(sql, args...).Scan(&n).Error)
	return n
}

// newControlPlane bootstraps a fresh instance with the default control policy
// and mints core's control token as client_credentials gives it: svc=core,
// sub_type=service, aud == client_id, the root tenant, no acr.
func newControlPlane(t *testing.T) controlPlane {
	t.Helper()
	db := freshDatabase(t)
	a, err := app.NewApp(context.Background(), db, env.Redis)
	require.NoError(t, err)
	prevToken := config.SetupBootstrapToken
	config.SetupBootstrapToken = "g3-bootstrap-" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { config.SetupBootstrapToken = prevToken })
	conn := grpcConnTo(t, a.ServerApplication())
	setup := metadata.AppendToOutgoingContext(context.Background(), "x-setup-token", config.SetupBootstrapToken)
	sc := authv1.NewSetupServiceClient(conn)
	tenant, err := sc.CreateTenant(setup, &authv1.CreateTenantRequest{Name: "maintainerd", DisplayName: "Maintainerd"})
	require.NoError(t, err)
	_, err = sc.RegisterControlService(setup, &authv1.RegisterControlServiceRequest{Name: "core", DisplayName: "Maintainerd Core", Version: "v1"})
	require.NoError(t, err)
	cc, err := sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control", ServiceName: "core", Jwks: publicJWKS(t)})
	require.NoError(t, err)
	_, err = sc.CreateAdmin(setup, &authv1.CreateAdminRequest{Username: "operator", Email: "operator@integration.test", Password: "Integration-Harness-Pass-9!"})
	require.NoError(t, err)
	tok, err := jwt.GenerateAccessTokenWithOptions(cc.GetOauthClientId(), "", config.AppPublicHostname, cc.GetOauthClientId(), cc.GetOauthClientId(), "grpc",
		&jwt.AccessTokenOptions{Service: "core", SubjectType: "service", TenantUUID: tenant.GetTenantId()})
	require.NoError(t, err)
	return controlPlane{db: db, conn: conn, rootUUID: tenant.GetTenantId(), control: withBearer(context.Background(), tok)}
}

// TestCoreContract_InviteTenantOwner (ECO-038): with one control token core
// creates a customer tenant and invites its owner. The invite names no
// inviting user and is audited under core. A tenant with an owner, and the
// root tenant, are refused.
func TestCoreContract_InviteTenantOwner(t *testing.T) {
	c := newControlPlane(t)
	var mailed []string
	prevSend := email.SendEmail
	email.SendEmail = func(_ context.Context, _ *gorm.DB, p email.SendEmailParams) error {
		mailed = append(mailed, p.To)
		return nil
	}
	t.Cleanup(func() { email.SendEmail = prevSend })
	tenants := authv1.NewTenantServiceClient(c.conn)
	acme, err := tenants.CreateTenant(c.control, &authv1.TenantServiceCreateTenantRequest{Name: "acme", DisplayName: "Acme", Description: "A customer tenant"})
	require.NoError(t, err)
	acmeUUID := acme.GetTenant().GetTenantId()

	invite, err := tenants.InviteTenantOwner(c.control, &authv1.InviteTenantOwnerRequest{TenantId: acmeUUID, Email: "owner@acme.test"})
	require.NoError(t, err)
	var row struct {
		Tenant    string
		Role      string
		InvitedBy *int64
	}
	require.NoError(t, c.db.Raw(`SELECT t.tenant_uuid::text AS tenant, i.member_role AS role, i.invited_by_user_id AS invited_by
		FROM invites i JOIN tenants t ON t.tenant_id = i.tenant_id WHERE i.invite_uuid = ?`, invite.GetInviteId()).Scan(&row).Error)
	assert.Equal(t, acmeUUID, row.Tenant)
	assert.Equal(t, "owner", row.Role)
	assert.Nil(t, row.InvitedBy, "a service principal is no inviting user")
	assert.Equal(t, []string{"owner@acme.test"}, mailed, "the invitee is mailed the invite")
	var changes []string
	require.NoError(t, c.db.Raw(`SELECT changes::text FROM management_audit_log WHERE action = 'tenant_member.invite' AND resource_id = ?`,
		invite.GetInviteId()).Scan(&changes).Error)
	require.NotEmpty(t, changes, "the invite is audited")
	assert.Contains(t, changes[0], `"principal": "core"`, "the audit row names the calling service")

	t.Run("the root tenant gets no owner this way", func(t *testing.T) {
		_, err := tenants.InviteTenantOwner(c.control, &authv1.InviteTenantOwnerRequest{TenantId: c.rootUUID, Email: "x@integration.test"})
		require.Error(t, err)
	})
	t.Run("a tenant with an owner is refused", func(t *testing.T) {
		require.NoError(t, c.db.Exec(`WITH u AS (INSERT INTO users (user_uuid, tenant_id, username, email)
			SELECT gen_random_uuid(), tenant_id, 'acme-owner', 'owner@acme.test' FROM tenants WHERE tenant_uuid = ? RETURNING tenant_id, user_id)
			INSERT INTO tenant_members (tenant_member_uuid, tenant_id, user_id, role) SELECT gen_random_uuid(), tenant_id, user_id, 'owner' FROM u`, acmeUUID).Error)
		before := c.count(t, `SELECT count(*) FROM invites`)
		_, err := tenants.InviteTenantOwner(c.control, &authv1.InviteTenantOwnerRequest{TenantId: acmeUUID, Email: "second@acme.test"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		assert.Equal(t, before, c.count(t, `SELECT count(*) FROM invites`))
	})
	t.Run("a grant without tenant:owner:invite is refused", func(t *testing.T) {
		require.NoError(t, c.db.Exec(`UPDATE policies SET document = jsonb_set(document, '{statement,0,action}',
			(document->'statement'->0->'action') - 'tenant:owner:invite') WHERE name = 'maintainerd-core-control'
			OR policy_id IN (SELECT sp.policy_id FROM service_policies sp JOIN services s ON s.service_id = sp.service_id WHERE s.name = 'core')`).Error)
		cache.New(env.Redis).InvalidatePolicySets(context.Background())
		_, err := tenants.InviteTenantOwner(c.control, &authv1.InviteTenantOwnerRequest{TenantId: acmeUUID, Email: "third@acme.test"})
		assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	})
}

// TestCoreContract_IdempotentProvisioning (ECO-037, TST-029 step 4): core's
// first-party app registration, run twice with the same request ids (the
// second run is a retry after lost responses), converges on one set of
// objects. Without a request id, AlreadyExists names the existing API.
func TestCoreContract_IdempotentProvisioning(t *testing.T) {
	c := newControlPlane(t)
	ctx, root := c.control, c.rootUUID
	services := authv1.NewServiceServiceClient(c.conn)
	apis := authv1.NewAPIServiceClient(c.conn)
	perms := authv1.NewPermissionServiceClient(c.conn)
	roles := authv1.NewRoleServiceClient(c.conn)
	clients := authv1.NewClientServiceClient(c.conn)
	tenants := authv1.NewTenantServiceClient(c.conn)
	ids := map[string]string{}
	for _, k := range []string{"tenant", "service", "api", "permission", "role", "client"} {
		ids[k] = uuid.NewString()
	}

	register := func(t *testing.T) []string {
		t.Helper()
		tenant, err := tenants.CreateTenant(ctx, &authv1.TenantServiceCreateTenantRequest{Name: "acme", DisplayName: "Acme", Description: "A customer tenant", RequestId: ids["tenant"]})
		require.NoError(t, err)
		svc, err := services.CreateService(ctx, &authv1.CreateServiceRequest{TenantId: root, Name: "storage", DisplayName: "Storage", Description: "Object storage",
			Version: "v1", Status: "active", RequestId: ids["service"]})
		require.NoError(t, err)
		api, err := apis.CreateAPI(ctx, &authv1.CreateAPIRequest{TenantId: root, ServiceId: svc.GetService().GetServiceId(), Name: "storage-api", DisplayName: "Storage API",
			Description: "Storage API", Identifier: "https://storage.platform.example/api", Status: "active", RequestId: ids["api"]})
		require.NoError(t, err)
		perm, err := perms.CreatePermission(ctx, &authv1.CreatePermissionRequest{TenantId: root, ApiId: api.GetApi().GetApiId(), Name: "storage:object:read",
			Description: "Read objects", Status: "active", RequestId: ids["permission"]})
		require.NoError(t, err)
		role, err := roles.CreateRole(ctx, &authv1.CreateRoleRequest{TenantId: root, Name: "storage-reader", Description: "Reads storage", Status: "active", RequestId: ids["role"]})
		require.NoError(t, err)
		cfg, err := structpb.NewStruct(map[string]any{"grant_types": []any{"client_credentials"}, "allowed_scopes": []any{"storage:object:read"},
			"token_endpoint_auth_method": "client_secret_basic"})
		require.NoError(t, err)
		svcID := svc.GetService().GetServiceId()
		cl, err := clients.CreateClient(ctx, &authv1.CreateClientRequest{TenantId: root, Name: "storage-backend", DisplayName: "Storage backend", ClientType: "m2m",
			Domain: "storage.platform.example", Status: "active", ServiceId: &svcID, Config: cfg, RequestId: ids["client"]})
		require.NoError(t, err)
		return []string{tenant.GetTenant().GetTenantId(), svcID, api.GetApi().GetApiId(), perm.GetPermission().GetPermissionId(),
			role.GetRole().GetRoleId(), cl.GetClient().GetClientId(), cl.GetCredentials().GetClientSecret()}
	}
	counts := func() []int64 {
		var out []int64
		for _, table := range []string{"tenants", "services", "apis", "permissions", "roles", "clients"} {
			out = append(out, c.count(t, `SELECT count(*) FROM `+table+` WHERE deleted_at IS NULL`))
		}
		return out
	}

	first := register(t)
	after := counts()
	again := register(t)
	assert.Equal(t, first[:6], again[:6], "the retry returns the objects the first run created")
	assert.Equal(t, after, counts(), "the retry creates nothing")
	assert.NotEmpty(t, first[6], "the first CreateClient answer carries the secret")
	assert.Empty(t, again[6], "a replayed CreateClient never carries a secret")

	t.Run("the same request id with another body is refused", func(t *testing.T) {
		_, err := services.CreateService(ctx, &authv1.CreateServiceRequest{TenantId: root, Name: "drive", DisplayName: "Drive", Description: "Drive backend",
			Version: "v1", Status: "active", RequestId: ids["service"]})
		assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		assert.Equal(t, after, counts())
	})
	t.Run("without a request id, AlreadyExists names the existing API", func(t *testing.T) {
		_, err := apis.CreateAPI(ctx, &authv1.CreateAPIRequest{TenantId: root, ServiceId: first[1], Name: "storage-api", DisplayName: "Storage API",
			Description: "Storage API", Identifier: "https://storage.platform.example/api", Status: "active"})
		require.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		var existing string
		for _, d := range status.Convert(err).Details() {
			if info, ok := d.(*errdetails.ErrorInfo); ok {
				existing = info.GetMetadata()["existing_id"]
			}
		}
		assert.Equal(t, first[2], existing)
	})
}
