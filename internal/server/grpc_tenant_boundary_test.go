package server

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/federation"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	boundarySystemTenantID int64 = 1
	boundaryTenantA        int64 = 10
	boundaryTenantB        int64 = 20
)

// boundaryTenantService resolves every tenant UUID to tenant A. Every other
// method panics if reached.
type boundaryTenantService struct {
	tenant.TenantService
}

func (boundaryTenantService) GetByUUID(_ context.Context, id uuid.UUID) (*tenant.TenantServiceDataResult, error) {
	return &tenant.TenantServiceDataResult{TenantID: boundaryTenantA, TenantUUID: id}, nil
}

// Like the interceptor it installs the principal, the cross-tenant policy
// (tenant 1 is root) and a call authorizer; both policies allow any target,
// so the boundary alone decides.
func boundaryCtx(callerTenantID int64) context.Context {
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{Service: "svc", TenantID: callerTenantID})
	if callerTenantID != 0 {
		ctx = middleware.WithAuthContextValue(ctx, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenantID}})
	}
	ctx = middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: boundarySystemTenantID}, false)
	return middleware.WithGRPCCallAuthorizer(ctx, middleware.GRPCCallAuthorizer{
		Action:   "user:read",
		Resource: func(context.Context, string) error { return nil },
	})
}

// IAM-001: every User, UserProfile and WorkloadIdentityFederation RPC must
// refuse a token from tenant B that names tenant A, before reaching a service.
// The method list comes from the generated service descriptors, so a new RPC is
// covered automatically. The services are nil: reaching one panics the test.
func TestGRPCTenantBoundary_ForeignTenantRefusedOnEveryMethod(t *testing.T) {
	svc := boundaryTenantService{}
	cases := []struct {
		desc grpc.ServiceDesc
		impl any
	}{
		{authv1.UserService_ServiceDesc, user.NewUserGRPCHandler(userTenantResolver{svc}, nil)},
		{authv1.UserProfileService_ServiceDesc, user.NewUserProfileGRPCHandler(userTenantResolver{svc}, nil, nil)},
		{authv1.WorkloadIdentityFederationService_ServiceDesc, federation.NewWorkloadIdentityFederationGRPCHandler(federationTenantResolver{svc}, nil)},
	}
	for _, tc := range cases {
		for _, m := range tc.desc.Methods {
			t.Run(tc.desc.ServiceName+"/"+m.MethodName, func(t *testing.T) {
				dec := func(in any) error {
					msg := in.(proto.Message).ProtoReflect()
					field := msg.Descriptor().Fields().ByName("tenant_id")
					if field == nil {
						t.Fatalf("%s has no tenant_id field; decide how its tenant is bound before exempting it", m.MethodName)
					}
					msg.Set(field, protoreflect.ValueOfString(uuid.NewString()))
					return nil
				}
				_, err := m.Handler(tc.impl, boundaryCtx(boundaryTenantB), dec, nil)
				// NotFound, like a missing tenant: no existence oracle (TST-013).
				if code := status.Code(err); code != codes.NotFound {
					t.Fatalf("expected NotFound, got %v (%v)", code, err)
				}
			})
		}
	}
}

func TestGRPCTenantBoundary_Resolvers(t *testing.T) {
	svc := boundaryTenantService{}
	cases := []struct {
		name   string
		caller int64
		want   codes.Code
	}{
		{"own tenant allowed", boundaryTenantA, codes.OK},
		{"system tenant may act on any tenant", boundarySystemTenantID, codes.OK},
		{"other tenant refused like a missing one (TST-013)", boundaryTenantB, codes.NotFound},
		{"token without tenant refused", 0, codes.PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := userTenantResolver{svc}.GetByUUID(boundaryCtx(tc.caller), uuid.New())
			if code := status.Code(err); code != tc.want {
				t.Fatalf("user resolver: expected %v, got %v", tc.want, code)
			}
			_, err = federationTenantResolver{svc}.GetByUUID(boundaryCtx(tc.caller), uuid.New())
			if code := status.Code(err); code != tc.want {
				t.Fatalf("federation resolver: expected %v, got %v", tc.want, code)
			}
		})
	}
}
