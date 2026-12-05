package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPermission returns a minimal Permission fixture.
func newPermission(id int64, name string, tenantID int64) *Permission {
	return &Permission{
		PermissionID:   id,
		PermissionUUID: uuid.New(),
		Name:           name,
		TenantID:       tenantID,
		Status:         shared.StatusActive,
	}
}

func newPermissionService(permRepo *mockPermissionRepo, apiRepo *mockAPIRepo, roleRepo *mockRoleRepo, clientRepo *mockClientRepo) PermissionService {
	return mustNewPermissionService(PermissionServiceDeps{PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: roleRepo, ClientRepo: clientRepo})
}

// ---------------------------------------------------------------------------
// PermissionService.GetByUUID
// ---------------------------------------------------------------------------

func TestPermissionService_GetByUUID(t *testing.T) {
	tenantID := int64(1)
	permUUID := uuid.New()

	cases := []struct {
		name        string
		setupRepo   func(r *mockPermissionRepo)
		expectError bool
		errContains string
	}{
		{
			name: "found → success",
			setupRepo: func(r *mockPermissionRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*Permission, error) {
					return newPermission(1, "read:users", tenantID), nil
				}
			},
		},
		{
			name: "not found → error",
			setupRepo: func(r *mockPermissionRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*Permission, error) {
					return nil, nil
				}
			},
			expectError: true,
			errContains: "permission not found",
		},
		{
			name: "repo error → propagated",
			setupRepo: func(r *mockPermissionRepo) {
				r.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*Permission, error) {
					return nil, errors.New("db error")
				}
			},
			expectError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			permRepo := &mockPermissionRepo{}
			tc.setupRepo(permRepo)
			svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
			result, err := svc.GetByUUID(context.Background(), permUUID, tenantID)
			if tc.expectError {
				require.Error(t, err)
				if tc.errContains != "" {
					assert.Contains(t, err.Error(), tc.errContains)
				}
			} else {
				require.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// PermissionService.Get – filters
// ---------------------------------------------------------------------------

func TestPermissionService_Get(t *testing.T) {
	t.Run("client uuid filter → error", func(t *testing.T) {
		clientUUID := "some-client-uuid"
		svc := newPermissionService(&mockPermissionRepo{}, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.Get(context.Background(), PermissionServiceGetFilter{ClientUUID: &clientUUID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no longer supported")
	})

	t.Run("api uuid not found → error", func(t *testing.T) {
		apiUUID := uuid.New().String()
		apiRepo := &mockAPIRepo{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) { return nil, nil },
		}
		svc := newPermissionService(&mockPermissionRepo{}, apiRepo, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.Get(context.Background(), PermissionServiceGetFilter{APIUUID: &apiUUID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "api not found")
	})

	t.Run("api uuid found → apiID set", func(t *testing.T) {
		apiUUID := uuid.New().String()
		apiRepo := &mockAPIRepo{
			findByUUIDFn: func(_ any, _ ...string) (*API, error) {
				return &API{APIID: 42}, nil
			},
		}
		svc := newPermissionService(&mockPermissionRepo{}, apiRepo, &mockRoleRepo{}, &mockClientRepo{})
		result, err := svc.Get(context.Background(), PermissionServiceGetFilter{APIUUID: &apiUUID, TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("role uuid not found → error", func(t *testing.T) {
		roleUUID := uuid.New().String()
		roleRepo := &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) { return nil, nil },
		}
		svc := newPermissionService(&mockPermissionRepo{}, &mockAPIRepo{}, roleRepo, &mockClientRepo{})
		_, err := svc.Get(context.Background(), PermissionServiceGetFilter{RoleUUID: &roleUUID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("role uuid found → roleID set", func(t *testing.T) {
		roleUUID := uuid.New().String()
		roleRepo := &mockRoleRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Role, error) {
				return &Role{RoleID: 7}, nil
			},
		}
		svc := newPermissionService(&mockPermissionRepo{}, &mockAPIRepo{}, roleRepo, &mockClientRepo{})
		result, err := svc.Get(context.Background(), PermissionServiceGetFilter{RoleUUID: &roleUUID, TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("paginated repo error → propagated", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findPaginatedFn: func(_ PermissionRepositoryGetFilter) (*PaginationResult[Permission], error) {
				return nil, errors.New("db error")
			},
		}
		svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.Get(context.Background(), PermissionServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("success with data and API preloaded", func(t *testing.T) {
		perm := newPermission(1, "read:users", 1)
		perm.API = &API{APIUUID: uuid.New(), Name: "Users API"}
		permRepo := &mockPermissionRepo{
			findPaginatedFn: func(_ PermissionRepositoryGetFilter) (*PaginationResult[Permission], error) {
				return &PaginationResult[Permission]{
					Data: []Permission{*perm}, Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}
		svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		result, err := svc.Get(context.Background(), PermissionServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, int64(1), result.Total)
		assert.NotNil(t, result.Data[0].API)
	})

	t.Run("success – empty result", func(t *testing.T) {
		svc := newPermissionService(&mockPermissionRepo{}, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		result, err := svc.Get(context.Background(), PermissionServiceGetFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Empty(t, result.Data)
	})
}

// ---------------------------------------------------------------------------
// PermissionService.SetStatus – transactional
// ---------------------------------------------------------------------------

func TestPermissionService_SetStatus(t *testing.T) {
	tenantID := int64(1)
	permUUID := uuid.New()

	t.Run("not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.SetStatus(context.Background(), permUUID, tenantID, shared.StatusInactive)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.Contains(t, err.Error(), "permission not found")
	})

	t.Run("find error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, errors.New("db err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.SetStatus(context.Background(), permUUID, tenantID, shared.StatusInactive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("createOrUpdate error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		perm := newPermission(1, "read:users", tenantID)
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
			updateByIDFn: func(_, data any) (*Permission, error) {
				assert.Equal(t, map[string]any{"status": shared.StatusInactive}, data, "status only (DAT-013)")
				return nil, errors.New("save err")
			},
		}
		rec, audit := testAudit(t)
		svc := mustNewPermissionService(PermissionServiceDeps{Audit: rec, DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.SetStatus(context.Background(), permUUID, tenantID, shared.StatusInactive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
		assert.Empty(t, audit.entries, "a failed write records no row")
	})

	t.Run("success → status updated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		perm := newPermission(1, "read:users", tenantID)
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
		}
		rec, audit := testAudit(t)
		svc := mustNewPermissionService(PermissionServiceDeps{Audit: rec, DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.SetStatus(context.Background(), permUUID, tenantID, shared.StatusInactive)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, shared.StatusInactive, result.Status)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "permission.set_status", audit.entries[0].Action)
		assert.Equal(t, "permission", audit.entries[0].ResourceType)
		assert.Equal(t, permUUID.String(), audit.entries[0].ResourceID)
		assert.Equal(t, tenantID, audit.entries[0].TenantID)
		assert.JSONEq(t, `{"after":{"status":"inactive"}}`, audit.entries[0].Changes)
	})
}

// TestPermissionService_SetActiveStatusByUUID went with the method it covered:
// SetActiveStatusByUUID was zero-caller and TOGGLED the status instead of setting
// it, so a retry reversed itself. SetStatus, covered above, is the surviving path.

// ---------------------------------------------------------------------------
// PermissionService.DeleteByUUID – expanded
// ---------------------------------------------------------------------------

func TestPermissionService_DeleteByUUID(t *testing.T) {
	tenantID := int64(1)
	permUUID := uuid.New()

	t.Run("find error → propagated", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, errors.New("db err")
			},
		}
		svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.DeleteByUUID(context.Background(), permUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("not found → error", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, nil
			},
		}
		svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.DeleteByUUID(context.Background(), permUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission not found")
	})

	t.Run("system permission → cannot delete", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				p := newPermission(1, "read:users", tenantID)
				p.IsSystem = true
				return p, nil
			},
		}
		svc := newPermissionService(permRepo, &mockAPIRepo{}, &mockRoleRepo{}, &mockClientRepo{})
		_, err := svc.DeleteByUUID(context.Background(), permUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system permission")
	})

	t.Run("delete repo error → propagated", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return newPermission(1, "read:users", tenantID), nil
			},
			deleteByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) error {
				return errors.New("delete fail")
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.DeleteByUUID(context.Background(), permUUID, tenantID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete fail")
	})

	t.Run("success", func(t *testing.T) {
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return newPermission(1, "read:users", tenantID), nil
			},
		}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.DeleteByUUID(context.Background(), permUUID, tenantID)
		require.NoError(t, err)
		assert.NotNil(t, result)
	})
}

// ---------------------------------------------------------------------------
// PermissionService.Create – transactional
// ---------------------------------------------------------------------------

func TestPermissionService_Create(t *testing.T) {
	tenantID := int64(1)
	apiUUID := uuid.New()

	t.Run("service-bound duplicate lookup error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return &API{APIID: 42, ServiceID: 7}, nil
			},
		}
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return nil, errors.New("db err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("permission already exists inside service → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return &API{APIID: 42, ServiceID: 7}, nil
			},
		}
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return newPermission(1, "read:users", tenantID), nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("invalid api UUID → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		permRepo := &mockPermissionRepo{}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, "not-a-uuid")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid api uuid")
	})

	t.Run("api FindByUUIDAndTenantID error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return nil, errors.New("api db err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: &mockPermissionRepo{}, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "api db err")
	})

	t.Run("api not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return nil, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: &mockPermissionRepo{}, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "api not found")
	})

	t.Run("createOrUpdate error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return &API{APIID: 42, ServiceID: 7}, nil
			},
		}
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return nil, nil
			},
			createOrUpdateFn: func(_ *Permission) (*Permission, error) {
				return nil, errors.New("create err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create err")
	})

	t.Run("findByUUIDAndTenantID after create error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return &API{APIID: 42, ServiceID: 7}, nil
			},
		}
		callCount := 0
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return nil, nil
			},
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				callCount++
				// The second call (after create) fails
				return nil, errors.New("fetch err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		api := &API{APIID: 42, APIUUID: apiUUID, ServiceID: 7, Name: "Users API"}
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return api, nil
			},
		}
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(name string, gotTenantID int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, "read:users", name)
				assert.Equal(t, tenantID, gotTenantID)
				assert.Equal(t, int64(7), serviceID)
				return nil, nil
			},
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				p := newPermission(1, "read:users", tenantID)
				p.API = api
				return p, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.Create(context.Background(), tenantID, "read:users", "desc", shared.StatusActive, false, apiUUID.String())
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "read:users", result.Name)
		assert.NotNil(t, result.API)
	})

	t.Run("same permission name in another service is allowed", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		api := &API{APIID: 43, APIUUID: apiUUID, ServiceID: 8, Name: "Other Service Users API"}
		apiRepo := &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) {
				return api, nil
			},
		}
		permRepo := &mockPermissionRepo{
			findByNameAndServiceIDFn: func(name string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, "users:read:all", name)
				assert.Equal(t, int64(8), serviceID)
				return nil, nil
			},
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				p := newPermission(1, "users:read:all", tenantID)
				p.API = api
				return p, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: apiRepo, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.Create(context.Background(), tenantID, "users:read:all", "desc", shared.StatusActive, false, apiUUID.String())
		require.NoError(t, err)
		assert.Equal(t, "users:read:all", result.Name)
	})
}

