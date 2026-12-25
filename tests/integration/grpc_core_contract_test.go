//go:build integration

package integration_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
)

// coreDoc is the contract core codes against.
const coreDoc = "../../docs/integration/core.md"

// coreDocContract reads core.md §12: the methods of each credential row and the
// minimum grant. The test drives what the document says, so the two cannot
// drift (internal/server TestCoreContract_CoreDocListsExactlyTheContract pins
// the same table to the interceptor's maps).
func coreDocContract(t *testing.T) (rows map[string][]string, grant []string) {
	t.Helper()
	raw, err := os.ReadFile(coreDoc)
	require.NoError(t, err)
	doc := string(raw)
	start := strings.Index(doc, "## 12. The contract, method by method")
	require.GreaterOrEqual(t, start, 0)
	section := doc[start:]
	section = section[:strings.Index(section, "\n## ")+1]
	ticked := regexp.MustCompile("`([A-Za-z]+Service/[A-Za-z]+|[a-z-]+(?::[a-z-]+)+)`")
	rows = map[string][]string{}
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "The minimum grant") {
			for _, m := range ticked.FindAllStringSubmatch(line, -1) {
				grant = append(grant, m[1])
			}
			continue
		}
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Credential") {
			continue
		}
		label := strings.TrimSpace(strings.SplitN(line[2:], "|", 2)[0])
		for _, m := range ticked.FindAllStringSubmatch(line, -1) {
			if strings.Contains(m[1], "/") {
				rows[label] = append(rows[label], m[1])
			}
		}
	}
	require.NotEmpty(t, rows["Control token"])
	require.NotEmpty(t, grant)
	return rows, grant
}

// coreInstance is a bootstrapped system IAM on its own database, and core's
// control token for it.
type coreInstance struct {
	db       *gorm.DB
	conn     *grpc.ClientConn
	server   *grpc.Server
	rootUUID string
	control  context.Context
	setup    context.Context
	clientID string
	grant    []string
}

func (c coreInstance) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	require.NoError(t, c.db.Raw(sql, args...).Scan(&n).Error)
	return n
}

