package iam

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newServiceSvc(t *testing.T, serviceRepo *mockServiceRepo, apiRepo *mockAPIRepo, spRepo *mockServicePolicyRepo, policyRepo *mockPolicyRepo) ServiceService {
	db, _ := newMockGormDB(t)
	return NewServiceService(db, serviceRepo, apiRepo, spRepo, policyRepo)
}

// ---------------------------------------------------------------------------
// Get
// ---------------------------------------------------------------------------

func TestServiceService_Get(t *testing.T) {
	t.Run("FindPaginated error", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findPaginatedFn: func(_ ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Get(context.Background(), ServiceServiceGetFilter{Page: 1, Limit: 10})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("success without tenantID", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findPaginatedFn: func(_ ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
				return &PaginationResult[Service]{
					Data:  []Service{{ServiceUUID: uuid.New(), Name: "svc1"}},
					Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Get(context.Background(), ServiceServiceGetFilter{Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, int64(1), res.Total)
		assert.Equal(t, "svc1", res.Data[0].Name)
	})

	t.Run("success with tenantID", func(t *testing.T) {
		tid := int64(5)
		svc := newServiceSvc(t, &mockServiceRepo{
			findPaginatedFn: func(_ ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
				return &PaginationResult[Service]{
					Data:  []Service{{ServiceUUID: uuid.New(), Name: "svc2"}},
					Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Get(context.Background(), ServiceServiceGetFilter{TenantID: &tid, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, int64(1), res.Total)
	})

	t.Run("empty results", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Get(context.Background(), ServiceServiceGetFilter{Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Empty(t, res.Data)
	})
}

// ---------------------------------------------------------------------------
// GetByUUID
// ---------------------------------------------------------------------------

func TestServiceService_GetByUUID(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("service not found", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.GetByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("authevent.FindByUUID error", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.GetByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("access denied - not in tenant", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tid=1 → access denied
				return &Service{ServiceUUID: id}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.GetByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("FindByTenantAndService error", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tid=1 → access denied
				return &Service{ServiceUUID: id}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.GetByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, Name: "auth", TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.GetByUUID(context.Background(), id, tid)
		require.NoError(t, err)
		assert.Equal(t, "auth", res.Name)
	})
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestServiceService_Create(t *testing.T) {
	t.Run("FindByNameAndTenantID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Create(context.Background(), "auth", "Auth", "desc", "v1", false, "active", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("already exists → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return &Service{Name: "auth"}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Create(context.Background(), "auth", "Auth", "desc", "v1", false, "active", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("CreateOrUpdate service error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			createOrUpdateFn: func(_ *Service) (*Service, error) {
				return nil, errors.New("create failed")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Create(context.Background(), "payments", "Payments", "desc", "v1", false, "active", 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Create(context.Background(), "payments", "Payments", "desc", "v1", false, "active", 1)
		require.NoError(t, err)
		assert.Equal(t, "payments", res.Name)
	})
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestServiceService_Update(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("service not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("authevent.FindByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tid=1 → access denied
				return &Service{ServiceID: 1, ServiceUUID: id}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("system service cannot be updated → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, IsSystem: true, Name: "core", TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system service cannot be updated")
	})

	t.Run("name change → lookup error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "old", TenantID: tid}, nil
			},
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("name change → duplicate name different UUID → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		otherUUID := uuid.New()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "old", TenantID: tid}, nil
			},
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return &Service{ServiceUUID: otherUUID, Name: "new"}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("name change → same UUID → allowed", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "old", TenantID: tid}, nil
			},
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return &Service{ServiceUUID: id, Name: "new"}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.NoError(t, err)
		assert.Equal(t, "new", res.Name)
	})

	t.Run("name change → no conflict in this tenant → allowed", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "old", TenantID: tid}, nil
			},
			findByNameAndTenantIDFn: func(_ string, _ int64) (*Service, error) {
				return nil, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Update(context.Background(), id, tid, "new", "New", "d", "v1", false, "active")
		require.NoError(t, err)
		assert.Equal(t, "new", res.Name)
	})

	t.Run("CreateOrUpdate error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "svc", TenantID: tid}, nil
			},
			createOrUpdateFn: func(_ *Service) (*Service, error) {
				return nil, errors.New("save failed")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.Update(context.Background(), id, tid, "svc", "Svc", "d", "v2", false, "active")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save failed")
	})

	t.Run("success same name → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: id, Name: "svc", TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Update(context.Background(), id, tid, "svc", "Service", "updated desc", "v2", false, "active")
		require.NoError(t, err)
		assert.Equal(t, "Service", res.DisplayName)
		assert.Equal(t, "v2", res.Version)
	})
}

// ---------------------------------------------------------------------------
// SetStatusByUUID
// ---------------------------------------------------------------------------

func TestServiceService_SetStatusByUUID(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("service not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.SetStatusByUUID(context.Background(), id, tid, "inactive")
		require.Error(t, err)
	})

	t.Run("access denied → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tid=1 → access denied
				return &Service{ServiceID: 1, ServiceUUID: id}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.SetStatusByUUID(context.Background(), id, tid, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("system service blocked → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, IsSystem: true, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.SetStatusByUUID(context.Background(), id, tid, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system")
	})

	t.Run("CreateOrUpdate error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, Status: "active", TenantID: tid}, nil
			},
			updateByIDFn: func(_, data any) (*Service, error) {
				assert.Equal(t, map[string]any{"status": "inactive"}, data, "status only (DAT-013)")
				return nil, errors.New("save failed")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.SetStatusByUUID(context.Background(), id, tid, "inactive")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save failed")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, Status: "active", TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.SetStatusByUUID(context.Background(), id, tid, "inactive")
		require.NoError(t, err)
		assert.Equal(t, "inactive", res.Status)
	})
}

// ---------------------------------------------------------------------------
// DeleteByUUID
// ---------------------------------------------------------------------------

func TestServiceService_DeleteByUUID(t *testing.T) {
	id := uuid.New()
	tid := int64(1)

	t.Run("not found", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.DeleteByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("access denied", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				// TenantID=0 != tid=1 → access denied
				return &Service{ServiceID: 1, ServiceUUID: id}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.DeleteByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("system service blocked", func(t *testing.T) {
		svc := newServiceSvc(t, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, IsSystem: true, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.DeleteByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system")
	})

	t.Run("DeleteByUUID repo error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// Deleting a service cascades: it plucks its api_ids, then soft-deletes those
		// APIs and their permissions, because the soft delete never fires the FKs.
		mock.ExpectQuery(`SELECT "api_id" FROM "apis".*`).
			WillReturnRows(sqlmock.NewRows([]string{"api_id"}))
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, Name: "svc", TenantID: tid}, nil
			},
			deleteByUUIDFn: func(_ any) error { return errors.New("delete failed") },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		_, err := svc.DeleteByUUID(context.Background(), id, tid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		// Deleting a service cascades: it plucks its api_ids, then soft-deletes those
		// APIs and their permissions, because the soft delete never fires the FKs.
		mock.ExpectQuery(`SELECT "api_id" FROM "apis".*`).
			WillReturnRows(sqlmock.NewRows([]string{"api_id"}))
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceUUID: id, Name: "svc", TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.DeleteByUUID(context.Background(), id, tid)
		require.NoError(t, err)
		assert.Equal(t, id, res.ServiceUUID)
	})
}

// ---------------------------------------------------------------------------
// AssignPolicy
// ---------------------------------------------------------------------------

func TestServiceService_AssignPolicy(t *testing.T) {
	svcUUID := uuid.New()
	polUUID := uuid.New()
	tid := int64(1)

	t.Run("authevent.FindByUUID service error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("service not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("FindByUUIDAndTenantID policy error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return nil, errors.New("db error")
			},
		})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("policy not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) { return nil, nil },
		})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "policy not found")
	})

	t.Run("FindByServiceAndPolicy error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return nil, errors.New("db error")
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("already assigned → idempotent success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return &ServicePolicy{ServicePolicyUUID: uuid.New()}, nil
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.NoError(t, err)
	})

	t.Run("Create error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			createFn: func(_ *ServicePolicy) (*ServicePolicy, error) {
				return nil, errors.New("create failed")
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		inv := &recordingAuthzInvalidator{}
		SetServiceAuthzInvalidator(svc, inv)
		err := svc.AssignPolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.NoError(t, err)
		assert.Equal(t, 1, inv.policySets, "the PDP's cached policy sets are retired (D3)")
	})
}

// ---------------------------------------------------------------------------
// RemovePolicy
// ---------------------------------------------------------------------------

func TestServiceService_RemovePolicy(t *testing.T) {
	svcUUID := uuid.New()
	polUUID := uuid.New()
	tid := int64(1)

	t.Run("authevent.FindByUUID service error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return nil, errors.New("db error")
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("service not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) { return nil, nil },
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service not found")
	})

	t.Run("FindByUUIDAndTenantID policy error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return nil, errors.New("db error")
			},
		})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("policy not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) { return nil, nil },
		})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "policy not found")
	})

	t.Run("FindByServiceAndPolicy error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return nil, errors.New("db error")
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("not assigned → idempotent success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.NoError(t, err)
	})

	t.Run("DeleteByServiceAndPolicy error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return &ServicePolicy{ServicePolicyUUID: uuid.New()}, nil
			},
			deleteByServiceAndPolicy: func(_ int64, _ int64) error {
				return errors.New("delete failed")
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: svcUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return &ServicePolicy{ServicePolicyUUID: uuid.New()}, nil
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: polUUID}, nil
			},
		})
		inv := &recordingAuthzInvalidator{}
		SetServiceAuthzInvalidator(svc, inv)
		err := svc.RemovePolicy(context.Background(), svcUUID, polUUID, tid, nil)
		require.NoError(t, err)
		assert.Equal(t, 1, inv.policySets, "the PDP's cached policy sets are retired (D3)")
	})
}