// ---------------------------------------------------------------------------
// PermissionService.Update – transactional
// ---------------------------------------------------------------------------

func TestPermissionService_Update(t *testing.T) {
	tenantID := int64(1)
	permUUID := uuid.New()

	t.Run("find error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, errors.New("db err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Update(context.Background(), permUUID, tenantID, "new-name", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})

	t.Run("not found → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return nil, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Update(context.Background(), permUUID, tenantID, "new-name", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission not found")
	})

	t.Run("system permission → cannot update", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		perm := newPermission(1, "read:users", tenantID)
		perm.IsSystem = true
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Update(context.Background(), permUUID, tenantID, "new-name", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system permission")
	})

	t.Run("name changed findByName error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		perm := newPermission(1, "read:users", tenantID)
		perm.API = &API{APIID: 42, ServiceID: 7}
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return nil, errors.New("name lookup err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Update(context.Background(), permUUID, tenantID, "write:users", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "name lookup err")
	})

	t.Run("name changed duplicate name → error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		perm := newPermission(1, "read:users", tenantID)
		otherPerm := newPermission(2, "write:users", tenantID)
		perm.API = &API{APIID: 42, ServiceID: 7}
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return otherPerm, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		_, err := svc.Update(context.Background(), permUUID, tenantID, "write:users", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("createOrUpdate error → propagated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		perm := newPermission(1, "read:users", tenantID)
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
			createOrUpdateFn: func(_ *Permission) (*Permission, error) {
				return nil, errors.New("save err")
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		// Same name so no findByName path
		_, err := svc.Update(context.Background(), permUUID, tenantID, "read:users", "new desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
	})

	t.Run("success – same name", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		perm := newPermission(1, "read:users", tenantID)
		perm.API = &API{APIUUID: uuid.New(), Name: "Users API"}
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.Update(context.Background(), permUUID, tenantID, "read:users", "updated desc", shared.StatusActive)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "updated desc", result.Description)
	})

	t.Run("success – name changed no conflict", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		perm := newPermission(1, "read:users", tenantID)
		perm.API = &API{APIID: 42, ServiceID: 7}
		permRepo := &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
				return perm, nil
			},
			findByNameAndServiceIDFn: func(_ string, _ int64, serviceID int64) (*Permission, error) {
				assert.Equal(t, int64(7), serviceID)
				return nil, nil // no conflict
			},
		}
		svc := mustNewPermissionService(PermissionServiceDeps{DB: db, PermissionRepo: permRepo, APIRepo: &mockAPIRepo{}, RoleRepo: &mockRoleRepo{}, ClientRepo: &mockClientRepo{}})
		result, err := svc.Update(context.Background(), permUUID, tenantID, "write:users", "desc", shared.StatusActive)
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, "write:users", result.Name)
	})
}

