package grpcutil

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
)

func TestParseUUID(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		_, err := ParseUUID("", "Tenant UUID")
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "Tenant UUID is required")
	})
	t.Run("malformed", func(t *testing.T) {
		_, err := ParseUUID("nope", "Tenant UUID")
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Contains(t, status.Convert(err).Message(), "Invalid Tenant UUID")
	})
	t.Run("valid", func(t *testing.T) {
		want := uuid.New()
		got, err := ParseUUID(want.String(), "Tenant UUID")
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})
}

func TestOptionalString(t *testing.T) {
	assert.Nil(t, OptionalString(""))
	assert.Equal(t, "x", *OptionalString("x"))
}

// ARC-006: every gRPC list defaults like REST (pagination.DefaultPageSize). The
// client service alone used to default to 10.
func TestPagination(t *testing.T) {
	assert.Equal(t, pagination.PaginationRequestDTO{Page: 1, Limit: pagination.DefaultPageSize}, Pagination(nil))
	assert.Equal(t, pagination.PaginationRequestDTO{Page: 1, Limit: pagination.DefaultPageSize}, Pagination(&authv1.Pagination{}))
	assert.Equal(t, pagination.PaginationRequestDTO{Page: 3, Limit: 7, SortBy: "name", SortOrder: "asc"},
		Pagination(&authv1.Pagination{Page: 3, Limit: 7, SortBy: "name", SortOrder: "asc"}))
}

func TestPageProto(t *testing.T) {
	assert.Equal(t, &authv1.PageMetadata{Total: 9, Page: 2, Limit: 5, TotalPages: 2}, PageProto(9, 2, 5, 2))
	assert.Equal(t, &authv1.PageMetadata{Page: 2, Limit: 5, TotalOmitted: true},
		PageProto(pagination.TotalOmitted, 2, 5, pagination.TotalOmitted), "a skipped COUNT sets total_omitted (D2)")
}

// D2: Pagination.include_total=false reaches the services as the same context
// switch REST's include_total=false sets; unset or true keeps the COUNT.
func TestIncludeTotalUnaryInterceptor(t *testing.T) {
	no, yes := false, true
	cases := map[string]struct {
		req  any
		want bool
	}{
		"include_total=false": {&authv1.ListRolesRequest{Pagination: &authv1.Pagination{IncludeTotal: &no}}, false},
		"include_total=true":  {&authv1.ListRolesRequest{Pagination: &authv1.Pagination{IncludeTotal: &yes}}, true},
		"include_total unset": {&authv1.ListRolesRequest{Pagination: &authv1.Pagination{}}, true},
		"no pagination":       {&authv1.ListRolesRequest{}, true},
		"not a list request":  {&authv1.GetDefaultTenantRequest{}, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := true
			_, err := IncludeTotalUnaryInterceptor(context.Background(), tc.req, nil, func(ctx context.Context, _ any) (any, error) {
				got = pagination.IncludeTotal(ctx)
				return nil, nil
			})
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// callerCtx is what the gRPC interceptor installs for a service token bound to
// callerTenantID, with tenant 1 as the root tenant and a permissive call
// authorizer, so the boundary alone decides.
func callerCtx(callerTenantID int64) context.Context {
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{Service: "svc", TenantID: callerTenantID})
	if callerTenantID != 0 {
		ctx = middleware.WithAuthContextValue(ctx, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenantID}})
	}
	ctx = middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: 1}, false)
	return middleware.WithGRPCCallAuthorizer(ctx, middleware.GRPCCallAuthorizer{
		Action:   "user:read",
		Resource: func(context.Context, string) error { return nil },
	})
}

func TestResolveTenant(t *testing.T) {
	const target int64 = 10
	lookup := func(_ context.Context, id uuid.UUID) (int64, error) { return target, nil }
	identity := func(id int64) int64 { return id }

	boundary := []struct {
		name   string
		caller int64
		want   codes.Code
	}{
		{"own tenant allowed", target, codes.OK},
		{"system tenant may act on any tenant", 1, codes.OK},
		{"other tenant refused like a missing one (TST-013)", 20, codes.NotFound},
		{"token without tenant refused", 0, codes.PermissionDenied},
	}
	for _, tc := range boundary {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveTenant(callerCtx(tc.caller), uuid.NewString(), lookup, identity)
			require.Equal(t, tc.want, status.Code(err), "%v", err)
			if tc.want == codes.OK {
				assert.Equal(t, target, got)
			}
		})
	}

	t.Run("malformed tenant id never reaches the lookup", func(t *testing.T) {
		called := false
		_, err := ResolveTenant(callerCtx(target), "nope", func(context.Context, uuid.UUID) (int64, error) {
			called = true
			return target, nil
		}, identity)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.False(t, called)
	})
	t.Run("lookup error is mapped", func(t *testing.T) {
		_, err := ResolveTenant(callerCtx(target), uuid.NewString(), func(context.Context, uuid.UUID) (int64, error) {
			return 0, apperror.NewNotFound("Tenant")
		}, identity)
		assert.Equal(t, codes.NotFound, status.Code(err))
		_, err = ResolveTenant(callerCtx(target), uuid.NewString(), func(context.Context, uuid.UUID) (int64, error) {
			return 0, errors.New("db down")
		}, identity)
		assert.Equal(t, codes.Internal, status.Code(err))
	})
}
