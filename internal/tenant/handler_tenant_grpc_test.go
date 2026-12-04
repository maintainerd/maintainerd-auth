package tenant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/datatypes"
)

// testRootTenantID is the root tenant the test cross-tenant policy reports.
const testRootTenantID = int64(1)

// tenantAdmin is a user holding every tenant-management permission, as the
// interceptor guarantees of a delegated user before a handler runs.
func tenantAdmin(userID int64) *authctx.AuthUser {
	var perms []authctx.AuthPermission
	for _, p := range []string{"tenant:read", "tenant:update", "tenant:delete", "tenant-setting:read", "tenant-setting:update"} {
		perms = append(perms, authctx.AuthPermission{Name: p})
	}
	return &authctx.AuthUser{UserID: userID, UserUUID: uuid.New(), Roles: []authctx.AuthRole{{Name: "admin", Permissions: perms}}}
}

// grpcAuthCtx builds the context a request carries after the gRPC auth
// interceptor runs for a delegated USER principal (fresh step-up): the
// issuer-stamped tenant claim, the AuthContext (and so the request scope), and
// the cross-tenant policy, which allows every target.
func grpcAuthCtx(tenantID int64, actorUserID int64) context.Context {
	// Sub and UserUUID are the SAME value on a real token — UserUUID is parsed out
	// of sub — so setting only one builds a principal the issuer cannot mint.
	subjectUUID := uuid.New()
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
		TenantID: tenantID,
		UserUUID: subjectUUID,
		Sub:      subjectUUID.String(),
		Service:  "control",
		ACR:      jwt.ACRLevel2,
		AuthTime: time.Now().Unix(),
	})
	ctx = middleware.WithAuthContextValue(ctx, &authctx.AuthContext{
		User:   tenantAdmin(actorUserID),
		Tenant: &authctx.AuthTenant{TenantID: tenantID},
	})
	return middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: testRootTenantID}, true)
}

// allowTargets installs the call authorizer the interceptor adds, with a policy
// that allows any target.
func allowTargets(ctx context.Context) context.Context {
	return middleware.WithGRPCCallAuthorizer(ctx, middleware.GRPCCallAuthorizer{
		Action:   "tenant:update",
		Resource: func(context.Context, string) error { return nil },
	})
}

// grpcServiceCtx builds the context for a bare SERVICE principal: a tenant
// claim with no user identity behind it, which is what the gRPC interceptor
// produces for the control plane.
func grpcServiceCtx(tenantID int64) context.Context {
	ctx := middleware.WithAuthContextValue(
		middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{TenantID: tenantID, Service: "control"}),
		&authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: tenantID}})
	return allowTargets(middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: testRootTenantID}, true))
}