// bootstrapCore runs core.md §3 in its documented order, checks core holds
// the default least-privilege policy, and mints core's control token as
// client_credentials with private_key_jwt gives it: svc=core, sub_type=service, aud == client_id,
// the root tenant, and no acr.
func bootstrapCore(t *testing.T) coreInstance {
	t.Helper()
	db := freshDatabase(t)
	a, err := app.NewApp(context.Background(), db, env.Redis)
	require.NoError(t, err)
	prevToken := config.SetupBootstrapToken
	config.SetupBootstrapToken = "tst029-bootstrap-" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { config.SetupBootstrapToken = prevToken })
	asSystemControlPlane(t)
	s := server.NewTestGRPCServer(a.ServerApplication()) // read for its method list only
	t.Cleanup(s.Stop)
	conn := grpcConnTo(t, a.ServerApplication())
	setup := metadata.AppendToOutgoingContext(context.Background(), "x-setup-token", config.SetupBootstrapToken)
	sc := authv1.NewSetupServiceClient(conn)

	_, err = sc.GetSetupStatus(setup, &authv1.GetSetupStatusRequest{})
	require.NoError(t, err)
	tenant, err := sc.CreateTenant(setup, &authv1.CreateTenantRequest{Name: "maintainerd", DisplayName: "Maintainerd"})
	require.NoError(t, err)
	_, err = sc.RegisterControlService(setup, &authv1.RegisterControlServiceRequest{Name: "core", DisplayName: "Maintainerd Core", Version: "v1"})
	require.NoError(t, err)
	_, err = sc.EnsureResourceAPI(setup, &authv1.EnsureResourceAPIRequest{ServiceName: "core", Name: "core-api", Identifier: "https://core.platform.example/api",
		Permissions: []*authv1.EnsureResourceAPIPermission{{Name: "core:agent:gateway"}}})
	require.NoError(t, err)
	cc, err := sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control", ServiceName: "core", Jwks: publicJWKS(t)})
	require.NoError(t, err)
	_, err = sc.EnsureRole(setup, &authv1.EnsureRoleRequest{Name: "core-operator", PermissionNames: []string{"core:agent:gateway"}})
	require.NoError(t, err)
	_, err = sc.EnsureConsoleClient(setup, &authv1.EnsureConsoleClientRequest{Name: "core-console", Domain: "core.platform.example",
		RedirectUris: []string{"https://core.platform.example/callback"}, ApiIdentifiers: []string{"https://core.platform.example/api"}})
	require.NoError(t, err)
	_, err = sc.CreateAdmin(setup, &authv1.CreateAdminRequest{Username: "operator", Email: "operator@integration.test", Password: "Integration-Harness-Pass-9!"})
	require.NoError(t, err)
	done, err := sc.CompleteSetup(setup, &authv1.CompleteSetupRequest{})
	require.NoError(t, err)
	require.True(t, done.GetIsSetupComplete())

	// Core asked for nothing narrower, so it holds IAM-028's default policy:
	// core.md §12's minimum grant, scoped to MRNs, destruction denied.
	_, grant := coreDocContract(t)
	assert.Equal(t, append(append([]string(nil), seeder.DefaultControlTenantActions...), seeder.DefaultControlAppActions...), grant,
		"core.md §12's grant is the default control policy's")
	var document string
	require.NoError(t, db.Raw(`SELECT p.document::text FROM policies p JOIN service_policies sp ON sp.policy_id = p.policy_id
		JOIN services s ON s.service_id = sp.service_id WHERE s.name = 'core'`).Scan(&document).Error)
	want, err := json.Marshal(seeder.DefaultControlPolicy("maintainerd"))
	require.NoError(t, err)
	require.JSONEq(t, string(want), document)

	tok, err := jwt.GenerateAccessTokenWithOptions(cc.GetOauthClientId(), "", config.AppPublicHostname, cc.GetOauthClientId(), cc.GetOauthClientId(), "grpc",
		&jwt.AccessTokenOptions{Service: "core", SubjectType: "service", TenantUUID: tenant.GetTenantId()})
	require.NoError(t, err)
	return coreInstance{db: db, conn: conn, server: s, rootUUID: tenant.GetTenantId(), control: withBearer(context.Background(), tok),
		setup: setup, clientID: cc.GetOauthClientId(), grant: grant}
}

