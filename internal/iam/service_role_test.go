package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newRole returns a minimal Role fixture.
func newRole(id int64, name string, tenantID int64) *Role {
	return &Role{
		RoleID:   id,
		RoleUUID: uuid.New(),
		Name:     name,
		TenantID: tenantID,
		Status:   shared.StatusActive,
		Tenant:   &Tenant{TenantID: tenantID},
	}
}

func newRoleService(roleRepo *mockRoleRepo, permRepo *mockPermissionRepo, rpRepo *mockRolePermissionRepo, actors *mockActorReader, tenants *mockTenantIDs) RoleService {
	return mustNewRoleService(RoleServiceDeps{RoleRepo: roleRepo, PermissionRepo: permRepo, RolePermissionRepo: rpRepo, Actors: actors, Tenants: tenants})
}

// actor helper: user with default-tenant identity → can access any tenant.
func roleActorUser(tenantID int64) *shared.ActorRef {
	return &shared.ActorRef{UserID: 1, TenantIDs: []int64{tenantID}}
}

// actor helper: user that has NO identities → will fail ValidateTenantAccess.
func roleActorNoIdentities() *shared.ActorRef {
	return &shared.ActorRef{UserID: 1, TenantIDs: []int64{}}
}

// ---------------------------------------------------------------------------
// RoleService.Get (paginated)
// ---------------------------------------------------------------------------

func TestRoleService_Get(t *testing.T) {
	t.Run("success – empty result", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		result, err := svc.Get(context.Background(), RoleServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result.Data)
	})

	t.Run("repo error → propagated", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return nil, errors.New("db error")
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.Get(context.Background(), RoleServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("success – with roles", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findPaginatedFn: func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
				return &PaginationResult[Role]{
					Data:       []Role{{RoleUUID: uuid.New(), Name: "admin"}},
					Total:      1,
					Page:       1,
					Limit:      10,
					TotalPages: 1,
				}, nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		result, err := svc.Get(context.Background(), RoleServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.Equal(t, "admin", result.Data[0].Name)
	})
}

// ---------------------------------------------------------------------------
// RoleService.GetByUUID
// ---------------------------------------------------------------------------

func TestRoleService_GetByUUID(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()

	t.Run("found, correct tenant → success", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		result, err := svc.GetByUUID(context.Background(), roleUUID, tenantID)
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("not found → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetByUUID(context.Background(), roleUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", 99), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetByUUID(context.Background(), roleUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("repo error → propagated", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return nil, errors.New("db error")
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetByUUID(context.Background(), roleUUID, tenantID)
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// RoleService.GetRolePermissions
// ---------------------------------------------------------------------------

func TestRoleService_GetRolePermissions(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()

	t.Run("role not found → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("authevent.FindByUUID error → propagated", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return nil, errors.New("db error")
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.Error(t, err)
	})

	t.Run("wrong tenant → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", 99), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("GetPermissionsByRoleUUID error → propagated", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
			getPermsByRoleUUIDFn: func(_ RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error) {
				return nil, errors.New("repo error")
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "repo error")
	})

	t.Run("success – with permissions", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
			getPermsByRoleUUIDFn: func(_ RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error) {
				return &PaginationResult[Permission]{
					Data:       []Permission{{PermissionUUID: uuid.New(), Name: "read"}},
					Total:      1,
					Page:       1,
					Limit:      10,
					TotalPages: 1,
				}, nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		result, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.Equal(t, "read", result.Data[0].Name)
	})

	t.Run("success – empty permissions", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		result, err := svc.GetRolePermissions(context.Background(), RoleServiceGetPermissionsFilter{RoleUUID: roleUUID, TenantID: tenantID})
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result.Data)
	})
}

// ---------------------------------------------------------------------------
// RoleService.Create – transactional
// ---------------------------------------------------------------------------

func TestRoleService_Create(t *testing.T) {
	tenantID := int64(1)
	tenantUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("invalid tenant UUID → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{DB: db, RoleRepo: &mockRoleRepo{}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{}, Actors: &mockActorReader{}, Tenants: &mockTenantIDs{}})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, "not-a-uuid", shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid tenant UUID")
	})

	t.Run("tenant not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB:                 db,
			RoleRepo:           &mockRoleRepo{},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) { return 0, nil },
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("tenant authevent.FindByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB:                 db,
			RoleRepo:           &mockRoleRepo{},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return 0, errors.New("db error")
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("actor user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB:                 db,
			RoleRepo:           &mockRoleRepo{},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB:                 db,
			RoleRepo:           &mockRoleRepo{},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorNoIdentities(), nil
				},
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("FindByNameAndTenantID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("role already exists → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		rec, audit := testAudit(t)
		svc := mustNewRoleService(RoleServiceDeps{Audit: rec,
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
					return &Role{RoleID: 1, Name: "admin"}, nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role already exist")
		assert.Empty(t, audit.entries, "a refused or failed write records no row")
	})

	t.Run("CreateOrUpdate error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				createOrUpdateFn: func(_ *Role) (*Role, error) {
					return nil, errors.New("create error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		_, err := svc.Create(context.Background(), "admin", "desc", false, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create error")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		rec, audit := testAudit(t)
		svc := mustNewRoleService(RoleServiceDeps{Audit: rec,
			DB:                 db,
			RoleRepo:           &mockRoleRepo{},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{
				idByUUIDFn: func(uuid.UUID) (int64, error) {
					return tenantID, nil
				},
			},
		})
		result, err := svc.Create(context.Background(), "admin", "desc", true, false, shared.StatusActive, tenantUUID.String(), shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "admin", result.Name)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "role.create", audit.entries[0].Action)
		assert.Equal(t, "role", audit.entries[0].ResourceType)
		assert.Equal(t, result.RoleUUID.String(), audit.entries[0].ResourceID)
		assert.Equal(t, "success", audit.entries[0].Outcome)
		assert.JSONEq(t, `{"after":{"name":"admin","description":"desc","status":"active","is_default":true,"is_system":false}}`, audit.entries[0].Changes) // PLT-043: one flat snake_case snapshot
		assert.Equal(t, tenantID, audit.entries[0].TenantID, "the tenant resolved from the UUID")
	})
}