func TestTenantGRPCHandler_TenantRPCs(t *testing.T) {
	tenantUUID := uuid.New()
	now := time.Now().UTC()
	sample := &TenantServiceDataResult{
		TenantID:    44,
		TenantUUID:  tenantUUID,
		Name:        "tenant-one",
		DisplayName: "Tenant One",
		Description: "Tenant description",
		Status:      shared.StatusActive,
		Metadata:    datatypes.JSON(`{"plan":"pro"}`),
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Tenant create/update/status now require an authenticated actor. A
	// system-tenant principal is authorized for all of them (parity with HTTP);
	// build a matching claims context and a GetSystem stub that agrees on the ID.
	const sysTID = int64(1)
	// sysSubject: sub and UserUUID are one value on a real token.
	sysSubject := uuid.New()
	_ = sysSubject
	sysCtx := allowTargets(grpcAuthCtx(sysTID, 7))
	getSys := func() (*TenantServiceDataResult, error) {
		return &TenantServiceDataResult{TenantID: sysTID, IsSystem: true}, nil
	}

	t.Run("get default success and error", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{getSystemFn: func() (*TenantServiceDataResult, error) {
			return sample, nil
		}}, nil)
		resp, err := h.GetDefaultTenant(context.Background(), &authv1.GetDefaultTenantRequest{})
		require.NoError(t, err)
		assert.Equal(t, tenantUUID.String(), resp.Tenant.TenantId)
		assert.Equal(t, "pro", resp.Tenant.Metadata.AsMap()["plan"])

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: func() (*TenantServiceDataResult, error) {
			return nil, apperror.NewNotFound("missing")
		}}, nil).GetDefaultTenant(context.Background(), &authv1.GetDefaultTenantRequest{})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("list validates filters and maps rows", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getFn: func(filter TenantServiceGetFilter) (*TenantServiceGetResult, error) {
			require.NotNil(t, filter.Name)
			assert.Equal(t, "tenant", *filter.Name)
			assert.Equal(t, 2, filter.Page)
			assert.Equal(t, 5, filter.Limit)
			// A system-tenant principal stays unscoped so it can still enumerate
			// every tenant.
			assert.Empty(t, filter.TenantIDs)
			return &TenantServiceGetResult{Data: []TenantServiceDataResult{*sample}, Total: 1, Page: 2, Limit: 5, TotalPages: 3}, nil
		}}, nil)
		resp, err := h.ListTenants(sysCtx, &authv1.ListTenantsRequest{
			Name:       "tenant",
			Status:     []string{shared.StatusActive},
			Pagination: &authv1.Pagination{Page: 2, Limit: 5, SortBy: "name", SortOrder: SortOrderAsc},
		})
		require.NoError(t, err)
		assert.Len(t, resp.Tenants, 1)
		assert.Equal(t, int64(1), resp.Page.Total)

		_, err = h.ListTenants(sysCtx, &authv1.ListTenantsRequest{Pagination: &authv1.Pagination{Page: -1, Limit: 5}})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getFn: func(TenantServiceGetFilter) (*TenantServiceGetResult, error) {
			return nil, errors.New("db")
		}}, nil).ListTenants(sysCtx, &authv1.ListTenantsRequest{})
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	// Regression: ListTenants did no scoping at all, so any tenant-bound token
	// read every tenant record over gRPC while the HTTP handler scoped.
	t.Run("list is scoped to a non-system caller's own tenant", func(t *testing.T) {
		var gotFilter TenantServiceGetFilter
		h := NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getFn: func(f TenantServiceGetFilter) (*TenantServiceGetResult, error) {
			gotFilter = f
			return &TenantServiceGetResult{}, nil
		}}, nil)

		_, err := h.ListTenants(grpcAuthCtx(777, 5), &authv1.ListTenantsRequest{})
		require.NoError(t, err)
		assert.Equal(t, []int64{777}, gotFilter.TenantIDs)

		_, err = h.ListTenants(context.Background(), &authv1.ListTenantsRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("get tenant parses uuid and maps errors", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getByUUIDFn: func(id uuid.UUID) (*TenantServiceDataResult, error) {
			assert.Equal(t, tenantUUID, id)
			return sample, nil
		}}, nil)
		resp, err := h.GetTenant(sysCtx, &authv1.GetTenantRequest{TenantId: tenantUUID.String()})
		require.NoError(t, err)
		assert.Equal(t, tenantUUID.String(), resp.Tenant.TenantId)

		_, err = h.GetTenant(sysCtx, &authv1.GetTenantRequest{TenantId: "bad"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, apperror.NewNotFound("missing")
		}}, nil).GetTenant(sysCtx, &authv1.GetTenantRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	// Regression: GetTenant handed any tenant record to any authenticated
	// caller. sample belongs to tenant 44.
	t.Run("get tenant is scoped to the caller's own tenant", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return sample, nil
		}}, nil)

		_, err := h.GetTenant(grpcAuthCtx(777, 5), &authv1.GetTenantRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = h.GetTenant(grpcAuthCtx(sample.TenantID, 5), &authv1.GetTenantRequest{TenantId: tenantUUID.String()})
		require.NoError(t, err)

		_, err = h.GetTenant(context.Background(), &authv1.GetTenantRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("create tenant validates request and maps service", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{
			getSystemFn: getSys,
			createFn: func(name, displayName, description string) (*TenantServiceDataResult, error) {
				assert.Equal(t, "tenant-one", name)
				return sample, nil
			}}, nil)
		resp, err := h.CreateTenant(sysCtx, &authv1.TenantServiceCreateTenantRequest{
			Name: "tenant-one", DisplayName: "Tenant One", Description: "Long enough description", Status: shared.StatusActive,
		})
		require.NoError(t, err)
		assert.Equal(t, "tenant-one", resp.Tenant.Name)

		_, err = h.CreateTenant(sysCtx, &authv1.TenantServiceCreateTenantRequest{Name: "x"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{
			getSystemFn: getSys,
			createFn: func(string, string, string) (*TenantServiceDataResult, error) {
				return nil, apperror.NewConflict("exists")
			}}, nil).CreateTenant(sysCtx, &authv1.TenantServiceCreateTenantRequest{
			Name: "tenant-one", Description: "Long enough description", Status: shared.StatusActive,
		})
		assert.Equal(t, codes.AlreadyExists, status.Code(err))

		// Boundary: a NON-system principal is refused at the gRPC surface even
		// though it may hold tenant:create in its own tenant (the closed hole).
		regularCtx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{TenantID: 777})
		_, err = h.CreateTenant(regularCtx, &authv1.TenantServiceCreateTenantRequest{
			Name: "tenant-one", DisplayName: "Tenant One", Description: "Long enough description", Status: shared.StatusActive,
		})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
	})

	t.Run("update status public and delete", func(t *testing.T) {
		h := NewTenantGRPCHandler(&mockTenantService{
			getSystemFn: getSys,
			getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return sample, nil },
			updateFn: func(id uuid.UUID, name, displayName, description, status string) (*TenantServiceDataResult, error) {
				assert.Equal(t, tenantUUID, id)
				return sample, nil
			},
			setStatusByUUIDFn: func(id uuid.UUID, status string) (*TenantServiceDataResult, error) {
				assert.Equal(t, shared.StatusSuspended, status)
				return sample, nil
			},
			deleteByUUIDFn: func(id uuid.UUID) (*TenantServiceDataResult, error) {
				assert.Equal(t, tenantUUID, id)
				return sample, nil
			},
		}, &mockTenantMemberService{})

		updateResp, err := h.UpdateTenant(sysCtx, &authv1.TenantServiceUpdateTenantRequest{
			TenantId: tenantUUID.String(), Name: "tenant-one", DisplayName: "Tenant One", Description: "Long enough description", Status: shared.StatusActive,
		})
		require.NoError(t, err)
		assert.Equal(t, sample.Name, updateResp.Tenant.Name)

		statusResp, err := h.SetTenantStatus(sysCtx, &authv1.SetTenantStatusRequest{TenantId: tenantUUID.String(), Status: shared.StatusSuspended})
		require.NoError(t, err)
		assert.Equal(t, sample.Name, statusResp.Tenant.Name)

		// The actor now comes from the token; the body's actor_user_uuid is
		// ignored, so a spoofed one cannot stand in for a real principal.
		sysUserCtx := middleware.WithGRPCCallAuthorizer(grpcAuthCtx(sysTID, 7), middleware.GRPCCallAuthorizer{Action: "tenant:delete"})
		deleteResp, err := h.DeleteTenant(sysUserCtx, &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ActorUserId: uuid.New().String(), ConfirmName: sample.Name})
		require.NoError(t, err)
		assert.Equal(t, sample.Name, deleteResp.Tenant.Name)

		// Boundary parity with HTTP: only a system-tenant principal may delete.
		_, err = h.DeleteTenant(grpcAuthCtx(777, 7), &authv1.DeleteTenantRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.NotFound, status.Code(err))

		// A service principal carries no user identity to attribute the delete to.
		_, err = h.DeleteTenant(grpcServiceCtx(sysTID), &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ActorUserId: uuid.New().String()})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = h.UpdateTenant(sysCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: "bad"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.UpdateTenant(sysCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: tenantUUID.String(), Name: "x"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.SetTenantStatus(sysCtx, &authv1.SetTenantStatusRequest{TenantId: tenantUUID.String(), Status: "deleted"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.SetTenantStatus(sysCtx, &authv1.SetTenantStatusRequest{TenantId: "bad", Status: shared.StatusActive})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.DeleteTenant(sysUserCtx, &authv1.DeleteTenantRequest{TenantId: "bad"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		// Boundary: a principal bound to another tenant (not a member of the target,
		// not system) cannot manage this tenant.
		deniedH := NewTenantGRPCHandler(&mockTenantService{getSystemFn: getSys, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return sample, nil }}, &mockTenantMemberService{
			canManageTenantFn: func(int64, uuid.UUID) (bool, error) { return false, nil },
		})
		regularCtx := grpcAuthCtx(sample.TenantID, 9)
		_, err = deniedH.UpdateTenant(regularCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: tenantUUID.String(), Name: "tenant-one", Description: "Long enough description", Status: shared.StatusActive})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		// TEN-003: a plain member of the target tenant (not its owner) may edit
		// the description but not rename or change status; the owner may.
		memberUpdated := false
		memberTS := &mockTenantService{
			getSystemFn: getSys,
			getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return sample, nil },
			updateFn: func(uuid.UUID, string, string, string, string) (*TenantServiceDataResult, error) {
				memberUpdated = true
				return sample, nil
			},
			setStatusByUUIDFn: func(uuid.UUID, string) (*TenantServiceDataResult, error) { memberUpdated = true; return sample, nil },
		}
		memberH := NewTenantGRPCHandler(memberTS, &mockTenantMemberService{isTenantOwnerFn: func(int64, int64) (bool, error) { return false, nil }})
		_, err = memberH.UpdateTenant(regularCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: tenantUUID.String(), Name: "renamed-one", Description: "Long enough description", Status: sample.Status})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		_, err = memberH.SetTenantStatus(regularCtx, &authv1.SetTenantStatusRequest{TenantId: tenantUUID.String(), Status: shared.StatusInactive})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.False(t, memberUpdated)
		_, err = memberH.UpdateTenant(regularCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: tenantUUID.String(), Name: sample.Name, Description: "Another long description", Status: sample.Status})
		require.NoError(t, err)
		assert.True(t, memberUpdated)
		ownerH := NewTenantGRPCHandler(memberTS, &mockTenantMemberService{})
		_, err = ownerH.SetTenantStatus(regularCtx, &authv1.SetTenantStatusRequest{TenantId: tenantUUID.String(), Status: shared.StatusInactive})
		require.NoError(t, err)

		errorSvc := &mockTenantService{
			getSystemFn: getSys,
			getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return sample, nil },
			updateFn: func(uuid.UUID, string, string, string, string) (*TenantServiceDataResult, error) {
				return nil, errors.New("db")
			},
			setStatusByUUIDFn: func(uuid.UUID, string) (*TenantServiceDataResult, error) { return nil, errors.New("db") },
			deleteByUUIDFn:    func(uuid.UUID) (*TenantServiceDataResult, error) { return nil, errors.New("db") },
		}
		errHandler := NewTenantGRPCHandler(errorSvc, &mockTenantMemberService{})
		_, err = errHandler.UpdateTenant(sysCtx, &authv1.TenantServiceUpdateTenantRequest{TenantId: tenantUUID.String(), Name: "tenant-one", Description: "Long enough description", Status: shared.StatusActive})
		assert.Equal(t, codes.Internal, status.Code(err))
		_, err = errHandler.SetTenantStatus(sysCtx, &authv1.SetTenantStatusRequest{TenantId: tenantUUID.String(), Status: shared.StatusActive})
		assert.Equal(t, codes.Internal, status.Code(err))
		_, err = errHandler.DeleteTenant(sysUserCtx, &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ConfirmName: sample.Name})
		assert.Equal(t, codes.Internal, status.Code(err))

		// MTN-008: the owner deletes its own tenant with the typed confirmation; a
		// member does not, and a wrong confirmation is refused.
		ownerDelCtx := middleware.WithGRPCCallAuthorizer(regularCtx, middleware.GRPCCallAuthorizer{Action: "tenant:delete"})
		_, err = memberH.DeleteTenant(ownerDelCtx, &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ConfirmName: sample.Name})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		_, err = ownerH.DeleteTenant(ownerDelCtx, &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ConfirmName: "wrong"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = ownerH.DeleteTenant(ownerDelCtx, &authv1.DeleteTenantRequest{TenantId: tenantUUID.String(), ConfirmName: sample.Name})
		require.NoError(t, err)
	})
}

