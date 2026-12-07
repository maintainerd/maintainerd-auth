package tenant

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
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// inviterAs records the inviting user ID of every invite (0: a service).
type inviterAs struct{ by []int64 }

func (r *inviterAs) SendMemberInvite(_ context.Context, _ int64, _ string, by int64, _ string) (uuid.UUID, error) {
	r.by = append(r.by, by)
	return uuid.New(), nil
}

type failingInviter struct{}

func (failingInviter) SendMemberInvite(context.Context, int64, string, int64, string) (uuid.UUID, error) {
	return uuid.Nil, errors.New("smtp down")
}

// ECO-038: core's control token invites a new tenant's first owner; root IT
// only, never into a tenant that has an owner or into the root tenant.
func TestTenantMemberService_InviteOwnerAsRoot(t *testing.T) {
	build := func(tenant *Tenant, roles map[int64]string) (TenantMemberService, *inviterAs) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, membersOf(roles), &mockUserRepo{},
			&mockTenantRepo{findByIDFn: func(any, ...string) (*Tenant, error) { return tenant, nil }})
		inv := &inviterAs{}
		svc.(*tenantMemberService).inviter = inv
		return svc, inv
	}
	pending := &Tenant{TenantID: 1, Status: shared.StatusPending}

	t.Run("root IT invites the owner of an ownerless tenant, with no inviting user", func(t *testing.T) {
		svc, inv := build(pending, map[int64]string{})
		id, err := svc.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, id)
		assert.Equal(t, []int64{0}, inv.by)
	})
	t.Run("a caller that is not root IT on the tenant is refused", func(t *testing.T) {
		svc, inv := build(pending, map[int64]string{})
		_, err := svc.InviteOwnerAsRoot(context.Background(), 1, "owner@acme.test")
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
		assert.Empty(t, inv.by)
	})
	t.Run("a second owner is refused", func(t *testing.T) {
		svc, inv := build(pending, map[int64]string{4: shared.TenantRoleOwner})
		_, err := svc.InviteOwnerAsRoot(rootITOn(1), 1, "second@acme.test")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already has an owner")
		assert.Empty(t, inv.by)
	})
	t.Run("the root tenant gets no owner this way", func(t *testing.T) {
		svc, inv := build(&Tenant{TenantID: 1, IsSystem: true, Status: shared.StatusActive}, map[int64]string{})
		_, err := svc.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		require.Error(t, err)
		assert.Empty(t, inv.by)
	})
	t.Run("a missing tenant is not found", func(t *testing.T) {
		svc, _ := build(nil, map[int64]string{})
		_, err := svc.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		var notFound *apperror.NotFoundError
		require.ErrorAs(t, err, &notFound)
	})
	t.Run("store and inviter errors are returned, and nothing is sent", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		lookupFails := newTenantMemberServiceForTest(db, membersOf(map[int64]string{}), &mockUserRepo{},
			&mockTenantRepo{findByIDFn: func(any, ...string) (*Tenant, error) { return nil, errors.New("db") }})
		_, err := lookupFails.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		require.Error(t, err)

		ownerLookupFails := membersOf(map[int64]string{})
		ownerLookupFails.findOwnerByTenantIDFn = func(int64) (*TenantMember, error) { return nil, errors.New("db") }
		svc := newTenantMemberServiceForTest(db, ownerLookupFails, &mockUserRepo{},
			&mockTenantRepo{findByIDFn: func(any, ...string) (*Tenant, error) { return pending, nil }})
		_, err = svc.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		var internal *apperror.InternalError
		require.ErrorAs(t, err, &internal)

		sendFails, _ := build(pending, map[int64]string{})
		sendFails.(*tenantMemberService).inviter = failingInviter{}
		_, err = sendFails.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		require.Error(t, err)
	})
	t.Run("without an inviter the call fails closed", func(t *testing.T) {
		svc, _ := build(pending, map[int64]string{})
		svc.(*tenantMemberService).inviter = nil
		_, err := svc.InviteOwnerAsRoot(rootITOn(1), 1, "owner@acme.test")
		require.Error(t, err)
	})
}

func TestTenantGRPCHandler_InviteTenantOwner(t *testing.T) {
	tenantUUID := uuid.New()
	target := &TenantServiceDataResult{TenantID: 44, TenantUUID: tenantUUID, Name: "acme", Status: shared.StatusPending}
	tenants := &mockTenantService{getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil }}
	inviteID := uuid.New()

	t.Run("a service principal goes through InviteOwnerAsRoot", func(t *testing.T) {
		var got string
		h := NewTenantGRPCHandler(tenants, &mockTenantMemberService{inviteOwnerAsRootFn: func(tenantID int64, email string) (uuid.UUID, error) {
			assert.Equal(t, int64(44), tenantID)
			got = email
			return inviteID, nil
		}})
		resp, err := h.InviteTenantOwner(grpcServiceCtx(testRootTenantID), &authv1.InviteTenantOwnerRequest{TenantId: tenantUUID.String(), Email: "owner@acme.test"})
		require.NoError(t, err)
		assert.Equal(t, inviteID.String(), resp.GetInviteId())
		assert.Equal(t, "owner@acme.test", got)
	})
	t.Run("a delegated operator goes through the member rules as owner", func(t *testing.T) {
		var role string
		ms := &mockTenantMemberService{inviteMemberFn: func(_ int64, _ string, r string) (uuid.UUID, error) {
			role = r
			return inviteID, nil
		}}
		_, err := NewTenantGRPCHandler(tenants, ms).InviteTenantOwner(allowTargets(grpcAuthCtx(testRootTenantID, 7)),
			&authv1.InviteTenantOwnerRequest{TenantId: tenantUUID.String(), Email: "owner@acme.test"})
		require.NoError(t, err)
		assert.Equal(t, shared.TenantRoleOwner, role)
		assert.Equal(t, int64(7), ms.lastActorUserID)
	})
	t.Run("a bad email is InvalidArgument", func(t *testing.T) {
		_, err := NewTenantGRPCHandler(tenants, &mockTenantMemberService{}).InviteTenantOwner(grpcServiceCtx(testRootTenantID),
			&authv1.InviteTenantOwnerRequest{TenantId: tenantUUID.String(), Email: "not-an-email"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
	t.Run("a bad tenant id is InvalidArgument", func(t *testing.T) {
		_, err := NewTenantGRPCHandler(tenants, &mockTenantMemberService{}).InviteTenantOwner(grpcServiceCtx(testRootTenantID),
			&authv1.InviteTenantOwnerRequest{TenantId: "bad", Email: "owner@acme.test"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
	t.Run("an existing owner is AlreadyExists", func(t *testing.T) {
		h := NewTenantGRPCHandler(tenants, &mockTenantMemberService{inviteOwnerAsRootFn: func(int64, string) (uuid.UUID, error) {
			return uuid.Nil, apperror.NewConflict("tenant already has an owner")
		}})
		_, err := h.InviteTenantOwner(grpcServiceCtx(testRootTenantID), &authv1.InviteTenantOwnerRequest{TenantId: tenantUUID.String(), Email: "owner@acme.test"})
		assert.Equal(t, codes.AlreadyExists, status.Code(err))
	})
	t.Run("another tenant's principal does not see the tenant", func(t *testing.T) {
		_, err := NewTenantGRPCHandler(tenants, &mockTenantMemberService{}).InviteTenantOwner(grpcServiceCtx(777),
			&authv1.InviteTenantOwnerRequest{TenantId: tenantUUID.String(), Email: "owner@acme.test"})
		assert.Contains(t, []codes.Code{codes.NotFound, codes.PermissionDenied}, status.Code(err))
	})
}
