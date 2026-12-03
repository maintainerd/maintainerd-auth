package tenant

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// grantOnly is a cross-tenant policy whose PDP grants root IT one tenant.
type grantOnly struct{ root, granted int64 }

func (g grantOnly) RootTenantID(context.Context) (int64, error) { return g.root, nil }

func (g grantOnly) AllowOnTenant(_ context.Context, _ middleware.CrossTenantPrincipal, _ string, target int64) error {
	if target != g.granted {
		return apperror.NewForbidden("policy does not allow this tenant")
	}
	return nil
}

// MTN-004: a root operator granted tenant:update on one tenant updates it and is
// refused on every other, with the same outcome on REST and gRPC. No root
// tenant_members row is involved: the member service refuses every membership
// check here.
func TestCrossTenantGrant_SameOutcomeOnRESTAndGRPC(t *testing.T) {
	const root, acme, other = int64(1), int64(44), int64(55)
	policy := grantOnly{root: root, granted: acme}
	notMember := &mockTenantMemberService{canManageTenantFn: func(int64, uuid.UUID) (bool, error) { return false, nil }}

	for _, tc := range []struct {
		name   string
		target int64
		ok     bool
	}{{"granted tenant", acme, true}, {"any other tenant", other, false}} {
		t.Run(tc.name, func(t *testing.T) {
			target := &TenantServiceDataResult{TenantID: tc.target, Name: "acme", Status: shared.StatusActive}
			updated := 0
			ts := &mockTenantService{
				getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
				getSystemFn: func() (*TenantServiceDataResult, error) { return &TenantServiceDataResult{TenantID: root}, nil },
				updateFn: func(uuid.UUID, string, string, string, string) (*TenantServiceDataResult, error) {
					updated++
					return target, nil
				},
			}

			// REST: PUT /tenants/{tenant_uuid} as a root-tenant user.
			r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPut, "/", map[string]any{
				"name": "acme", "display_name": "Acme", "description": "A long enough description", "status": shared.StatusActive,
			}), "tenant_uuid", testResourceUUID.String()))
			r = r.WithContext(middleware.WithCrossTenantPolicy(r.Context(), policy, true))
			w := httptest.NewRecorder()
			newTenantHandler(ts, notMember).Update(w, r)

			// gRPC: UpdateTenant as a root-tenant delegated user.
			ctx := middleware.WithCrossTenantPolicy(allowTargets(grpcAuthCtx(root, 7)), policy, true)
			_, err := NewTenantGRPCHandler(ts, notMember).UpdateTenant(ctx, &authv1.TenantServiceUpdateTenantRequest{
				TenantId: uuid.NewString(), Name: "acme", DisplayName: "Acme", Description: "A long enough description", Status: shared.StatusActive,
			})

			if tc.ok {
				assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
				assert.NoError(t, err)
				assert.Equal(t, 2, updated)
				return
			}
			assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			assert.Equal(t, codes.PermissionDenied, status.Code(err))
			assert.Zero(t, updated)
		})
	}
}