// TestCoreContract_UseCases (TST-029): every use case of ADR-0006 §2 works
// with only the default control policy (core.md §5), on a real instance over the production
// interceptor chain, and every other method is refused to the control token.
func TestCoreContract_UseCases(t *testing.T) {
	c := bootstrapCore(t)
	ctx := c.control
	root := c.rootUUID
	tenants := authv1.NewTenantServiceClient(c.conn)
	settings := authv1.NewTenantSettingServiceClient(c.conn)
	services := authv1.NewServiceServiceClient(c.conn)
	apis := authv1.NewAPIServiceClient(c.conn)
	perms := authv1.NewPermissionServiceClient(c.conn)
	policies := authv1.NewPolicyServiceClient(c.conn)
	clients := authv1.NewClientServiceClient(c.conn)
	wif := authv1.NewWorkloadIdentityFederationServiceClient(c.conn)
	roles := authv1.NewRoleServiceClient(c.conn)

	// Create a customer tenant, then read it.
	acme, err := tenants.CreateTenant(ctx, &authv1.TenantServiceCreateTenantRequest{Name: "acme", DisplayName: "Acme", Description: "A customer tenant"})
	require.NoError(t, err)
	acmeID := acme.GetTenant().GetTenantId()
	_, err = tenants.GetTenant(ctx, &authv1.GetTenantRequest{TenantId: acmeID})
	require.NoError(t, err)
	_, err = tenants.ListTenants(ctx, &authv1.ListTenantsRequest{})
	require.NoError(t, err)

	// Its operational settings, read and written back unchanged.
	rl, err := settings.GetRateLimitConfig(ctx, &authv1.GetRateLimitConfigRequest{TenantId: acmeID})
	require.NoError(t, err)
	_, err = settings.UpdateRateLimitConfig(ctx, &authv1.UpdateRateLimitConfigRequest{TenantId: acmeID, Config: rl.GetConfig()})
	require.NoError(t, err)
	mc, err := settings.GetMaintenanceConfig(ctx, &authv1.GetMaintenanceConfigRequest{TenantId: acmeID})
	require.NoError(t, err)
	_, err = settings.UpdateMaintenanceConfig(ctx, &authv1.UpdateMaintenanceConfigRequest{TenantId: acmeID, Config: mc.GetConfig()})
	require.NoError(t, err)

	// Register a first-party app in the root tenant (core.md §5's example).
	svc, err := services.CreateService(ctx, &authv1.CreateServiceRequest{TenantId: root, Name: "storage", DisplayName: "Storage", Description: "Object storage", Version: "v1", Status: "active"})
	require.NoError(t, err)
	svcID := svc.GetService().GetServiceId()
	api, err := apis.CreateAPI(ctx, &authv1.CreateAPIRequest{TenantId: root, ServiceId: svcID, Name: "storage-api", DisplayName: "Storage API", Description: "Storage API",
		Identifier: "https://storage.platform.example/api", Status: "active"})
	require.NoError(t, err)
	apiID := api.GetApi().GetApiId()
	perm, err := perms.CreatePermission(ctx, &authv1.CreatePermissionRequest{TenantId: root, ApiId: apiID, Name: "storage:object:read", Description: "Read objects", Status: "active"})
	require.NoError(t, err)
	permID := perm.GetPermission().GetPermissionId()

	// The backend's own machine policy.
	document, err := structpb.NewStruct(map[string]any{"version": "v1", "statement": []any{
		map[string]any{"effect": "allow", "action": []any{"storage:object:read"}, "resource": []any{"mrn:storage:maintainerd::bucket/*"}},
	}})
	require.NoError(t, err)
	pol, err := policies.CreatePolicy(ctx, &authv1.CreatePolicyRequest{TenantId: root, Name: "storage-backend", Description: ptrTo("The storage backend"), Version: "v1", Status: "active", Document: document})
	require.NoError(t, err)
	polID := pol.GetPolicy().GetPolicyId()
	_, err = services.AssignServicePolicy(ctx, &authv1.AssignServicePolicyRequest{TenantId: root, ServiceId: svcID, PolicyId: polID})
	require.NoError(t, err)

	// A service client bound to the service, private_key_jwt, certificate-bound.
	cfg, err := structpb.NewStruct(map[string]any{"grant_types": []any{"client_credentials"}, "allowed_scopes": []any{"storage:object:read"}, "token_endpoint_auth_method": "private_key_jwt",
		"mtls_bound_cert_thumbprint": strings.Repeat("A", 43)})
	require.NoError(t, err)
	var jwks map[string]any
	require.NoError(t, json.Unmarshal([]byte(publicJWKS(t)), &jwks))
	cfg.Fields["jwks"], err = structpb.NewValue(jwks)
	require.NoError(t, err)
	cl, err := clients.CreateClient(ctx, &authv1.CreateClientRequest{TenantId: root, Name: "storage-backend", DisplayName: "Storage backend",
		ClientType: "m2m", Domain: "storage.platform.example", Status: "active", ServiceId: &svcID, Config: cfg})
	require.NoError(t, err)
	clID := cl.GetClient().GetClientId()
	// Its API and permission, with the control token alone (ECO-043).
	_, err = clients.AddClientAPIs(ctx, &authv1.AddClientAPIsRequest{TenantId: root, ClientId: clID, ApiIds: []string{apiID}})
	require.NoError(t, err)
	_, err = clients.AddClientAPIPermissions(ctx, &authv1.AddClientAPIPermissionsRequest{TenantId: root, ClientId: clID, ApiId: apiID, PermissionIds: []string{permID}})
	require.NoError(t, err)
	assert.Equal(t, int64(2), c.count(t, `SELECT count(*) FROM management_audit_log WHERE resource_id = ?
		AND action IN ('add_apis', 'add_api_permissions') AND actor_user_id IS NULL AND changes->'caller'->>'principal' <> ''`, clID),
		"both grants are attributed to the machine caller")
	// Nothing but a service's own m2m client: neither an unbound one nor core's
	// system client, which would widen core itself.
	for name, sql := range map[string]string{
		"a login client":      `SELECT client_uuid::text FROM clients WHERE client_type <> 'm2m' AND tenant_id = (SELECT tenant_id FROM tenants WHERE tenant_uuid = ?) LIMIT 1`,
		"core's own identity": `SELECT client_uuid::text FROM clients WHERE client_type = 'm2m' AND is_system AND tenant_id = (SELECT tenant_id FROM tenants WHERE tenant_uuid = ?) LIMIT 1`,
	} {
		var other string
		require.NoError(t, c.db.Raw(sql, root).Scan(&other).Error)
		require.NotEmpty(t, other, name)
		_, err = clients.AddClientAPIs(ctx, &authv1.AddClientAPIsRequest{TenantId: root, ClientId: other, ApiIds: []string{apiID}})
		assert.Contains(t, []codes.Code{codes.PermissionDenied, codes.InvalidArgument}, status.Code(err), "%s: %v", name, err)
	}

	// Keyless workload identity: authorization passes; the issuer probe then
	// refuses an issuer this test cannot serve over public HTTPS.
	_, err = wif.CreateWorkloadIdentityFederation(ctx, &authv1.CreateWorkloadIdentityFederationRequest{TenantId: root, ClientId: clID, Name: "storage-ci",
		IssuerUrl: "https://issuer.invalid", Audience: "https://storage.platform.example/api", SubjectClaim: "sub", SubjectPattern: "repo:acme/storage:*"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)

	// Wire the app's roles.
	role, err := roles.CreateRole(ctx, &authv1.CreateRoleRequest{TenantId: root, Name: "storage-reader", Description: "Reads storage", Status: "active"})
	require.NoError(t, err)
	roleID := role.GetRole().GetRoleId()
	_, err = roles.UpdateRole(ctx, &authv1.UpdateRoleRequest{TenantId: root, RoleId: roleID, Name: "storage-reader", Description: "Reads objects", Status: "active"})
	require.NoError(t, err)
	_, err = roles.AddRolePermissions(ctx, &authv1.AddRolePermissionsRequest{TenantId: root, RoleId: roleID, PermissionIds: []string{permID}})
	require.NoError(t, err)

	t.Run("read back what core provisioned", func(t *testing.T) {
		calls := map[string]func() error{
			"ServiceService/ListServices": func() error {
				_, err := services.ListServices(ctx, &authv1.ListServicesRequest{TenantId: root})
				return err
			},
			"ServiceService/GetService": func() error {
				_, err := services.GetService(ctx, &authv1.GetServiceRequest{TenantId: root, ServiceId: svcID})
				return err
			},
			"APIService/ListAPIs": func() error { _, err := apis.ListAPIs(ctx, &authv1.ListAPIsRequest{TenantId: root}); return err },
			"APIService/GetAPI": func() error {
				_, err := apis.GetAPI(ctx, &authv1.GetAPIRequest{TenantId: root, ApiId: apiID})
				return err
			},
			"PermissionService/ListPermissions": func() error {
				_, err := perms.ListPermissions(ctx, &authv1.ListPermissionsRequest{TenantId: root})
				return err
			},
			"PermissionService/GetPermission": func() error {
				_, err := perms.GetPermission(ctx, &authv1.GetPermissionRequest{TenantId: root, PermissionId: permID})
				return err
			},
			"PolicyService/ListPolicies": func() error {
				_, err := policies.ListPolicies(ctx, &authv1.ListPoliciesRequest{TenantId: root})
				return err
			},
			"PolicyService/GetPolicy": func() error {
				_, err := policies.GetPolicy(ctx, &authv1.GetPolicyRequest{TenantId: root, PolicyId: polID})
				return err
			},
			"PolicyService/ListPolicyServices": func() error {
				_, err := policies.ListPolicyServices(ctx, &authv1.ListPolicyServicesRequest{TenantId: root, PolicyId: polID})
				return err
			},
			"RoleService/ListRoles": func() error { _, err := roles.ListRoles(ctx, &authv1.ListRolesRequest{TenantId: root}); return err },
			"RoleService/GetRole": func() error {
				_, err := roles.GetRole(ctx, &authv1.GetRoleRequest{TenantId: root, RoleId: roleID})
				return err
			},
			"RoleService/ListRolePermissions": func() error {
				_, err := roles.ListRolePermissions(ctx, &authv1.ListRolePermissionsRequest{TenantId: root, RoleId: roleID})
				return err
			},
			"ClientService/ListClients": func() error {
				_, err := clients.ListClients(ctx, &authv1.ListClientsRequest{TenantId: root})
				return err
			},
			"ClientService/GetClient": func() error {
				_, err := clients.GetClient(ctx, &authv1.GetClientRequest{TenantId: root, ClientId: clID})
				return err
			},
			"ClientService/ListClientAPIs": func() error {
				_, err := clients.ListClientAPIs(ctx, &authv1.ListClientAPIsRequest{TenantId: root, ClientId: clID})
				return err
			},
			"WorkloadIdentityFederationService/ListWorkloadIdentityFederations": func() error {
				_, err := wif.ListWorkloadIdentityFederations(ctx, &authv1.ListWorkloadIdentityFederationsRequest{TenantId: root})
				return err
			},
		}
		for name, call := range calls {
			assert.NoError(t, call(), name)
		}
		granted, err := clients.ListClientAPIPermissions(ctx, &authv1.ListClientAPIPermissionsRequest{TenantId: root, ClientId: clID, ApiId: apiID})
		require.NoError(t, err)
		require.Len(t, granted.GetPermissions(), 1)
		assert.Equal(t, "storage:object:read", granted.GetPermissions()[0].GetName())
		// Get on an id that does not exist: authorized, then NotFound.
		_, err = wif.GetWorkloadIdentityFederation(ctx, &authv1.GetWorkloadIdentityFederationRequest{TenantId: root, WorkloadIdentityFederationId: "00000000-0000-4000-8000-000000000000"})
		assert.Equal(t, codes.NotFound, status.Code(err), "%v", err)
	})

	t.Run("any service token: PDP, bundle, introspection", func(t *testing.T) {
		pdp := authv1.NewAuthorizationServiceClient(c.conn)
		self, err := pdp.Authorize(ctx, &authv1.AuthorizeRequest{Action: "service:create", Resource: "mrn:auth:maintainerd::service/x"})
		require.NoError(t, err)
		assert.True(t, self.GetAllowed(), "core asks about itself")
		denied, err := pdp.Authorize(ctx, &authv1.AuthorizeRequest{Action: "user:read", Resource: "mrn:auth:maintainerd::user/x"})
		require.NoError(t, err)
		assert.False(t, denied.GetAllowed(), "core holds no user:*")
		_, err = pdp.Authorize(ctx, &authv1.AuthorizeRequest{Principal: "storage", PrincipalType: "service", Action: "storage:object:read", Resource: "mrn:storage:maintainerd::bucket/a"})
		assert.Equal(t, codes.PermissionDenied, status.Code(err), "asking about another principal needs policy:decision:query, which core is not granted")
		// IAM-031: the runtime home and the deprecated twin answer the same bundle.
		bundle, err := pdp.GetMyPolicyBundle(ctx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		require.NoError(t, err)
		assert.NotEmpty(t, bundle.GetBundle().GetPolicies(), "core's own control policy")
		//lint:ignore SA1019 the deprecated twin stays served for one release
		legacy, err := services.GetMyPolicyBundle(ctx, &authv1.GetMyPolicyBundleRequest{}) //nolint:staticcheck // SA1019: the deprecated twin stays served for one release
		require.NoError(t, err)
		assert.Equal(t, bundle.GetEtag(), legacy.GetEtag())
		fresh, err := pdp.GetMyPolicyBundle(ctx, &authv1.AuthorizationServiceGetMyPolicyBundleRequest{IfNoneMatch: bundle.GetEtag()})
		require.NoError(t, err)
		assert.True(t, fresh.GetNotModified())
		_, err = authv1.NewOAuthIntrospectionServiceClient(c.conn).Introspect(ctx, &authv1.IntrospectRequest{Token: "not-a-token"})
		assert.NoError(t, err)
		_, err = tenants.GetDefaultTenant(ctx, &authv1.GetDefaultTenantRequest{})
		assert.NotEqual(t, codes.PermissionDenied, status.Code(err), "%v", err)
	})

	t.Run("the minimum resource: app provisioning reaches the root tenant only", func(t *testing.T) {
		before := c.count(t, `SELECT count(*) FROM services`)
		_, err := services.CreateService(ctx, &authv1.CreateServiceRequest{TenantId: acmeID, Name: "intruder", DisplayName: "Intruder", Description: "Intruder", Version: "v1", Status: "active"})
		assert.Contains(t, []codes.Code{codes.PermissionDenied, codes.NotFound}, status.Code(err), "%v", err)
		_, err = roles.CreateRole(ctx, &authv1.CreateRoleRequest{TenantId: acmeID, Name: "intruder", Description: "x", Status: "active"})
		assert.Contains(t, []codes.Code{codes.PermissionDenied, codes.NotFound}, status.Code(err), "%v", err)
		assert.Equal(t, before, c.count(t, `SELECT count(*) FROM services`))
	})

	t.Run("a natural key repeated answers AlreadyExists and writes nothing", func(t *testing.T) {
		tenantsBefore, servicesBefore, apisBefore := c.count(t, `SELECT count(*) FROM tenants`), c.count(t, `SELECT count(*) FROM services`), c.count(t, `SELECT count(*) FROM apis`)
		_, err := tenants.CreateTenant(ctx, &authv1.TenantServiceCreateTenantRequest{Name: "acme", DisplayName: "Acme", Description: "A customer tenant"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		_, err = services.CreateService(ctx, &authv1.CreateServiceRequest{TenantId: root, Name: "storage", DisplayName: "Storage", Description: "Object storage", Version: "v1", Status: "active"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		_, err = apis.CreateAPI(ctx, &authv1.CreateAPIRequest{TenantId: root, ServiceId: svcID, Name: "storage-api", DisplayName: "Storage API", Description: "Storage API", Identifier: "https://storage.platform.example/api", Status: "active"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		assert.Equal(t, []int64{tenantsBefore, servicesBefore, apisBefore},
			[]int64{c.count(t, `SELECT count(*) FROM tenants`), c.count(t, `SELECT count(*) FROM services`), c.count(t, `SELECT count(*) FROM apis`)})
	})

	t.Run("suspend and reactivate a tenant for billing (IAM-033)", func(t *testing.T) {
		statusOf := func() string {
			got, err := tenants.GetTenant(ctx, &authv1.GetTenantRequest{TenantId: acmeID})
			require.NoError(t, err)
			return got.GetTenant().GetStatus()
		}
		// A new tenant is pending until its owner activates it (MTN-018):
		// billing cannot activate it.
		require.Equal(t, "pending", statusOf())
		_, err := tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: acmeID, Status: "active", Reason: "billing"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
		require.NoError(t, c.db.Exec(`UPDATE tenants SET status = 'active' WHERE tenant_uuid = ?`, acmeID).Error)
		// Root IT's action on another tenant is logged in both (MTN-013); the
		// row checked here is acme's own.
		billingRows := `SELECT count(*) FROM management_audit_log WHERE action = 'tenant.set_billing_status'
			AND tenant_id = (SELECT tenant_id FROM tenants WHERE tenant_uuid = ?)`
		rowsBefore := c.count(t, billingRows, acmeID)

		resp, err := tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: acmeID, Status: "suspended", Reason: "invoice INV-42 overdue"})
		require.NoError(t, err)
		assert.Equal(t, "suspended", resp.GetTenant().GetStatus())
		assert.Equal(t, int64(1), c.count(t, billingRows+` AND changes->>'reason' = 'invoice INV-42 overdue'
			AND actor_user_id IS NULL AND changes->'caller'->>'principal' <> ''`, acmeID)-rowsBefore,
			"the audit row names the machine caller and the reason")

		// The denied neighbours: another status, no reason, the general status
		// change, destruction, and the root tenant.
		_, err = tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: acmeID, Status: "deleted", Reason: "billing"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		_, err = tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: acmeID, Status: "active"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		_, err = tenants.SetTenantStatus(ctx, &authv1.SetTenantStatusRequest{TenantId: acmeID, Status: "inactive"})
		assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
		_, err = tenants.DeleteTenant(ctx, &authv1.DeleteTenantRequest{TenantId: acmeID, ConfirmName: "acme"})
		assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
		_, err = tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: root, Status: "suspended", Reason: "billing"})
		assert.Error(t, err, "the root tenant cannot be suspended")
		assert.Equal(t, "suspended", statusOf())

		_, err = tenants.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: acmeID, Status: "active", Reason: "invoice INV-42 paid"})
		require.NoError(t, err)
		assert.Equal(t, "active", statusOf())
	})

	t.Run("everything else is refused to the control token", func(t *testing.T) {
		rows, _ := coreDocContract(t)
		reachable := map[string]struct{}{}
		for _, label := range []string{"Control token", "Any service token", "Reached by the grant but on no use case (may only shrink)"} {
			require.NotEmpty(t, rows[label], label)
			for _, m := range rows[label] {
				reachable["/maintainerd.auth.v1."+m] = struct{}{}
			}
		}
		counts := func() []int64 {
			var out []int64
			for _, table := range []string{"tenants", "tenant_members", "users", "services", "apis", "permissions", "policies", "roles", "clients"} {
				out = append(out, c.count(t, `SELECT count(*) FROM `+table))
			}
			return out
		}
		before := counts()
		refused := 0
		for name, info := range c.server.GetServiceInfo() {
			if !strings.HasPrefix(name, "maintainerd.auth.v1.") {
				continue
			}
			for _, m := range info.Methods {
				method := "/" + name + "/" + m.Name
				_, contract := reachable[method]
				err := c.conn.Invoke(ctx, method, &emptypb.Empty{}, &emptypb.Empty{})
				code := status.Code(err)
				if contract {
					assert.NotEqual(t, codes.PermissionDenied, code, "%s is in the contract: %v", method, err)
					continue
				}
				refused++
				if strings.HasSuffix(name, ".SetupService") {
					assert.Equal(t, codes.Unauthenticated, code, "%s needs the bootstrap token: %v", method, err)
				} else {
					assert.Equal(t, codes.PermissionDenied, code, "%s must be refused before its handler: %v", method, err)
				}
			}
		}
		assert.Greater(t, refused, 40, "the refused surface was enumerated")
		assert.Equal(t, before, counts(), "a refused call writes nothing")
	})
}

func ptrTo[T any](v T) *T { return &v }

// TestCoreContract_ControlClientIsCertificateBound (ECO-039): bootstrapped over
// mutual TLS, core's control client is bound to the certificate the bootstrap
// call presented, so its token is refused on a connection with another
// certificate from the same CA. A thumbprint named in the request binds that
// certificate instead, and a re-run never moves an existing binding.
func TestCoreContract_ControlClientIsCertificateBound(t *testing.T) {
	db := freshDatabase(t)
	a, err := app.NewApp(context.Background(), db, env.Redis)
	require.NoError(t, err)
	prevToken := config.SetupBootstrapToken
	config.SetupBootstrapToken = "eco039-bootstrap-" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { config.SetupBootstrapToken = prevToken })
	asSystemControlPlane(t)

	ca := newTestCA(t, "deployment CA")
	core, other, next := ca.issue(t, "core", false), ca.issue(t, "another workload", false), ca.issue(t, "core-next", false)
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := server.NewTestGRPCServer(a.ServerApplication(), grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, "auth", true)}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12,
	})))
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	dial := func(t *testing.T, cert tls.Certificate) *grpc.ClientConn {
		t.Helper()
		conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: pool, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
		})))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	setup := metadata.AppendToOutgoingContext(context.Background(), "x-setup-token", config.SetupBootstrapToken)
	sc := authv1.NewSetupServiceClient(dial(t, core))
	tenant, err := sc.CreateTenant(setup, &authv1.CreateTenantRequest{Name: "maintainerd", DisplayName: "Maintainerd"})
	require.NoError(t, err)
	_, err = sc.RegisterControlService(setup, &authv1.RegisterControlServiceRequest{Name: "core", DisplayName: "Maintainerd Core", Version: "v1"})
	require.NoError(t, err)
	cc, err := sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control", ServiceName: "core", Jwks: publicJWKS(t)})
	require.NoError(t, err)
	assert.Equal(t, certThumbprint(core), cc.GetBoundCertThumbprint(), "bound to the bootstrap caller's certificate")
	stored := func(clientID string) string {
		var tp string
		require.NoError(t, db.Raw(`SELECT coalesce(mtls_bound_cert_thumbprint, '') FROM clients WHERE identifier = ?`, clientID).Scan(&tp).Error)
		return tp
	}
	assert.Equal(t, certThumbprint(core), stored(cc.GetOauthClientId()))

	t.Run("a re-run never moves the binding", func(t *testing.T) {
		again, err := sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control", ServiceName: "core", Jwks: publicJWKS(t),
			BoundCertThumbprint: certThumbprint(next)})
		require.NoError(t, err)
		assert.True(t, again.GetAlreadyExisted())
		assert.Equal(t, certThumbprint(core), again.GetBoundCertThumbprint())
		assert.Equal(t, certThumbprint(core), stored(cc.GetOauthClientId()))
	})
	t.Run("a named certificate binds that certificate", func(t *testing.T) {
		named, err := sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control-next", ServiceName: "core", Jwks: publicJWKS(t),
			BoundCertThumbprint: certThumbprint(next)})
		require.NoError(t, err)
		assert.Equal(t, certThumbprint(next), stored(named.GetOauthClientId()))
		_, err = sc.EnsureControlClient(setup, &authv1.EnsureControlClientRequest{Name: "core-control-bad", ServiceName: "core", Jwks: publicJWKS(t),
			BoundCertThumbprint: "not-a-thumbprint"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
	})

	_, err = sc.CreateAdmin(setup, &authv1.CreateAdminRequest{Username: "operator", Email: "operator@integration.test", Password: "Integration-Harness-Pass-9!"})
	require.NoError(t, err)
	tok, err := jwt.GenerateAccessTokenWithOptions(cc.GetOauthClientId(), "", config.AppPublicHostname, cc.GetOauthClientId(), cc.GetOauthClientId(), "grpc",
		&jwt.AccessTokenOptions{Service: "core", SubjectType: "service", TenantUUID: tenant.GetTenantId()})
	require.NoError(t, err)
	list := func(t *testing.T, cert tls.Certificate) error {
		t.Helper()
		ctx, cancel := context.WithTimeout(withBearer(context.Background(), tok), 10*time.Second)
		defer cancel()
		_, err := authv1.NewTenantServiceClient(dial(t, cert)).ListTenants(ctx, &authv1.ListTenantsRequest{})
		return err
	}
	t.Run("the control token on core's certificate", func(t *testing.T) {
		require.NoError(t, list(t, core))
	})
	t.Run("the control token on another certificate of the same CA", func(t *testing.T) {
		err := list(t, other)
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
		assert.ErrorContains(t, err, "different client certificate")
	})
}
