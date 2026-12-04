package user

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TEN-002: tenant:member:create is held by every tenant's super-admin, so the
// candidate list (the system tenant's users, i.e. the platform operators) must
// be refused to any caller outside the system tenant.
func TestUserService_ListMembershipCandidates_SystemTenantOnly(t *testing.T) {
	const systemTenantID int64 = 1
	callerIn := func(tenantID int64) context.Context {
		ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: tenantID}})
		return middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: systemTenantID}, false)
	}

	newSvc := func(listed *bool) UserService {
		userRepo, uiRepo, urRepo, roleRepo, tenantRepo, idpRepo, clientRepo := defaultMocks()
		tenantRepo.findSystemFn = func() (*Tenant, error) { return &Tenant{TenantID: systemTenantID, IsSystem: true}, nil }
		userRepo.findPaginatedFn = func(f UserRepositoryGetFilter) (*PaginationResult[User], error) {
			*listed = true
			require.NotNil(t, f.TenantID)
			assert.Equal(t, systemTenantID, *f.TenantID)
			return &PaginationResult[User]{Data: []User{{Username: "op"}}, Total: 1}, nil
		}
		_, svc := fullUserSvc(t, userRepo, uiRepo, urRepo, roleRepo, tenantRepo, idpRepo, clientRepo)
		return svc
	}

	t.Run("caller in a regular tenant is forbidden", func(t *testing.T) {
		listed := false
		_, _, err := newSvc(&listed).ListMembershipCandidates(callerIn(42), nil, 1, 10)
		require.Error(t, err)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
		assert.False(t, listed, "the system tenant's users must not be queried for a regular-tenant caller")
	})

	t.Run("caller in the system tenant gets the candidates", func(t *testing.T) {
		listed := false
		out, total, err := newSvc(&listed).ListMembershipCandidates(callerIn(systemTenantID), nil, 1, 10)
		require.NoError(t, err)
		assert.True(t, listed)
		assert.Equal(t, int64(1), total)
		require.Len(t, out, 1)
		assert.Equal(t, "op", out[0].Username)
	})
}
