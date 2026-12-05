package grpcutil

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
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
