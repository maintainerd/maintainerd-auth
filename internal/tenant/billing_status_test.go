package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// billingCtx is core's bare control token on the root tenant, after the
// interceptor: the call action is the billing action, every target allowed.
func billingCtx(policy middleware.CrossTenantPolicy) context.Context {
	ctx := middleware.WithCrossTenantPolicy(grpcServiceCtx(testRootTenantID), policy, true)
	return middleware.WithGRPCCallAuthorizer(ctx, middleware.GRPCCallAuthorizer{
		Action:   "tenant:status:billing",
		Resource: func(context.Context, string) error { return nil },
	})
}

// IAM-033: core's bare control token suspends and reactivates a customer
// tenant, and the reason reaches the service.
func TestSetTenantBillingStatus_CoreSuspendsAndReactivates(t *testing.T) {
	const acme = int64(44)
	target := &TenantServiceDataResult{TenantID: acme, TenantUUID: uuid.New(), Name: "acme", Status: shared.StatusActive}
	var got []string
	ts := &mockTenantService{
		getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
		setBillingStatusFn: func(id uuid.UUID, s, reason string) (*TenantServiceDataResult, error) {
			assert.Equal(t, target.TenantUUID, id)
			got = append(got, s+":"+reason)
			return target, nil
		},
		setStatusByUUIDFn: func(uuid.UUID, string) (*TenantServiceDataResult, error) {
			t.Fatal("the billing RPC must not use the general status change")
			return nil, nil
		},
	}
	h := NewTenantGRPCHandler(ts, &mockTenantMemberService{})
	ctx := billingCtx(grantOnly{root: testRootTenantID, granted: acme})

	for _, s := range []string{shared.StatusSuspended, shared.StatusActive} {
		resp, err := h.SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: target.TenantUUID.String(), Status: s, Reason: "invoice INV-42 overdue"})
		require.NoError(t, err, s)
		assert.Equal(t, "acme", resp.GetTenant().GetName())
	}
	assert.Equal(t, []string{"suspended:invoice INV-42 overdue", "active:invoice INV-42 overdue"}, got)
}