// ---------------------------------------------------------------------------
// RoleService.Update – transactional
// ---------------------------------------------------------------------------

func TestRoleService_Update(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("role not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("authevent.FindByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", 99), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorNoIdentities(), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("system role → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		r := newRole(1, "system", tenantID)
		r.IsSystem = true
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "new", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system role")
	})

	t.Run("duplicate name check error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
				findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "newname", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
	})

	t.Run("duplicate name found → role already exists", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		otherUUID := uuid.New()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
				findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
					return &Role{RoleUUID: otherUUID, Name: "newname"}, nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "newname", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role already exists")
	})

	t.Run("same name (no change) → no dup check, commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.Update(context.Background(), roleUUID, tenantID, "admin", "new desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "admin", result.Name)
	})

	// DAT-013: the edit writes only its own columns, never the whole row it read.
	t.Run("writes only the edited columns", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		var gotID, gotData any
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(7, "admin", tenantID), nil
				},
				createOrUpdateFn: func(*Role) (*Role, error) {
					t.Fatal("a role edit must not save the whole row")
					return nil, nil
				},
				updateByIDFn: func(id, data any) (*Role, error) { gotID, gotData = id, data; return nil, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "admin", "d", false, false, shared.StatusInactive, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.Equal(t, int64(7), gotID)
		assert.Equal(t, map[string]any{"name": "admin", "description": "d", "status": shared.StatusInactive}, gotData)
	})

	t.Run("name changed, no dup → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.Update(context.Background(), roleUUID, tenantID, "editor", "new desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "editor", result.Name)
	})

	t.Run("update error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
				updateByIDFn: func(_, _ any) (*Role, error) {
					return nil, errors.New("save error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.Update(context.Background(), roleUUID, tenantID, "admin", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save error")
	})

	t.Run("dup name same UUID → allowed, commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		r := newRole(1, "admin", tenantID)
		r.RoleUUID = roleUUID // ensure role UUID matches the parameter
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
				findByNameAndTenantIDFn: func(_ string, _ int64) (*Role, error) {
					return &Role{RoleUUID: roleUUID, Name: "newname"}, nil // same UUID as current
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.Update(context.Background(), roleUUID, tenantID, "newname", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.Equal(t, "newname", result.Name)
	})
}