// ---------------------------------------------------------------------------
// toServiceServiceDataResult (indirectly tested, but verify nil-safe)
// ---------------------------------------------------------------------------

func TestServiceService_toServiceServiceDataResult(t *testing.T) {
	svc := newServiceSvc(t, &mockServiceRepo{}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})
	// Access private method via exported method (GetByUUID success path)
	ss := svc.(*serviceService)

	t.Run("maps all fields", func(t *testing.T) {
		s := &Service{
			ServiceUUID: uuid.New(),
			Name:        "auth",
			DisplayName: "Auth Service",
			Description: "Authentication",
			Version:     "v1",
			IsSystem:    true,
			Status:      "active",
		}
		res := ss.toServiceServiceDataResult(context.Background(), s, 1)
		assert.Equal(t, s.ServiceUUID, res.ServiceUUID)
		assert.Equal(t, "auth", res.Name)
		assert.Equal(t, "Auth Service", res.DisplayName)
		assert.Equal(t, "Authentication", res.Description)
		assert.Equal(t, "v1", res.Version)
		assert.True(t, res.IsSystem)
		assert.Equal(t, "active", res.Status)
	})
}

// The unique index is (tenant_id, name), so the duplicate check must be
// tenant-scoped. A global check refused a legitimate rename whenever ANOTHER tenant
// used the name, and the resulting 409 leaked that tenant's service names.
func TestServiceService_Update_DuplicateNameCheckIsTenantScoped(t *testing.T) {
	id := uuid.New()
	tid := int64(7)

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	var gotTenantID int64
	svc := NewServiceService(db, &mockServiceRepo{
		findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
			return &Service{ServiceID: 1, ServiceUUID: id, Name: "old", TenantID: tid}, nil
		},
		findByNameAndTenantIDFn: func(_ string, tenantID int64) (*Service, error) {
			gotTenantID = tenantID
			// Another tenant owns this name — it must NOT block this rename.
			return nil, nil
		},
		findByNameFn: func(string) (*Service, error) {
			t.Fatal("the duplicate check must be tenant-scoped, not global")
			return nil, nil
		},
	}, &mockAPIRepo{}, &mockServicePolicyRepo{}, &mockPolicyRepo{})

	res, err := svc.Update(context.Background(), id, tid, "billing", "Billing", "d", "v1", false, "active")
	require.NoError(t, err)
	assert.Equal(t, "billing", res.Name)
	assert.Equal(t, tid, gotTenantID)
}

