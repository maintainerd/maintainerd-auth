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

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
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

// auditRows is an audit repository that keeps every row the real logger writes.
type auditRows struct {
	auditlog.ManagementAuditLogRepository
	rows []auditlog.ManagementAuditLog
}

func (a *auditRows) Create(r *auditlog.ManagementAuditLog) error {
	a.rows = append(a.rows, *r)
	return nil
}

// MTN-013: root IT's REST action on another tenant is logged in that tenant,
// naming the root as the actor's tenant, and twinned in the root's own log.
func TestRootITAction_AuditedInBothTenants(t *testing.T) {
	const root, acme = int64(1), int64(44)
	target := &TenantServiceDataResult{TenantID: acme, Name: "acme", Status: shared.StatusActive}
	ts := &mockTenantService{
		getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
		getSystemFn: func() (*TenantServiceDataResult, error) { return &TenantServiceDataResult{TenantID: root}, nil },
		setStatusByUUIDFn: func(uuid.UUID, string) (*TenantServiceDataResult, error) {
			return target, nil
		},
	}
	repo := &auditRows{}
	h := newTenantHandler(ts, &mockTenantMemberService{})
	h.SetAuditLogger(auditlog.NewManagementAuditLogger(repo))

	r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPatch, "/", map[string]any{"status": shared.StatusSuspended}), "tenant_uuid", testResourceUUID.String()))
	w := httptest.NewRecorder()
	h.SetStatus(w, r)

	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	if assert.Len(t, repo.rows, 2) {
		assert.Equal(t, acme, *repo.rows[0].TenantID)
		assert.Equal(t, root, *repo.rows[0].ActorTenantID)
		assert.Equal(t, root, *repo.rows[1].TenantID)
		assert.Equal(t, "tenant.set_status", repo.rows[1].Action)
	}
}