// ---------------------------------------------------------------------------
// RoleService.SetStatusByUUID – transactional
// ---------------------------------------------------------------------------

func TestRoleService_SetStatusByUUID(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("role not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("authevent.FindByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", 99), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorNoIdentities(), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("system role → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		r := newRole(1, "system", tenantID)
		r.IsSystem = true
		rec, audit := testAudit(t)
		svc := mustNewRoleService(RoleServiceDeps{Audit: rec,
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system role")
		assert.Empty(t, audit.entries, "a refused or failed write records no row")
	})

	t.Run("update error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
				updateByIDFn: func(_, _ any) (*Role, error) {
					return nil, errors.New("save error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save error")
	})

	t.Run("success → status updated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		rec, audit := testAudit(t)
		svc := mustNewRoleService(RoleServiceDeps{Audit: rec,
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, shared.StatusInactive, result.Status)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "role.set_status", audit.entries[0].Action)
		assert.Equal(t, "role", audit.entries[0].ResourceType)
		assert.Equal(t, roleUUID.String(), audit.entries[0].ResourceID)
		assert.Equal(t, "success", audit.entries[0].Outcome)
		// PLT-043: a status change says what it replaced.
		assert.JSONEq(t, `{"before":{"status":"active"},"after":{"status":"inactive"}}`, audit.entries[0].Changes)
	})
}

// PLT-043: an update row holds the value before and after, in the same flat
// snake_case shape every role row uses.
func TestRoleService_Update_AuditHoldsBeforeAndAfter(t *testing.T) {
	tenantID := int64(1)
	roleUUID, actorUUID := uuid.New(), uuid.New()
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	rec, audit := testAudit(t)
	existing := newRole(1, "ops", tenantID)
	existing.Description = "before"
	svc := mustNewRoleService(RoleServiceDeps{Audit: rec,
		DB: db,
		RoleRepo: &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return existing, nil },
		},
		PermissionRepo:     &mockPermissionRepo{},
		RolePermissionRepo: &mockRolePermissionRepo{},
		Actors: &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return roleActorUser(tenantID), nil },
		},
		Tenants: &mockTenantIDs{},
	})
	_, err := svc.Update(context.Background(), roleUUID, tenantID, "ops", "after", false, false, shared.StatusActive, shared.UserActor(actorUUID))
	require.NoError(t, err)
	require.Len(t, audit.entries, 1)
	assert.Equal(t, "role.update", audit.entries[0].Action)
	assert.JSONEq(t, `{
		"before":{"name":"ops","description":"before","status":"active","is_default":false,"is_system":false},
		"after":{"name":"ops","description":"after","status":"active","is_default":false,"is_system":false}
	}`, audit.entries[0].Changes)
}

// ---------------------------------------------------------------------------
// RoleService.DeleteByUUID
// ---------------------------------------------------------------------------

func TestRoleService_DeleteByUUID(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("role not found → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("authevent.FindByUUID error → propagated", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return nil, errors.New("db error")
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", 99), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
		}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → error", func(t *testing.T) {
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return newRole(1, "admin", tenantID), nil
			},
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
				return roleActorNoIdentities(), nil
			},
		}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("system role → cannot delete", func(t *testing.T) {
		r := newRole(1, "system", tenantID)
		r.IsSystem = true
		svc := newRoleService(&mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockActorReader{
			findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
				return roleActorUser(tenantID), nil
			},
		}, &mockTenantIDs{})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system role")
	})

	t.Run("DeleteByUUID repo error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
				deleteByUUIDFn: func(_ any) error { return errors.New("delete failed") },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, result)
	})
}