func TestTenantGRPCHandler_MemberRPCs(t *testing.T) {
	tenantUUID := uuid.New()
	memberUUID := uuid.New()
	userUUID := uuid.New()
	tenantResult := &TenantServiceDataResult{TenantID: 12, TenantUUID: tenantUUID, Name: "tenant-one"}
	member := &TenantMemberServiceDataResult{
		TenantMemberUUID: memberUUID,
		TenantID:         12,
		Role:             "owner",
		User:             &MemberUser{UserUUID: userUUID, Username: "ada", Metadata: datatypes.JSON(`{"team":"core"}`)},
	}
	// The acting user now comes from the token, so every call below runs as this
	// user no matter what actor_user_uuid the request body carries.
	const tokenActorUserID = int64(7)
	ctx := allowTargets(grpcAuthCtx(memberRPCSystemTenantID, tokenActorUserID))
	members := &mockTenantMemberService{
		listByTenantFn: func(filter TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error) {
			assert.Equal(t, int64(12), filter.TenantID)
			require.NotNil(t, filter.Role)
			return &TenantMemberServiceListResult{Data: []TenantMemberServiceDataResult{*member}, Total: 1, Page: 1, Limit: 20, TotalPages: 1}, nil
		},
		createByUserUUIDFn: func(tenantID int64, id uuid.UUID, role string) (*TenantMemberServiceDataResult, error) {
			assert.Equal(t, int64(12), tenantID)
			assert.Equal(t, userUUID, id)
			assert.Equal(t, "owner", role)
			return member, nil
		},
		updateRoleFn: func(tenantID int64, id uuid.UUID, role string) (*TenantMemberServiceDataResult, error) {
			assert.Equal(t, int64(12), tenantID)
			assert.Equal(t, memberUUID, id)
			assert.Equal(t, "member", role)
			return member, nil
		},
		deleteByUUIDFn: func(tenantID int64, id uuid.UUID) error {
			assert.Equal(t, int64(12), tenantID)
			assert.Equal(t, memberUUID, id)
			return nil
		},
	}
	handler := NewTenantGRPCHandler(
		&mockTenantService{
			getSystemFn: memberRPCSystemTenant,
			getByUUIDFn: func(id uuid.UUID) (*TenantServiceDataResult, error) {
				assert.Equal(t, tenantUUID, id)
				return tenantResult, nil
			},
		},
		members,
	)

	listResp, err := handler.ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{
		TenantId: tenantUUID.String(), Role: "owner",
	})
	require.NoError(t, err)
	require.Len(t, listResp.Members, 1)
	assert.Equal(t, "core", listResp.Members[0].User.Metadata.AsMap()["team"])

	// Every write still sends a body actor_user_uuid naming a different user;
	// the handler must ignore it in favour of the token's user.
	spoofedActor := uuid.New().String()

	addResp, err := handler.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{
		TenantId: tenantUUID.String(), UserId: userUUID.String(), Role: "owner", ActorUserId: spoofedActor,
	})
	require.NoError(t, err)
	assert.Equal(t, memberUUID.String(), addResp.Member.TenantMemberId)
	assert.Equal(t, tokenActorUserID, members.lastActorUserID)

	updateResp, err := handler.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{
		TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), Role: "member", ActorUserId: spoofedActor,
	})
	require.NoError(t, err)
	assert.Equal(t, "owner", updateResp.Member.Role)
	assert.Equal(t, tokenActorUserID, members.lastActorUserID)

	removeResp, err := handler.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{
		TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), ActorUserId: spoofedActor,
	})
	require.NoError(t, err)
	assert.True(t, removeResp.Removed)
	assert.Equal(t, tokenActorUserID, members.lastActorUserID)
}