// The denied neighbours: any other status, a missing or malformed reason, a
// tenant the policy does not cover, and a regular tenant's own admin.
func TestSetTenantBillingStatus_Refusals(t *testing.T) {
	const acme, other = int64(44), int64(55)
	reached := 0
	newHandler := func(targetID int64, ms *mockTenantMemberService) *TenantGRPCHandler {
		target := &TenantServiceDataResult{TenantID: targetID, TenantUUID: uuid.New(), Name: "acme", Status: shared.StatusActive}
		return NewTenantGRPCHandler(&mockTenantService{
			getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
			setBillingStatusFn: func(uuid.UUID, string, string) (*TenantServiceDataResult, error) {
				reached++
				return target, nil
			},
		}, ms)
	}
	ctx := billingCtx(grantOnly{root: testRootTenantID, granted: acme})
	id := uuid.NewString()

	for _, tc := range []struct {
		name, status, reason string
	}{
		{"deleted is not a billing status", "deleted", "billing"},
		{"inactive is not a billing status", shared.StatusInactive, "billing"},
		{"pending is not a billing status", shared.StatusPending, "billing"},
		{"no status", "", "billing"},
		{"no reason", shared.StatusSuspended, ""},
		{"reason too long", shared.StatusSuspended, strings.Repeat("x", 257)},
		{"reason with a newline", shared.StatusSuspended, "billing\nforged audit line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newHandler(acme, &mockTenantMemberService{}).SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: id, Status: tc.status, Reason: tc.reason})
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}

	_, err := newHandler(acme, &mockTenantMemberService{}).SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: "bad", Status: shared.StatusSuspended, Reason: "billing"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "malformed tenant id")

	// Another tenant: the cross-tenant PDP check names the billing action, and
	// this policy covers acme only.
	_, err = newHandler(other, &mockTenantMemberService{}).SetTenantBillingStatus(ctx, &authv1.SetTenantBillingStatusRequest{TenantId: id, Status: shared.StatusSuspended, Reason: "billing"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a tenant the policy does not cover")

	// A tenant's own owner (the mock's default member answers) cannot suspend or
	// lift a suspension, even holding the action: platform states stay with the
	// root tenant (TEN-003).
	adminCtx := middleware.WithGRPCCallAuthorizer(grpcAuthCtx(acme, 9), middleware.GRPCCallAuthorizer{Action: "tenant:status:billing"})
	_, err = newHandler(acme, &mockTenantMemberService{}).SetTenantBillingStatus(adminCtx, &authv1.SetTenantBillingStatusRequest{TenantId: id, Status: shared.StatusSuspended, Reason: "billing"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a regular tenant's owner")

	assert.Zero(t, reached, "no refusal reaches the service")
}

func TestSetTenantBillingStatus_ServiceErrors(t *testing.T) {
	ctx := billingCtx(grantOnly{root: testRootTenantID, granted: 44})
	req := &authv1.SetTenantBillingStatusRequest{TenantId: uuid.NewString(), Status: shared.StatusSuspended, Reason: "billing"}

	_, err := NewTenantGRPCHandler(&mockTenantService{
		getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return nil, nil },
	}, &mockTenantMemberService{}).SetTenantBillingStatus(ctx, req)
	assert.Equal(t, codes.NotFound, status.Code(err))

	target := &TenantServiceDataResult{TenantID: 44, Status: shared.StatusActive}
	_, err = NewTenantGRPCHandler(&mockTenantService{
		getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
		setBillingStatusFn: func(uuid.UUID, string, string) (*TenantServiceDataResult, error) {
			return nil, errors.New("db")
		},
	}, &mockTenantMemberService{}).SetTenantBillingStatus(ctx, req)
	assert.Equal(t, codes.Internal, status.Code(err))
}

// The audit row names the machine caller and carries the reason, under its own
// action, and the root tenant can never be suspended.
func TestTenantService_SetBillingStatusByUUID(t *testing.T) {
	acme := newTenant(44, "acme")
	repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return acme, nil }}
	rec, logs := testAudit(t)
	svc := newTestTenantService(t, TenantServiceDeps{TenantRepo: repo, Audit: rec})

	ctx, trail := middleware.WithAuditTrail(context.Background())
	trail.SetCaller(middleware.AuditCaller{Transport: "grpc", Method: "/maintainerd.auth.v1.TenantService/SetTenantBillingStatus", Principal: "svc-core"})

	_, err := svc.SetBillingStatusByUUID(ctx, acme.TenantUUID, shared.StatusSuspended, "invoice INV-42 overdue")
	require.NoError(t, err)
	require.Len(t, logs.entries, 1)
	row := logs.entries[0]
	assert.Equal(t, "tenant.set_billing_status", row.Action)
	assert.Nil(t, row.ActorUserID, "a machine call has no user actor")
	var changes struct {
		Reason string                  `json:"reason"`
		Caller *middleware.AuditCaller `json:"caller"`
	}
	require.NoError(t, json.Unmarshal([]byte(row.Changes), &changes))
	assert.Equal(t, "invoice INV-42 overdue", changes.Reason)
	require.NotNil(t, changes.Caller)
	assert.Equal(t, "svc-core", changes.Caller.Principal)

	// The service re-checks the status itself: no transport widens the action.
	for _, s := range []string{"deleted", shared.StatusInactive, shared.StatusPending} {
		_, err = svc.SetBillingStatusByUUID(ctx, acme.TenantUUID, s, "billing")
		assert.Error(t, err, s)
	}
	_, err = svc.SetBillingStatusByUUID(ctx, acme.TenantUUID, shared.StatusSuspended, "")
	assert.Error(t, err, "a reason is required")
	assert.Len(t, logs.entries, 1, "a refused change writes no audit row")

	// Billing never activates a pending tenant (its owner does, MTN-018) nor
	// revives an inactive one.
	for _, current := range []string{shared.StatusPending, shared.StatusInactive} {
		other := newTenant(45, "globex")
		other.Status = current
		otherRepo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return other, nil }}
		_, err = newTestTenantService(t, TenantServiceDeps{TenantRepo: otherRepo}).SetBillingStatusByUUID(ctx, other.TenantUUID, shared.StatusActive, "billing")
		var conflict *apperror.ConflictError
		assert.ErrorAs(t, err, &conflict, current)
	}

	root := newTenant(1, "maintainerd")
	root.IsSystem = true
	rootRepo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return root, nil }}
	_, err = newTestTenantService(t, TenantServiceDeps{TenantRepo: rootRepo}).SetBillingStatusByUUID(ctx, root.TenantUUID, shared.StatusSuspended, "billing")
	assert.Error(t, err, "the root tenant cannot be suspended")

	// The general status change keeps its own audit action and no reason.
	_, err = svc.SetStatusByUUID(context.Background(), acme.TenantUUID, shared.StatusInactive)
	require.NoError(t, err)
	assert.Equal(t, "tenant.set_status", logs.entries[1].Action)
	assert.NotContains(t, logs.entries[1].Changes, `"reason"`)
}