func TestRoleService_InvalidatorErrors(t *testing.T) {
	roleUUID := uuid.New()
	permissionUUID := uuid.New()
	actorUUID := uuid.New()

	newSvc := func(db *gorm.DB, roleRepo *mockRoleRepo, permRepo *mockPermissionRepo, rpRepo *mockRolePermissionRepo) RoleService {
		return mustNewRoleService(RoleServiceDeps{
			DB:                 db,
			RoleRepo:           roleRepo,
			PermissionRepo:     permRepo,
			RolePermissionRepo: rpRepo,
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants:          &mockTenantIDs{},
			AuthzInvalidator: failingAuthorizationTokenInvalidator{},
		})
	}

	t.Run("update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		role := newRole(1, "admin", tenantID)
		svc := newSvc(db, &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{})

		result, err := svc.Update(context.Background(), roleUUID, tenantID, "admin", "desc", false, false, shared.StatusActive, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("set status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		role := newRole(1, "admin", tenantID)
		svc := newSvc(db, &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{})

		result, err := svc.SetStatusByUUID(context.Background(), roleUUID, tenantID, shared.StatusInactive, actorUUID)

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("delete", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		role := newRole(1, "admin", tenantID)
		svc := newSvc(db, &mockRoleRepo{
			findByUUIDFn:   func(_ any, _ ...string) (*Role, error) { return role, nil },
			deleteByUUIDFn: func(any) error { return nil },
		}, &mockPermissionRepo{}, &mockRolePermissionRepo{})

		result, err := svc.DeleteByUUID(context.Background(), roleUUID, tenantID, actorUUID)

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("add permissions", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		role := newRole(1, "admin", tenantID)
		permission := Permission{PermissionID: 2, PermissionUUID: permissionUUID, TenantID: tenantID}
		roleWithPermissions := *role
		roleWithPermissions.Permissions = []Permission{permission}
		svc := newSvc(db, &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				if len(role.Permissions) == 0 {
					role.Permissions = roleWithPermissions.Permissions
					return role, nil
				}
				return &roleWithPermissions, nil
			},
		}, &mockPermissionRepo{
			findByUUIDsFn: func([]string, ...string) ([]Permission, error) { return []Permission{permission}, nil },
		}, &mockRolePermissionRepo{})

		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("remove permissions", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		role := newRole(1, "admin", tenantID)
		permission := &Permission{PermissionID: 2, PermissionUUID: permissionUUID, TenantID: tenantID}
		roleWithPermissions := *role
		svc := newSvc(db, &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return &roleWithPermissions, nil },
		}, &mockPermissionRepo{
			findByUUIDFn: func(any, ...string) (*Permission, error) { return permission, nil },
		}, &mockRolePermissionRepo{
			findByRoleAndPermissionFn: func(int64, int64) (*RolePermission, error) {
				return &RolePermission{RoleID: role.RoleID, PermissionID: permission.PermissionID}, nil
			},
		})

		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permissionUUID, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRoleService_RolePermissionIdempotency(t *testing.T) {
	roleUUID := uuid.New()
	permissionUUID := uuid.New()
	actorUUID := uuid.New()
	role := newRole(1, "admin", tenantID)
	permission := Permission{PermissionID: 2, PermissionUUID: permissionUUID, TenantID: tenantID}

	t.Run("add skips existing association", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return role, nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func([]string, ...string) ([]Permission, error) {
					return []Permission{permission}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(int64, int64) (*RolePermission, error) {
					return &RolePermission{RoleID: role.RoleID, PermissionID: permission.PermissionID}, nil
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("remove missing association is idempotent", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return role, nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(any, ...string) (*Permission, error) {
					return &permission, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permissionUUID, shared.UserActor(actorUUID))

		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRoleService_RolePermissionResponseRefreshErrors(t *testing.T) {
	roleUUID := uuid.New()
	permissionUUID := uuid.New()
	actorUUID := uuid.New()
	role := newRole(1, "admin", tenantID)
	permission := Permission{PermissionID: 2, PermissionUUID: permissionUUID, TenantID: tenantID}
	callCount := 0

	t.Run("add permissions refresh error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		callCount = 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return role, nil
					}
					return nil, assert.AnError
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func([]string, ...string) ([]Permission, error) {
					return []Permission{permission}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("remove permissions refresh error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		callCount = 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return role, nil
					}
					return nil, assert.AnError
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(any, ...string) (*Permission, error) {
					return &permission, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(int64, int64) (*RolePermission, error) {
					return &RolePermission{RoleID: role.RoleID, PermissionID: permission.PermissionID}, nil
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permissionUUID, shared.UserActor(actorUUID))

		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRoleService_RolePermissionTenantMismatch(t *testing.T) {
	roleUUID := uuid.New()
	permissionUUID := uuid.New()
	actorUUID := uuid.New()
	role := newRole(1, "admin", tenantID)
	otherTenantPermission := Permission{PermissionID: 2, PermissionUUID: permissionUUID, TenantID: tenantID + 1}

	t.Run("add rejects cross tenant permission", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil },
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func([]string, ...string) ([]Permission, error) {
					return nil, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "permissions not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("remove rejects cross tenant permission", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil },
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(any, ...string) (*Permission, error) {
					return &otherTenantPermission, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})

		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permissionUUID, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestValidateTenantAccess(t *testing.T) {
	target := &Tenant{TenantID: tenantID}

	tests := []struct {
		name    string
		actor   *shared.ActorRef
		target  *Tenant
		wantErr string
	}{
		{name: "nil actor", actor: nil, target: target, wantErr: "actor user not found"},
		{name: "nil target", actor: roleActorUser(tenantID), target: nil, wantErr: "tenant not found"},
		{name: "no identities", actor: &shared.ActorRef{UserID: 1}, target: target, wantErr: "no identities"},
		{name: "same tenant", actor: roleActorUser(tenantID), target: target},
		{
			// Lockdown: a system-tenant identity does NOT grant cross-tenant
			// access here. The system override is confined to the tenant package.
			name:    "system tenant identity denied cross-tenant",
			actor:   &shared.ActorRef{UserID: 1, TenantIDs: []int64{99}},
			target:  target,
			wantErr: "tenant access denied",
		},
		{
			name:    "denied",
			actor:   &shared.ActorRef{UserID: 1, TenantIDs: []int64{99}},
			target:  target,
			wantErr: "tenant access denied",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTenantAccess(tc.actor, tc.target)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// ---------------------------------------------------------------------------
// RoleService.AddRolePermissions – transactional
// ---------------------------------------------------------------------------

func TestRoleService_AddRolePermissions(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()
	actorUUID := uuid.New()
	permUUID1 := uuid.New()
	permUUID2 := uuid.New()

	t.Run("role not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", 99), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorNoIdentities(), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("system role → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		r := newRole(1, "system", tenantID)
		r.IsSystem = true
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system role")
	})

	t.Run("FindByUUIDs error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return nil, errors.New("perm error")
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "perm error")
	})

	t.Run("permissions count mismatch → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 1, TenantID: tenantID}}, nil // only 1 found but requested 2
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1, permUUID2}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "one or more permissions not found")
	})

	t.Run("FindByRoleAndPermission error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 10, TenantID: tenantID}}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return nil, errors.New("check error")
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "check error")
	})

	t.Run("Create RolePermission error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 10, TenantID: tenantID}}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				createFn: func(_ *RolePermission) (*RolePermission, error) {
					return nil, errors.New("create rp error")
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create rp error")
	})

	t.Run("existing association skipped → success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					// Second call: fetch with Permissions
					r := newRole(1, "admin", tenantID)
					r.Permissions = []Permission{{PermissionID: 10, Name: "read", TenantID: tenantID}}
					return r, nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 10, TenantID: tenantID}}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return &RolePermission{RolePermissionID: 1}, nil // already exists
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("fetch with permissions error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					return nil, errors.New("fetch error")
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 10, TenantID: tenantID}}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return &RolePermission{RolePermissionID: 1}, nil
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch error")
	})

	t.Run("success → new association created", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					r := newRole(1, "admin", tenantID)
					r.Permissions = []Permission{{PermissionID: 10, Name: "read", TenantID: tenantID}}
					return r, nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func(_ []string, _ ...string) ([]Permission, error) {
					return []Permission{{PermissionID: 10, TenantID: tenantID}}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.NotNil(t, result)
		require.NotNil(t, result.Permissions)
		assert.Len(t, *result.Permissions, 1)
	})

	t.Run("authevent.FindByUUID role error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.AddRolePermissions(context.Background(), roleUUID, tenantID, []uuid.UUID{permUUID1}, shared.UserActor(actorUUID))
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// RoleService.RemoveRolePermissions – transactional
// ---------------------------------------------------------------------------

func TestRoleService_RemoveRolePermissions(t *testing.T) {
	tenantID := int64(1)
	roleUUID := uuid.New()
	actorUUID := uuid.New()
	permUUID := uuid.New()

	t.Run("role not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("wrong tenant → access denied", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", 99), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("actor user not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return nil, nil },
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user not found")
	})

	t.Run("tenant access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorNoIdentities(), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no identities")
	})

	t.Run("system role → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		r := newRole(1, "system", tenantID)
		r.IsSystem = true
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return r, nil },
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system role")
	})

	t.Run("authevent.FindByUUID permission error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return nil, errors.New("perm error")
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "perm error")
	})

	t.Run("permission not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) { return nil, nil },
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission not found")
	})

	t.Run("FindByRoleAndPermission error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return nil, errors.New("rp error")
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rp error")
	})

	t.Run("association not found → idempotent success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("association not found → authevent.FindByUUID fetch error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					return nil, errors.New("fetch error")
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch error")
	})

	t.Run("RemoveByRoleAndPermission error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return &RolePermission{RolePermissionID: 1}, nil
				},
				removeByRoleAndPermissionFn: func(_, _ int64) error {
					return errors.New("remove error")
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "remove error")
	})

	t.Run("fetch after remove error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					return nil, errors.New("fetch error")
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return &RolePermission{RolePermissionID: 1}, nil
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch error")
	})

	t.Run("success → association removed", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		callCount := 0
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, p ...string) (*Role, error) {
					callCount++
					if callCount == 1 {
						return newRole(1, "admin", tenantID), nil
					}
					return newRole(1, "admin", tenantID), nil
				},
			},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Permission, error) {
					return &Permission{PermissionID: 10, TenantID: tenantID}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{
				findByRoleAndPermissionFn: func(_, _ int64) (*RolePermission, error) {
					return &RolePermission{RolePermissionID: 1}, nil
				},
			},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) {
					return roleActorUser(tenantID), nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
		result, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("authevent.FindByUUID role error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewRoleService(RoleServiceDeps{
			DB: db,
			RoleRepo: &mockRoleRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
					return nil, errors.New("db error")
				},
			},
			PermissionRepo:     &mockPermissionRepo{},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors:             &mockActorReader{},
			Tenants:            &mockTenantIDs{},
		})
		_, err := svc.RemoveRolePermissions(context.Background(), roleUUID, tenantID, permUUID, shared.UserActor(actorUUID))
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// toRoleServiceDataResult
// ---------------------------------------------------------------------------