func TestPermissionService_InvalidatorErrors(t *testing.T) {
	permUUID := uuid.New()

	for _, tc := range []struct {
		name string
		run  func(PermissionService) (*PermissionServiceDataResult, error)
	}{
		{
			name: "update",
			run: func(s PermissionService) (*PermissionServiceDataResult, error) {
				return s.Update(context.Background(), permUUID, tenantID, "read:users", "updated", shared.StatusActive)
			},
		},
		// "set active status" is gone with SetActiveStatusByUUID (zero-caller).
		{
			name: "set status",
			run: func(s PermissionService) (*PermissionServiceDataResult, error) {
				return s.SetStatus(context.Background(), permUUID, tenantID, shared.StatusInactive)
			},
		},
		{
			name: "delete",
			run: func(s PermissionService) (*PermissionServiceDataResult, error) {
				return s.DeleteByUUID(context.Background(), permUUID, tenantID)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			perm := newPermission(1, "read:users", tenantID)
			permRepo := &mockPermissionRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Permission, error) {
					return perm, nil
				},
				deleteByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) error {
					return nil
				},
			}
			// All of these (including delete) now wrap the mutation + event
			// emission in a transaction that commits before the invalidator runs.
			mock.ExpectBegin()
			mock.ExpectCommit()
			svc := mustNewPermissionService(PermissionServiceDeps{
				DB:               db,
				PermissionRepo:   permRepo,
				APIRepo:          &mockAPIRepo{},
				RoleRepo:         &mockRoleRepo{},
				ClientRepo:       &mockClientRepo{},
				AuthzInvalidator: failingAuthorizationTokenInvalidator{},
			})

			result, err := tc.run(svc)

			require.Error(t, err)
			assert.Nil(t, result)
			assert.Contains(t, err.Error(), "invalidate")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// ---------------------------------------------------------------------------
// toPermissionServiceDataResult – nil permission
// ---------------------------------------------------------------------------

func TestToPermissionServiceDataResult_Nil(t *testing.T) {
	result := toPermissionServiceDataResult(nil)
	assert.Nil(t, result)
}

// Update and DeleteByUUID both guarded system permissions; SetStatus was the one
// mutation that did not.
func TestPermissionService_SetStatus_RefusesSystemPermissions(t *testing.T) {
	permUUID := uuid.New()
	tid := int64(1)

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	svc := mustNewPermissionService(PermissionServiceDeps{
		DB: db,
		PermissionRepo: &mockPermissionRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Permission, error) {
				return &Permission{PermissionID: 1, PermissionUUID: permUUID, TenantID: tid, IsSystem: true}, nil
			},
		},
		APIRepo:    &mockAPIRepo{},
		RoleRepo:   &mockRoleRepo{},
		ClientRepo: &mockClientRepo{},
	})

	_, err := svc.SetStatus(context.Background(), permUUID, tid, "inactive")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system permission")
}

// A system API's permission set is the platform's own control surface.
func TestPermissionService_Create_RefusesSystemAPIs(t *testing.T) {
	apiUUID := uuid.New()
	tid := int64(1)

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	svc := mustNewPermissionService(PermissionServiceDeps{
		DB:             db,
		PermissionRepo: &mockPermissionRepo{},
		APIRepo: &mockAPIRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*API, error) {
				return &API{APIID: 1, APIUUID: apiUUID, TenantID: tid, IsSystem: true}, nil
			},
		},
		RoleRepo:   &mockRoleRepo{},
		ClientRepo: &mockClientRepo{},
	})

	_, err := svc.Create(context.Background(), tid, "custom:read", "", "active", false, apiUUID.String())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system API")
}
