package tenant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// recordingInviter records the membership invites a test sends.
type recordingInviter struct{ sent []string }

func (r *recordingInviter) SendMemberInvite(_ context.Context, tenantID int64, email string, _ int64, role string) (uuid.UUID, error) {
	r.sent = append(r.sent, email+":"+role)
	return uuid.New(), nil
}

// membersOf answers FindByTenantAndUser from a userID → role map for tenant 1,
// and FindOwnerByTenantID from the map's owner.
func membersOf(roles map[int64]string) *mockTenantMemberRepo {
	return &mockTenantMemberRepo{
		findByTenantAndUserFn: func(tID, uID int64) (*TenantMember, error) {
			if r, ok := roles[uID]; ok && tID == 1 {
				return &TenantMember{TenantID: 1, UserID: uID, Role: r}, nil
			}
			return nil, nil
		},
		findOwnerByTenantIDFn: func(int64) (*TenantMember, error) {
			for id, r := range roles {
				if r == shared.TenantRoleOwner {
					return &TenantMember{TenantID: 1, UserID: id, Role: r}, nil
				}
			}
			return nil, nil
		},
	}
}

// MTN-006: owners and members are accounts of their own tenant. The owner and
// admins (the meaning of "admin") invite, add and remove members; a plain
// member does not; root IT invites a pending tenant's first owner.
func TestTenantMemberService_TenantLocalMembership(t *testing.T) {
	const owner, admin, member = int64(4), int64(5), int64(6)
	roles := map[int64]string{owner: shared.TenantRoleOwner, admin: shared.TenantRoleAdmin, member: shared.TenantRoleMember}
	tenants := &mockTenantRepo{findByIDFn: func(any, ...string) (*Tenant, error) {
		return &Tenant{TenantID: 1, Status: shared.StatusPending}, nil
	}}
	build := func(repo *mockTenantMemberRepo) (TenantMemberService, *recordingInviter) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, repo, &mockUserRepo{}, tenants)
		inv := &recordingInviter{}
		svc.(*tenantMemberService).inviter = (inv)
		return svc, inv
	}

	t.Run("the owner and an admin invite members; a member does not", func(t *testing.T) {
		svc, inv := build(membersOf(roles))
		_, err := svc.InviteMember(context.Background(), 1, "a@acme.test", shared.TenantRoleMember, owner)
		require.NoError(t, err)
		_, err = svc.InviteMember(context.Background(), 1, "b@acme.test", shared.TenantRoleMember, admin)
		require.NoError(t, err)
		_, err = svc.InviteMember(context.Background(), 1, "c@acme.test", shared.TenantRoleMember, member)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only the tenant owner or an admin")
		assert.Equal(t, []string{"a@acme.test:member", "b@acme.test:member"}, inv.sent)
	})

	t.Run("only root IT invites an owner, and only into an ownerless tenant", func(t *testing.T) {
		svc, _ := build(membersOf(roles))
		_, err := svc.InviteMember(context.Background(), 1, "x@acme.test", shared.TenantRoleOwner, owner)
		require.Error(t, err)
		_, err = svc.InviteMember(rootITOn(1), 1, "x@acme.test", shared.TenantRoleOwner, 99)
		require.Error(t, err, "the tenant already has an owner")
		assert.Contains(t, err.Error(), "already has an owner")

		svc, inv := build(membersOf(map[int64]string{}))
		_, err = svc.InviteMember(rootITOn(1), 1, "first@acme.test", shared.TenantRoleOwner, 99)
		require.NoError(t, err)
		assert.Equal(t, []string{"first@acme.test:owner"}, inv.sent)
	})

	t.Run("a plain member cannot remove members; an admin can", func(t *testing.T) {
		repo := membersOf(roles)
		repo.findByTenantMemberUUIDFn = func(uuid.UUID) (*TenantMember, error) {
			return &TenantMember{TenantID: 1, UserID: 8, Role: shared.TenantRoleMember}, nil
		}
		svc, _ := build(repo)
		err := svc.DeleteByUUID(context.Background(), 1, uuid.New(), member)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only the tenant owner or an admin")

		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE users SET status`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE user_sessions`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE oauth_refresh_tokens`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()
		require.NoError(t, newTenantMemberServiceForTest(db, repo, &mockUserRepo{}, tenants).DeleteByUUID(context.Background(), 1, uuid.New(), admin))
	})

	t.Run("a tenant user is added without any copy; another tenant's user does not exist", func(t *testing.T) {
		repo := membersOf(roles)
		repo.createFn = func(e *TenantMember) (*TenantMember, error) { return e, nil }
		users := &mockUserRepo{findByUUIDFn: func(id uuid.UUID) (*MemberUser, error) {
			return &MemberUser{UserID: 20, TenantID: 1}, nil
		}}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		prov := &testUserProvisioner{}
		svc := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  repo,
			Users:       users,
			TenantRepo:  tenants,
			UOW:         NewGormUnitOfWork(db, tenants, repo, nil),
			Provisioner: prov,
			OwnerRoles:  prov,
		})
		res, err := svc.CreateByUserUUID(context.Background(), 1, uuid.New(), shared.TenantRoleMember, admin)
		require.NoError(t, err)
		assert.Equal(t, int64(20), res.UserID)
		assert.Empty(t, prov.ensured, "a tenant-local account is not copied")

		other := &mockUserRepo{findByUUIDFn: func(uuid.UUID) (*MemberUser, error) { return &MemberUser{UserID: 21, TenantID: 55}, nil }}
		_, err = newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  repo,
			Users:       other,
			TenantRepo:  tenants,
			Provisioner: prov,
			OwnerRoles:  prov,
		}).CreateByUserUUID(context.Background(), 1, uuid.New(), shared.TenantRoleMember, admin)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("the owner cannot add a root operator; root IT can", func(t *testing.T) {
		rootUser := &mockUserRepo{findByUUIDFn: func(uuid.UUID) (*MemberUser, error) { return &MemberUser{UserID: 30, TenantID: 999}, nil }}
		_, err := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  membersOf(roles),
			Users:       rootUser,
			TenantRepo:  tenants,
			Provisioner: &testUserProvisioner{},
			OwnerRoles:  &testUserProvisioner{},
		}).
			CreateByUserUUID(context.Background(), 1, uuid.New(), shared.TenantRoleMember, owner)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only root IT can add a platform operator")
	})

	t.Run("accepting an owner invite grants super-admin and activates the tenant", func(t *testing.T) {
		repo := membersOf(map[int64]string{})
		repo.createFn = func(e *TenantMember) (*TenantMember, error) { return e, nil }
		var activated string
		pending := &mockTenantRepo{
			findByIDFn:       func(any, ...string) (*Tenant, error) { return &Tenant{TenantID: 1, Status: shared.StatusPending}, nil },
			createOrUpdateFn: func(e *Tenant) (*Tenant, error) { activated = e.Status; return e, nil },
		}
		var granted int64
		prov := &testUserProvisioner{grantFn: func(_ context.Context, userID, _ int64, role string) error {
			granted = userID
			assert.Equal(t, shared.RoleSuperAdmin, role)
			return nil
		}}
		svc := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  repo,
			Users:       &mockUserRepo{},
			TenantRepo:  pending,
			Provisioner: prov,
			OwnerRoles:  prov,
		})
		require.NoError(t, svc.JoinByInvite(context.Background(), 1, 40, shared.TenantRoleOwner))
		assert.Equal(t, int64(40), granted)
		assert.Equal(t, shared.StatusActive, activated)
		require.Error(t, svc.JoinByInvite(context.Background(), 1, 41, "superuser"))
	})
}

func TestTenantHandler_InviteMember(t *testing.T) {
	ts := &mockTenantService{getByUUIDFn: currentTenant}
	invite := func(ms *mockTenantMemberService, body any) *httptest.ResponseRecorder {
		r := withTenantAndUser(withChiParam(jsonReq(t, http.MethodPost, "/", body), "tenant_uuid", testResourceUUID.String()))
		w := httptest.NewRecorder()
		newTenantHandler(ts, ms).InviteMember(w, r)
		return w
	}
	t.Run("invalid email returns 400", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, invite(nil, map[string]any{"email": "nope", "role": "member"}).Code)
	})
	t.Run("invalid role returns 400", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, invite(nil, map[string]any{"email": "a@acme.test", "role": "root"}).Code)
	})
	t.Run("a refused invite returns the service error", func(t *testing.T) {
		ms := &mockTenantMemberService{inviteMemberFn: func(int64, string, string) (uuid.UUID, error) {
			return uuid.Nil, apperror.NewForbidden("only the tenant owner or an admin can manage members")
		}}
		assert.Equal(t, http.StatusForbidden, invite(ms, map[string]any{"email": "a@acme.test", "role": "member"}).Code)
	})
	t.Run("success returns 201 with the invite id", func(t *testing.T) {
		id := uuid.New()
		ms := &mockTenantMemberService{inviteMemberFn: func(tenantID int64, email, role string) (uuid.UUID, error) {
			assert.Equal(t, int64(1), tenantID)
			assert.Equal(t, "a@acme.test", email)
			assert.Equal(t, "admin", role)
			return id, nil
		}}
		w := invite(ms, map[string]any{"email": "a@acme.test", "role": "admin"})
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), id.String())
	})
}

// MTN-024: "admin" comes with the tenant's super-admin role, so it is given
// like ownership: by the owner or from outside by root IT, and it is taken back
// with the role.
func TestTenantMemberService_AdminHoldsSuperAdmin(t *testing.T) {
	const owner, admin, member = int64(4), int64(5), int64(6)
	roles := map[int64]string{owner: shared.TenantRoleOwner, admin: shared.TenantRoleAdmin, member: shared.TenantRoleMember}
	insideRoot := middleware.WithCrossTenantPolicy(
		tenancy.With(context.Background(), &tenancy.Scope{TenantID: 1, ActorTenant: 1}), middleware.FixedCrossTenantPolicy{RootID: 1}, true)
	require.True(t, middleware.RootITOn(insideRoot, 1), "every caller inside the root tenant counts as root IT there")

	type outcome struct {
		granted, revoked []int64
		recordingAccessInvalidator
	}
	build := func(t *testing.T, targetRole string) (TenantMemberService, *outcome) {
		out := &outcome{}
		repo := membersOf(roles)
		repo.findByTenantMemberUUIDFn = func(uuid.UUID) (*TenantMember, error) {
			return &TenantMember{TenantID: 1, UserID: 8, Role: targetRole}, nil
		}
		svc := newTenantMemberServiceForTest(nil, repo, &mockUserRepo{findByUUIDFn: func(id uuid.UUID) (*MemberUser, error) {
			return &MemberUser{UserID: 8, UserUUID: id, TenantID: 1, Status: shared.StatusActive}, nil
		}}, &mockTenantRepo{}).(*tenantMemberService)
		svc.uow = newDirectUnitOfWork(&mockTenantRepo{}, repo)
		svc.ownerRoles = &testUserProvisioner{
			grantFn: func(_ context.Context, userID, _ int64, role string) error {
				assert.Equal(t, shared.RoleSuperAdmin, role)
				out.granted = append(out.granted, userID)
				return nil
			},
			revokeFn: func(_ context.Context, userID, _ int64, role string) error {
				assert.Equal(t, shared.RoleSuperAdmin, role)
				out.revoked = append(out.revoked, userID)
				return nil
			},
		}
		svc.accessInvalidator = &out.recordingAccessInvalidator
		return svc, out
	}

	t.Run("adding an admin grants it, adding a member does not", func(t *testing.T) {
		svc, out := build(t, "")
		_, err := svc.CreateByUserUUID(context.Background(), 1, uuid.New(), shared.TenantRoleMember, owner)
		require.NoError(t, err)
		assert.Empty(t, out.granted)
		_, err = svc.CreateByUserUUID(context.Background(), 1, uuid.New(), shared.TenantRoleAdmin, owner)
		require.NoError(t, err)
		assert.Equal(t, []int64{8}, out.granted)
		assert.Equal(t, []int64{8}, out.users)
	})

	t.Run("an accepted admin invitation grants it", func(t *testing.T) {
		svc, out := build(t, "")
		require.NoError(t, svc.JoinByInvite(context.Background(), 1, 8, shared.TenantRoleAdmin))
		assert.Equal(t, []int64{8}, out.granted)
	})

	t.Run("a role change grants and revokes it", func(t *testing.T) {
		svc, out := build(t, shared.TenantRoleMember)
		_, err := svc.UpdateRole(context.Background(), 1, uuid.New(), shared.TenantRoleAdmin, "", owner)
		require.NoError(t, err)
		assert.Equal(t, []int64{8}, out.granted)
		assert.Equal(t, []int64{8}, out.users)

		svc, out = build(t, shared.TenantRoleAdmin)
		_, err = svc.UpdateRole(context.Background(), 1, uuid.New(), shared.TenantRoleMember, "", owner)
		require.NoError(t, err)
		assert.Equal(t, []int64{8}, out.revoked)
		assert.Equal(t, []int64{8}, out.users)
	})

	t.Run("removing an admin takes it, so a reactivated account does not administer", func(t *testing.T) {
		svc, out := build(t, shared.TenantRoleAdmin)
		require.NoError(t, svc.DeleteByUUID(context.Background(), 1, uuid.New(), owner))
		assert.Equal(t, []int64{8}, out.revoked)
	})

	t.Run("neither an admin nor a limited operator of the root tenant makes admins", func(t *testing.T) {
		for name, c := range map[string]struct {
			ctx   context.Context
			actor int64
		}{
			"an admin":                          {context.Background(), admin},
			"a member inside the root tenant":   {insideRoot, member},
			"a stranger inside the root tenant": {insideRoot, 99},
		} {
			svc, out := build(t, shared.TenantRoleMember)
			_, err := svc.CreateByUserUUID(c.ctx, 1, uuid.New(), shared.TenantRoleAdmin, c.actor)
			require.ErrorContains(t, err, "only the tenant owner", name)
			_, err = svc.InviteMember(c.ctx, 1, "x@acme.test", shared.TenantRoleAdmin, c.actor)
			require.ErrorContains(t, err, "only the tenant owner", name)
			_, err = svc.UpdateRole(c.ctx, 1, uuid.New(), shared.TenantRoleAdmin, "", c.actor)
			require.ErrorContains(t, err, "only the tenant owner", name)
			assert.Empty(t, out.granted, name)
		}
	})

	t.Run("root IT makes one in another tenant", func(t *testing.T) {
		svc, out := build(t, "")
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, uuid.New(), shared.TenantRoleAdmin, 99)
		require.NoError(t, err)
		assert.Equal(t, []int64{8}, out.granted)
	})

	t.Run("a failed grant or revocation fails the change", func(t *testing.T) {
		svc, _ := build(t, shared.TenantRoleMember)
		down := func(context.Context, int64, int64, string) error { return errors.New("db down") }
		svc.(*tenantMemberService).ownerRoles = &testUserProvisioner{grantFn: down, revokeFn: down}
		_, err := svc.UpdateRole(context.Background(), 1, uuid.New(), shared.TenantRoleAdmin, "", owner)
		require.Error(t, err)
		svc, _ = build(t, shared.TenantRoleAdmin)
		svc.(*tenantMemberService).ownerRoles = &testUserProvisioner{grantFn: down, revokeFn: down}
		_, err = svc.UpdateRole(context.Background(), 1, uuid.New(), shared.TenantRoleMember, "", owner)
		require.Error(t, err)
		require.Error(t, svc.DeleteByUUID(context.Background(), 1, uuid.New(), owner))
	})
}