// memberRPCSystemTenantID is the tenant the member-RPC tests authenticate
// against. It is the system tenant so the management gate passes and the tests
// can focus on the actor source and the boundary.
const memberRPCSystemTenantID = int64(1)

func memberRPCSystemTenant() (*TenantServiceDataResult, error) {
	return &TenantServiceDataResult{TenantID: memberRPCSystemTenantID, IsSystem: true}, nil
}

// Regression: the member RPCs took the acting principal from
// req.actor_user_uuid and performed no tenant-boundary check, so a tenant-B
// token could name a tenant-A member and have authorizeManager grant it
// management of tenant A — a full cross-tenant takeover.
func TestTenantGRPCHandler_MemberRPCsEnforceBoundaryAndTokenActor(t *testing.T) {
	tenantUUID := uuid.New()
	memberUUID := uuid.New()
	userUUID := uuid.New()
	tenantSvc := func() *mockTenantService {
		return &mockTenantService{
			getSystemFn: memberRPCSystemTenant,
			getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
				return &TenantServiceDataResult{TenantID: 12, TenantUUID: tenantUUID}, nil
			},
		}
	}

	t.Run("a principal of another tenant is denied every member RPC", func(t *testing.T) {
		h := NewTenantGRPCHandler(tenantSvc(), &mockTenantMemberService{
			canManageTenantFn: func(int64, uuid.UUID) (bool, error) { return false, nil },
		})
		ctx := grpcAuthCtx(777, 9)

		_, err := h.ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = h.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{
			TenantId: tenantUUID.String(), UserId: userUUID.String(), Role: "owner", ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = h.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{
			TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), Role: "owner", ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = h.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{
			TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("a service principal has no user identity and is refused", func(t *testing.T) {
		// The interceptor authenticates service tokens: they carry a tenant claim
		// but no user, so member writes fail closed rather than running as the
		// body-supplied actor. Reads inside the boundary stay allowed.
		h := NewTenantGRPCHandler(tenantSvc(), &mockTenantMemberService{})
		ctx := grpcServiceCtx(memberRPCSystemTenantID)

		_, err := h.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{
			TenantId: tenantUUID.String(), UserId: userUUID.String(), Role: "owner", ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = h.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{
			TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), Role: "owner", ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = h.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{
			TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), ActorUserId: userUUID.String(),
		})
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
	})

	t.Run("an unauthenticated caller is refused", func(t *testing.T) {
		h := NewTenantGRPCHandler(tenantSvc(), &mockTenantMemberService{})
		_, err := h.ListTenantMembers(context.Background(), &authv1.ListTenantMembersRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})
}

func TestTenantGRPCHandler_MemberRPCErrors(t *testing.T) {
	tenantUUID := uuid.New()
	memberUUID := uuid.New()
	userUUID := uuid.New()
	// A system-tenant user principal: it clears the management gate, so these
	// cases still exercise parsing, validation, and service-error mapping.
	ctx := grpcAuthCtx(memberRPCSystemTenantID, 7)

	t.Run("resolve tenant and list errors", func(t *testing.T) {
		_, err := NewTenantGRPCHandler(&mockTenantService{getSystemFn: memberRPCSystemTenant}, nil).ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{TenantId: "bad"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: memberRPCSystemTenant, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, apperror.NewNotFound("missing")
		}}, nil).ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: memberRPCSystemTenant, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{TenantID: 1}, nil
		}}, &mockTenantMemberService{}).ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{TenantId: tenantUUID.String(), Role: "superuser"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = NewTenantGRPCHandler(&mockTenantService{getSystemFn: memberRPCSystemTenant, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{TenantID: 1}, nil
		}}, &mockTenantMemberService{listByTenantFn: func(TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error) {
			return nil, errors.New("db")
		}}).ListTenantMembers(ctx, &authv1.ListTenantMembersRequest{TenantId: tenantUUID.String()})
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	t.Run("add update remove validation and service errors", func(t *testing.T) {
		baseTenant := &mockTenantService{getSystemFn: memberRPCSystemTenant, getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{TenantID: 1}, nil
		}}
		h := NewTenantGRPCHandler(baseTenant, &mockTenantMemberService{})

		_, err := h.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{TenantId: tenantUUID.String(), UserId: "bad", Role: "owner"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{TenantId: "bad", UserId: userUUID.String(), Role: "owner"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Role: "superuser"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: tenantUUID.String(), TenantMemberId: "bad", Role: "owner"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: "bad", TenantMemberId: memberUUID.String(), Role: "owner"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), Role: "superuser"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{TenantId: tenantUUID.String(), TenantMemberId: "bad"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = h.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{TenantId: "bad", TenantMemberId: memberUUID.String()})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		errMembers := &mockTenantMemberService{
			createByUserUUIDFn: func(int64, uuid.UUID, string) (*TenantMemberServiceDataResult, error) { return nil, errors.New("db") },
			updateRoleFn:       func(int64, uuid.UUID, string) (*TenantMemberServiceDataResult, error) { return nil, errors.New("db") },
			deleteByUUIDFn:     func(int64, uuid.UUID) error { return errors.New("db") },
		}
		errHandler := NewTenantGRPCHandler(baseTenant, errMembers)
		_, err = errHandler.AddTenantMember(ctx, &authv1.AddTenantMemberRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Role: "owner", ActorUserId: userUUID.String()})
		assert.Equal(t, codes.Internal, status.Code(err))
		_, err = errHandler.UpdateTenantMemberRole(ctx, &authv1.UpdateTenantMemberRoleRequest{TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), Role: "owner", ActorUserId: userUUID.String()})
		assert.Equal(t, codes.Internal, status.Code(err))
		_, err = errHandler.RemoveTenantMember(ctx, &authv1.RemoveTenantMemberRequest{TenantId: tenantUUID.String(), TenantMemberId: memberUUID.String(), ActorUserId: userUUID.String()})
		assert.Equal(t, codes.Internal, status.Code(err))
	})
}