func TestServiceService_PolicyMutations_AllowSystemPoliciesOnSystemServices(t *testing.T) {
	serviceUUID := uuid.New()
	policyUUID := uuid.New()
	tid := int64(1)

	buildSvc := func(t *testing.T, existingAssignment *ServicePolicy) ServiceService {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		return NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: serviceUUID, TenantID: tid, IsSystem: true}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return existingAssignment, nil
			},
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: policyUUID, TenantID: tid, IsSystem: true}, nil
			},
		})
	}

	t.Run("assign", func(t *testing.T) {
		err := buildSvc(t, nil).AssignPolicy(context.Background(), serviceUUID, policyUUID, tid, nil)
		require.NoError(t, err)
	})

	t.Run("remove by a system principal", func(t *testing.T) {
		err := buildSvc(t, &ServicePolicy{ServicePolicyUUID: uuid.New(), ServiceID: 1, PolicyID: 2}).RemovePolicy(context.Background(), serviceUUID, policyUUID, tid, nil)
		require.NoError(t, err)
	})
}

// IAM-002 (owner decision): a human cannot detach a policy from an is_system
// service; setup and system principals (nil actor) still can.
func TestServiceService_RemovePolicy_HumanRefusedOnSystemService(t *testing.T) {
	serviceUUID := uuid.New()
	policyUUID := uuid.New()
	tid := int64(1)
	actor := int64(42)

	build := func(t *testing.T, isSystem, commit bool) (ServiceService, *bool) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commit {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		deleted := false
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: serviceUUID, TenantID: tid, IsSystem: isSystem}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			findByServiceAndPolicyFn: func(_ int64, _ int64) (*ServicePolicy, error) {
				return &ServicePolicy{ServiceID: 1, PolicyID: 2}, nil
			},
			deleteByServiceAndPolicyFn: func(_ int64, _ int64) error { deleted = true; return nil },
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: policyUUID, TenantID: tid}, nil
			},
		})
		return svc, &deleted
	}

	t.Run("human on system service is forbidden", func(t *testing.T) {
		svc, deleted := build(t, true, false)
		err := svc.RemovePolicy(context.Background(), serviceUUID, policyUUID, tid, &actor)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
		assert.False(t, *deleted)
	})

	t.Run("human on regular service succeeds", func(t *testing.T) {
		svc, deleted := build(t, false, true)
		require.NoError(t, svc.RemovePolicy(context.Background(), serviceUUID, policyUUID, tid, &actor))
		assert.True(t, *deleted)
	})
}

