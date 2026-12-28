package server

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// gRPC carries two unrelated surfaces over one socket: the authorization PDP,
// token introspection and peer reads (runtime, wanted by anyone with more than
// one service), and the provisioning RPCs (orchestration, dangerous).
//
// They are gated separately so an organisation can run a PDP without exposing
// tenant, client and policy creation. Collapsing them would mean taking the
// dangerous surface to obtain the safe one.
func TestGRPCSurfaceSplit(t *testing.T) {
	names := func(services []grpcService) map[string]bool {
		out := make(map[string]bool, len(services))
		for _, svc := range services {
			out[svc.name] = true
		}
		return out
	}

	t.Run("runtime services are served without the control plane", func(t *testing.T) {
		withControlPlaneConfig(t, false, config.InstanceRoleSystem)
		served := names(grpcServices(&Application{}))

		for _, runtime := range []string{
			authv1.AuthorizationService_ServiceDesc.ServiceName,
			authv1.OAuthIntrospectionService_ServiceDesc.ServiceName,
			authv1.UserService_ServiceDesc.ServiceName,
			authv1.UserProfileService_ServiceDesc.ServiceName,
		} {
			assert.True(t, served[runtime], "%s is a data-plane call, not orchestration", runtime)
		}
	})

	// Not merely refused by the interceptor — NOT REGISTERED. A registered service
	// still shows up in reflection and the health surface, telling a caller this
	// instance has an orchestrator API it does not have.
	t.Run("administrative services are absent without the control plane", func(t *testing.T) {
		withControlPlaneConfig(t, false, config.InstanceRoleSystem)
		served := names(grpcServices(&Application{}))

		for _, admin := range []string{
			authv1.TenantService_ServiceDesc.ServiceName,
			authv1.ClientService_ServiceDesc.ServiceName,
			authv1.PolicyService_ServiceDesc.ServiceName,
			authv1.SetupService_ServiceDesc.ServiceName,
			authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName,
		} {
			assert.False(t, served[admin], "%s must not be advertised on a runtime-only instance", admin)
		}
	})

	t.Run("the control plane serves everything", func(t *testing.T) {
		withControlPlaneConfig(t, true, config.InstanceRoleSystem)
		assert.Len(t, grpcServices(&Application{}), len(allGRPCServices(&Application{})))
	})

	// UserService and UserProfileService are MIXED: a peer service needs their
	// reads, but they also create, delete and re-role users. gRPC registers whole
	// services, so the write methods are refused rather than withheld.
	t.Run("write methods on mixed services are refused without the control plane", func(t *testing.T) {
		withControlPlaneConfig(t, false, config.InstanceRoleSystem)

		for _, method := range []string{
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "CreateUser"),
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "DeleteUser"),
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "AssignUserRoles"),
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ForceUserPasswordChange"),
			grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "DeleteUserProfile"),
		} {
			_, err := authenticateAndAuthorizeGRPC(context.Background(), &Application{}, newGRPCLimiter(10, time.Minute), method)
			require.Error(t, err, method)
			assert.Equal(t, codes.FailedPrecondition, status.Code(err), method)
		}
	})

	// The reads must still work, or the split has taken away the thing it exists
	// to provide.
	t.Run("reads on mixed services stay available", func(t *testing.T) {
		withControlPlaneConfig(t, false, config.InstanceRoleSystem)

		for _, method := range []string{
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "GetUser"),
			grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ListUsers"),
			grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "GetUserProfile"),
		} {
			_, err := authenticateAndAuthorizeGRPC(context.Background(), &Application{}, newGRPCLimiter(10, time.Minute), method)
			// Unauthenticated (no token) is the expected stop — NOT
			// FailedPrecondition, which would mean the method was withheld.
			assert.NotEqual(t, codes.FailedPrecondition, status.Code(err), method)
		}
	})

	// Every declared service must be classified one way or the other, so a newly
	// added one cannot land on the runtime surface by omission.
	t.Run("every service is classified", func(t *testing.T) {
		all := allGRPCServices(&Application{})
		require.NotEmpty(t, all)

		withControlPlaneConfig(t, false, config.InstanceRoleSystem)
		runtime := len(grpcServices(&Application{}))
		assert.Equal(t, len(all)-len(grpcAdministrativeServices), runtime,
			"a service added to neither group silently becomes runtime-visible")
	})
}

// bundleAuthz answers each tenant's "billing" service with its own bundle and
// records whom it was asked about.
type bundleAuthz struct {
	mockGRPCAuthz
	asked *[]iam.ServiceIdentity
}

func (b bundleAuthz) PolicyBundle(_ context.Context, id iam.ServiceIdentity) (*iam.PolicyBundle, string, error) {
	*b.asked = append(*b.asked, id)
	// The real service's tenant guard (TestServiceAuthorizationService_PolicyBundle_RequiresATenant).
	if id.TenantID <= 0 {
		return nil, "", apperror.NewForbidden("this token is not bound to a tenant")
	}
	version := fmt.Sprintf("v-tenant-%d", id.TenantID)
	return &iam.PolicyBundle{Service: id.ServiceName, Version: version, GeneratedAt: time.Unix(0, 0)}, `"` + version + `"`, nil
}