func TestTenantGRPCHandlerHelpers(t *testing.T) {
	id := uuid.New()
	parsed, err := parseGRPCUUID(id.String(), "Thing UUID")
	require.NoError(t, err)
	assert.Equal(t, id, parsed)
	_, err = parseGRPCUUID("", "Thing UUID")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = parseGRPCUUID("bad", "Thing UUID")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	assert.Equal(t, 1, paginationDTO(nil).Page)
	assert.Equal(t, paginationDTO(&authv1.Pagination{}).Limit, paginationDTO(nil).Limit)
	assert.Nil(t, tenantProto(nil))
	assert.Nil(t, tenantMemberProto(nil))
	assert.Nil(t, tenantMemberUserProto(nil))
	assert.Nil(t, jsonStruct(nil))
	assert.Nil(t, jsonStruct([]byte(`{bad}`)))
	require.NotNil(t, jsonStruct([]byte(`{"ok":true}`)))

	value := true
	assert.Same(t, &value, optionalBool(&value))
	assert.Nil(t, optionalBool(nil))
	assert.Nil(t, optionalString(""))
	require.NotNil(t, optionalString("x"))
}

// TEN-017: on a controlled instance core owns tenant lifecycle. A user
// principal (direct or delegated) gets tenant_managed_by_controller on every
// lifecycle RPC, as on REST; the controller's service principal creates,
// renames, suspends and deletes. Display fields stay editable by users.
func TestTenantGRPCHandler_ControlledModeLifecycleIsTheControllers(t *testing.T) {
	orig := config.ControlPlaneEnabled
	config.ControlPlaneEnabled = true
	t.Cleanup(func() { config.ControlPlaneEnabled = orig })

	const rootID = testRootTenantID
	target := &TenantServiceDataResult{TenantID: 44, TenantUUID: uuid.New(), Name: "acme", DisplayName: "Acme", Description: "A long enough description", Status: shared.StatusActive}
	var deleted bool
	h := NewTenantGRPCHandler(&mockTenantService{
		getSystemFn: func() (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{TenantID: rootID, IsSystem: true}, nil
		},
		getByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { return target, nil },
		createFn: func(n, dn, d string) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{Name: n, DisplayName: dn, Description: d, Status: shared.StatusPending}, nil
		},
		updateFn: func(_ uuid.UUID, n, dn, d, s string) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{Name: n, DisplayName: dn, Description: d, Status: s}, nil
		},
		setStatusByUUIDFn: func(_ uuid.UUID, s string) (*TenantServiceDataResult, error) {
			return &TenantServiceDataResult{Name: target.Name, Status: s}, nil
		},
		deleteByUUIDFn: func(uuid.UUID) (*TenantServiceDataResult, error) { deleted = true; return target, nil },
	}, &mockTenantMemberService{})
	id := target.TenantUUID.String()
	create := &authv1.TenantServiceCreateTenantRequest{Name: "beta", DisplayName: "Beta", Description: "A long enough description"}
	rename := &authv1.TenantServiceUpdateTenantRequest{TenantId: id, Name: "acme2", DisplayName: target.DisplayName, Description: target.Description, Status: target.Status}
	setStatus := &authv1.SetTenantStatusRequest{TenantId: id, Status: shared.StatusSuspended}
	del := &authv1.DeleteTenantRequest{TenantId: id, ConfirmName: target.Name}

	t.Run("a user principal is refused", func(t *testing.T) {
		user := allowTargets(grpcAuthCtx(rootID, 7))
		refused := func(err error) {
			t.Helper()
			assert.Equal(t, codes.PermissionDenied, status.Code(err))
			assert.Contains(t, status.Convert(err).Message(), "control plane")
		}
		_, err := h.CreateTenant(user, create)
		refused(err)
		_, err = h.UpdateTenant(user, rename)
		refused(err)
		_, err = h.SetTenantStatus(user, setStatus)
		refused(err)
		_, err = h.DeleteTenant(middleware.WithGRPCCallAuthorizer(grpcAuthCtx(rootID, 7), middleware.GRPCCallAuthorizer{Action: "tenant:delete"}), del)
		refused(err)
		assert.False(t, deleted)

		resp, err := h.UpdateTenant(user, &authv1.TenantServiceUpdateTenantRequest{TenantId: id, Name: target.Name, DisplayName: "Acme Inc", Description: target.Description, Status: target.Status})
		require.NoError(t, err, "display fields stay editable")
		assert.Equal(t, "Acme Inc", resp.Tenant.DisplayName)
	})

	t.Run("the controller's service principal runs the lifecycle", func(t *testing.T) {
		svc := grpcServiceCtx(rootID)
		_, err := h.CreateTenant(svc, create)
		require.NoError(t, err)
		_, err = h.UpdateTenant(svc, rename)
		require.NoError(t, err)
		_, err = h.SetTenantStatus(svc, setStatus)
		require.NoError(t, err)
		_, err = h.DeleteTenant(svc, del)
		require.NoError(t, err)
		assert.True(t, deleted)
	})
}