// IAM-002: attaching a policy hands its actions to every client bound to the
// service, so a human may only attach actions they hold themselves. A service
// principal (nil actor) is gated by the PDP on the RPC and is not contained here.
func TestServiceService_AssignPolicy_Containment(t *testing.T) {
	serviceUUID := uuid.New()
	policyUUID := uuid.New()
	tid := int64(1)
	actorID := int64(42)
	doc := []byte(`{"version":"v1","statement":[{"effect":"allow","action":["tenant:delete","public:config:read"],"resource":["*"]},{"effect":"deny","action":["user:delete"],"resource":["*"]}]}`)

	build := func(t *testing.T, held []string, commit bool) (ServiceService, *bool) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commit {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		created := false
		svc := NewServiceService(db, &mockServiceRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
				return &Service{ServiceID: 1, ServiceUUID: serviceUUID, TenantID: tid}, nil
			},
		}, &mockAPIRepo{}, &mockServicePolicyRepo{
			createFn: func(sp *ServicePolicy) (*ServicePolicy, error) { created = true; return sp, nil },
		}, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
				return &Policy{PolicyID: 2, PolicyUUID: policyUUID, TenantID: tid, Document: doc}, nil
			},
		})
		SetServiceUserRepository(svc, &mockUserRepo{effectivePermissionNamesFn: func(uid, tenant int64) ([]string, error) {
			assert.Equal(t, actorID, uid)
			assert.Equal(t, tid, tenant)
			return held, nil
		}})
		return svc, &created
	}

	t.Run("human lacking an allowed action is refused", func(t *testing.T) {
		svc, created := build(t, []string{"service:policy:assign"}, false)
		err := svc.AssignPolicy(context.Background(), serviceUUID, policyUUID, tid, &actorID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `"tenant:delete"`)
		assert.False(t, *created, "no attachment may be written")
	})

	t.Run("human holding every allowed action may attach", func(t *testing.T) {
		svc, created := build(t, []string{"tenant:delete"}, true)
		require.NoError(t, svc.AssignPolicy(context.Background(), serviceUUID, policyUUID, tid, &actorID))
		assert.True(t, *created)
	})

	t.Run("service principal is not contained here", func(t *testing.T) {
		svc, created := build(t, nil, true)
		require.NoError(t, svc.AssignPolicy(context.Background(), serviceUUID, policyUUID, tid, nil))
		assert.True(t, *created)
	})
}