func TestToRoleServiceDataResult(t *testing.T) {
	t.Run("nil → nil", func(t *testing.T) {
		assert.Nil(t, toRoleServiceDataResult(nil))
	})

	t.Run("role without permissions", func(t *testing.T) {
		r := &Role{RoleUUID: uuid.New(), Name: "admin", Status: shared.StatusActive}
		result := toRoleServiceDataResult(r)
		require.NotNil(t, result)
		assert.Equal(t, "admin", result.Name)
		assert.Nil(t, result.Permissions)
	})

	t.Run("role with permissions", func(t *testing.T) {
		perms := []Permission{
			{PermissionUUID: uuid.New(), Name: "read"},
			{PermissionUUID: uuid.New(), Name: "write"},
		}
		r := &Role{RoleUUID: uuid.New(), Name: "admin", Permissions: perms}
		result := toRoleServiceDataResult(r)
		require.NotNil(t, result)
		require.NotNil(t, result.Permissions)
		assert.Len(t, *result.Permissions, 2)
	})
}

// ---------------------------------------------------------------------------
// RoleService.AddRolePermissions – privilege-escalation containment
// ---------------------------------------------------------------------------

// "May I edit roles?" must not silently mean "may I hold any permission?".
// PermissionMiddleware matches on the permission NAME reachable through the
// caller's roles, so attaching tenant:delete to a role the caller holds is a
// direct path to super-admin. The actor may only grant what they already hold.
func TestRoleService_AddRolePermissions_PrivilegeEscalation(t *testing.T) {
	const tenantID int64 = 1
	actorUUID := uuid.New()
	permissionUUID := uuid.New()

	// A management-plane permission the delegated admin does NOT hold.
	elevated := Permission{
		PermissionID:   2,
		PermissionUUID: permissionUUID,
		TenantID:       tenantID,
		Name:           "tenant:delete",
	}

	build := func(db *gorm.DB, held []shared.PermissionRef) RoleService {
		role := newRole(1, "support", tenantID)
		return mustNewRoleService(RoleServiceDeps{
			DB:       db,
			RoleRepo: &mockRoleRepo{findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil }},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func([]string, ...string) ([]Permission, error) {
					return []Permission{elevated}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return roleActorUser(tenantID), nil },
				effectivePermissionsFn: func(int64, int64) ([]shared.PermissionRef, error) {
					return held, nil
				},
			},
			Tenants: &mockTenantIDs{},
		})
	}

	t.Run("refuses a permission the actor does not hold", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := build(db, []shared.PermissionRef{{ID: 1, Name: "role:permission:create"}})
		result, err := svc.AddRolePermissions(context.Background(), uuid.New(), tenantID,
			[]uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "tenant:delete")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("fails closed when the actor's permissions cannot be read", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		role := newRole(1, "support", tenantID)
		svc := mustNewRoleService(RoleServiceDeps{
			DB:       db,
			RoleRepo: &mockRoleRepo{findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return role, nil }},
			PermissionRepo: &mockPermissionRepo{
				findByUUIDsFn: func([]string, ...string) ([]Permission, error) {
					return []Permission{elevated}, nil
				},
			},
			RolePermissionRepo: &mockRolePermissionRepo{},
			Actors: &mockActorReader{
				findActorFn: func(uuid.UUID) (*shared.ActorRef, error) { return roleActorUser(tenantID), nil },
				effectivePermissionNamesFn: func(int64, int64) ([]string, error) {
					return nil, errors.New("db down")
				},
			},
			Tenants: &mockTenantIDs{},
		})

		_, err := svc.AddRolePermissions(context.Background(), uuid.New(), tenantID,
			[]uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.Error(t, err)
		// Must NOT be read as "the actor holds everything".
		assert.NotContains(t, err.Error(), "invalidate")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("allows a permission the actor holds", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		svc := build(db, []shared.PermissionRef{{ID: 1, Name: "role:permission:create"}, {ID: 2, Name: "tenant:delete"}})
		_, err := svc.AddRolePermissions(context.Background(), uuid.New(), tenantID,
			[]uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// IAM-003: names are unique only per API, so another API's same-named
	// permission does not satisfy this one.
	t.Run("refuses when only another API's same-named permission is held", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := build(db, []shared.PermissionRef{{ID: 1, Name: "role:permission:create"}, {ID: 99, Name: "tenant:delete"}})
		_, err := svc.AddRolePermissions(context.Background(), uuid.New(), tenantID,
			[]uuid.UUID{permissionUUID}, shared.UserActor(actorUUID))

		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant:delete")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRoleService_CountByStatus_AsksTheRepository(t *testing.T) {
	repo := &mockRoleRepo{countByStatusFn: func(tenantID int64, status string) (int64, error) {
		assert.Equal(t, int64(9), tenantID)
		assert.Equal(t, "active", status)
		return 4, nil
	}}
	n, err := (&roleService{roleRepo: repo}).CountByStatus(context.Background(), 9, "active")
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
}