// IAM-031: a runtime-only instance (GRPC_ENABLED, control plane off) serves the
// policy bundle next to the PDP, on AuthorizationService. The deprecated
// ServiceService twin stays control-plane only.
func TestGRPCSurfaceSplit_RuntimeOnlyServesThePolicyBundle(t *testing.T) {
	withControlPlaneConfig(t, false, config.InstanceRoleSystem)
	config.GRPCEnabled = true
	initServerTestJWTKeys(t)
	tenants := rateTenants{a: uuid.New(), b: uuid.New()}
	var asked []iam.ServiceIdentity
	app := &Application{AuthorizationService: bundleAuthz{asked: &asked}, TenantRefs: tenants}

	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveGRPC(ctx, app, lis) }()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
		cancel()
		if err := <-done; err != nil {
			t.Logf("gRPC server stopped: %v", err)
		}
	})
	authz := authv1.NewAuthorizationServiceClient(conn)

	call := func(t *testing.T, subject string, opts *jwt.AccessTokenOptions) context.Context {
		t.Helper()
		token, err := jwt.GenerateAccessTokenWithOptions(subject, "", "https://auth.example.com", "billing-client", "billing-client", "provider-1", opts)
		require.NoError(t, err)
		callCtx, callCancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(callCancel)
		return metadata.NewOutgoingContext(callCtx, metadata.Pairs("authorization", "Bearer "+token))
	}
	service := func(tenant uuid.UUID) *jwt.AccessTokenOptions {
		return &jwt.AccessTokenOptions{Service: "billing", SubjectType: "service", ExtraClaims: map[string]any{"tenant_id": tenant.String()}}
	}

	t.Run("a service token gets its own bundle", func(t *testing.T) {
		asked = nil
		resp, err := authz.GetMyPolicyBundle(call(t, "billing-client", service(tenants.a)), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		require.NoError(t, err)
		assert.Equal(t, "billing", resp.GetBundle().GetService())
		assert.Equal(t, `"v-tenant-1"`, resp.GetEtag())
		assert.False(t, resp.GetNotModified())
		assert.Equal(t, []iam.ServiceIdentity{{ServiceName: "billing", ClientID: "billing-client", TenantID: 1}}, asked)
	})

	t.Run("a matching etag answers not_modified with no bundle", func(t *testing.T) {
		resp, err := authz.GetMyPolicyBundle(call(t, "billing-client", service(tenants.a)), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{IfNoneMatch: `"v-tenant-1"`})
		require.NoError(t, err)
		assert.True(t, resp.GetNotModified())
		assert.Nil(t, resp.GetBundle())
	})

	t.Run("another tenant's service of the same name gets its own tenant's bundle", func(t *testing.T) {
		asked = nil
		resp, err := authz.GetMyPolicyBundle(call(t, "billing-client", service(tenants.b)), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{IfNoneMatch: `"v-tenant-1"`})
		require.NoError(t, err)
		assert.False(t, resp.GetNotModified(), "tenant a's etag does not match tenant b's bundle")
		assert.Equal(t, `"v-tenant-2"`, resp.GetEtag())
		require.Len(t, asked, 1)
		assert.Equal(t, int64(2), asked[0].TenantID)
	})

	t.Run("denied: no token, a user token, a tenant this instance does not know", func(t *testing.T) {
		_, err := authz.GetMyPolicyBundle(context.Background(), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))

		_, err = authz.GetMyPolicyBundle(call(t, "user-1", nil), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		asked = nil
		_, err = authz.GetMyPolicyBundle(call(t, "billing-client", service(uuid.New())), &authv1.AuthorizationServiceGetMyPolicyBundleRequest{})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		require.Len(t, asked, 1)
		assert.Zero(t, asked[0].TenantID, "an unresolvable tenant is never mapped onto a known one")
	})

	t.Run("the deprecated ServiceService twin and its destructive neighbours are not served", func(t *testing.T) {
		services := authv1.NewServiceServiceClient(conn)
		// golangci-lint reads nolint, the standalone staticcheck step reads lint:ignore.
		//lint:ignore SA1019 the deprecated twin is what this asserts is withheld
		_, err := services.GetMyPolicyBundle(call(t, "billing-client", service(tenants.a)), &authv1.GetMyPolicyBundleRequest{}) //nolint:staticcheck // SA1019, as above
		assert.Equal(t, codes.Unimplemented, status.Code(err))
		_, err = services.DeleteService(call(t, "billing-client", service(tenants.a)), &authv1.DeleteServiceRequest{})
		assert.Equal(t, codes.Unimplemented, status.Code(err))
	})
}
