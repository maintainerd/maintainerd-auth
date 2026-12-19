package iam

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	errNotFound   = apperror.NewNotFoundWithReason("not found")
	errValidation = apperror.NewValidation("validation error")
)

const tenantID int64 = 1

var (
	testTenantUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testUserUUID     = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	testResourceUUID = uuid.MustParse("00000000-0000-0000-0000-000000000099")
)

func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

func withTenant(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
	})
}

func withTenantAndUser(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
		User:   &authctx.AuthUser{UserUUID: testUserUUID},
	})
}

func withChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
	}
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func badJSONReq(t *testing.T, method, target string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader("{bad json"))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func jsonReq(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	r := httptest.NewRequest(method, url, &buf)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func strPtr(v string) *string { return &v }

func validPagination() PaginationRequestDTO {
	return PaginationRequestDTO{Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc}
}

type mockBaseRepo[T any] struct{}

func (m *mockBaseRepo[T]) Create(_ context.Context, e *T) (*T, error)         { return e, nil }
func (m *mockBaseRepo[T]) CreateOrUpdate(_ context.Context, e *T) (*T, error) { return e, nil }
func (m *mockBaseRepo[T]) FindAll(_ context.Context, preloads ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUIDs(_ context.Context, ids []string, p ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) UpdateByUUID(_ context.Context, id, data any) (*T, error) { return nil, nil }
func (m *mockBaseRepo[T]) UpdateByID(_ context.Context, id, data any) (*T, error)   { return nil, nil }
func (m *mockBaseRepo[T]) DeleteByUUID(_ context.Context, id any) error             { return nil }
func (m *mockBaseRepo[T]) DeleteByID(_ context.Context, id any) error               { return nil }
func (m *mockBaseRepo[T]) Paginate(_ context.Context, c map[string]any, page, limit int, p ...string) (*PaginationResult[T], error) {
	return nil, nil
}

type mockAPIRepo struct {
	mockBaseRepo[API]
	findByUUIDFn              func(any, ...string) (*API, error)
	findByUUIDAndTenantIDFn   func(uuid.UUID, int64) (*API, error)
	findByNameFn              func(string, int64) (*API, error)
	findByIdentifierFn        func(string) (*API, error)
	findPaginatedFn           func(APIRepositoryGetFilter) (*PaginationResult[API], error)
	setStatusByUUIDFn         func(uuid.UUID, int64, string) error
	countByServiceIDFn        func(int64, int64) (int64, error)
	countByServiceIDsFn       func([]int64, int64) (map[int64]int64, error)
	deleteByUUIDAndTenantIDFn func(uuid.UUID, int64) error
	createOrUpdateFn          func(*API) (*API, error)
	updateByIDFn              func(id, data any) (*API, error)
	deleteByUUIDFn            func(any) error
	countCollisionsFn         func(int64, int64) (int64, error)
}

func (m *mockAPIRepo) CountPermissionNameCollisions(_ context.Context, apiID, serviceID int64) (int64, error) {
	if m.countCollisionsFn != nil {
		return m.countCollisionsFn(apiID, serviceID)
	}
	return 0, nil
}
func (m *mockAPIRepo) FindByUUID(_ context.Context, id any, p ...string) (*API, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockAPIRepo) UpdateByID(_ context.Context, id, data any) (*API, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockAPIRepo) CreateOrUpdate(_ context.Context, e *API) (*API, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockAPIRepo) DeleteByUUID(id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockAPIRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*API, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return m.FindByUUID(context.Background(), id)
}
func (m *mockAPIRepo) FindByName(_ context.Context, name string, tenantID int64) (*API, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockAPIRepo) FindByIdentifier(_ context.Context, identifier string) (*API, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockAPIRepo) FindPaginated(_ context.Context, f APIRepositoryGetFilter) (*PaginationResult[API], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[API]{}, nil
}
func (m *mockAPIRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return nil
}
func (m *mockAPIRepo) CountByServiceID(_ context.Context, serviceID int64, tenantID int64) (int64, error) {
	if m.countByServiceIDFn != nil {
		return m.countByServiceIDFn(serviceID, tenantID)
	}
	return 0, nil
}
func (m *mockAPIRepo) CountByServiceIDs(_ context.Context, ids []int64, tenantID int64) (map[int64]int64, error) {
	if m.countByServiceIDsFn != nil {
		return m.countByServiceIDsFn(ids, tenantID)
	}
	return map[int64]int64{}, nil
}
func (m *mockAPIRepo) DeleteByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil
}

type mockPermissionRepo struct {
	mockBaseRepo[Permission]
	findByUUIDFn              func(any, ...string) (*Permission, error)
	findByUUIDsFn             func([]string, ...string) ([]Permission, error)
	findByUUIDAndTenantIDFn   func(uuid.UUID, int64) (*Permission, error)
	findByNameFn              func(string, int64) (*Permission, error)
	findByNameAndServiceIDFn  func(string, int64, int64) (*Permission, error)
	findPaginatedFn           func(PermissionRepositoryGetFilter) (*PaginationResult[Permission], error)
	deleteByUUIDAndTenantIDFn func(uuid.UUID, int64) error
	createOrUpdateFn          func(*Permission) (*Permission, error)
	updateByIDFn              func(id, data any) (*Permission, error)
}

func (m *mockPermissionRepo) FindByUUID(_ context.Context, id any, p ...string) (*Permission, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindByUUIDs(_ context.Context, ids []string, p ...string) ([]Permission, error) {
	if m.findByUUIDsFn != nil {
		return m.findByUUIDsFn(ids, p...)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindByUUIDsAndTenantID(_ context.Context, uuids []string, tenantID int64) ([]Permission, error) {
	return m.FindByUUIDs(context.Background(), uuids)
}
func (m *mockPermissionRepo) UpdateByID(_ context.Context, id, data any) (*Permission, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockPermissionRepo) CreateOrUpdate(_ context.Context, e *Permission) (*Permission, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockPermissionRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*Permission, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindByName(_ context.Context, name string, tenantID int64) (*Permission, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindByNameAndServiceID(_ context.Context, name string, tenantID int64, serviceID int64) (*Permission, error) {
	if m.findByNameAndServiceIDFn != nil {
		return m.findByNameAndServiceIDFn(name, tenantID, serviceID)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindPaginated(_ context.Context, f PermissionRepositoryGetFilter) (*PaginationResult[Permission], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Permission]{}, nil
}
func (m *mockPermissionRepo) DeleteByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil
}

type mockPolicyRepo struct {
	mockBaseRepo[Policy]
	findByUUIDAndTenantIDFn   func(uuid.UUID, int64) (*Policy, error)
	findByNameFn              func(string, int64) (*Policy, error)
	findByNameAndVersionFn    func(string, string, int64) (*Policy, error)
	findPaginatedFn           func(PolicyRepositoryGetFilter) (*PaginationResult[Policy], error)
	setStatusByUUIDFn         func(uuid.UUID, int64, string) error
	deleteByUUIDAndTenantIDFn func(uuid.UUID, int64) error
	deleteByUUIDAndTenantFn   func(uuid.UUID, int64) error
	createFn                  func(*Policy) (*Policy, error)
	createOrUpdateFn          func(*Policy) (*Policy, error)
	updateByUUIDFn            func(any, any) (*Policy, error)
}

func (m *mockPolicyRepo) Create(_ context.Context, e *Policy) (*Policy, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockPolicyRepo) CreateOrUpdate(_ context.Context, e *Policy) (*Policy, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockPolicyRepo) UpdateByUUID(_ context.Context, id, data any) (*Policy, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	if p, ok := data.(*Policy); ok {
		return p, nil
	}
	return nil, nil
}
func (m *mockPolicyRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*Policy, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockPolicyRepo) FindByName(_ context.Context, name string, tenantID int64) (*Policy, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockPolicyRepo) FindByNameAndVersion(_ context.Context, name string, version string, tenantID int64) (*Policy, error) {
	if m.findByNameAndVersionFn != nil {
		return m.findByNameAndVersionFn(name, version, tenantID)
	}
	return nil, nil
}
func (m *mockPolicyRepo) FindPaginated(_ context.Context, f PolicyRepositoryGetFilter) (*PaginationResult[Policy], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Policy]{}, nil
}
func (m *mockPolicyRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return nil
}
func (m *mockPolicyRepo) DeleteByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	if m.deleteByUUIDAndTenantFn != nil {
		return m.deleteByUUIDAndTenantFn(id, tenantID)
	}
	return nil
}

type mockRoleRepo struct {
	mockBaseRepo[Role]
	findByUUIDFn                 func(any, ...string) (*Role, error)
	findByIDFn                   func(any, ...string) (*Role, error)
	findActiveNonSystemByIDsFn   func(int64, []int64) ([]Role, error)
	findByNameAndTenantIDFn      func(string, int64) (*Role, error)
	findByUUIDAndTenantIDFn      func(uuid.UUID, int64) (*Role, error)
	findAllByTenantIDFn          func(int64) ([]Role, error)
	findPaginatedFn              func(RoleRepositoryGetFilter) (*PaginationResult[Role], error)
	getPermissionsByRoleUUIDFn   func(RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error)
	getPermsByRoleUUIDFn         func(RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error)
	findRegisteredRoleForSetupFn func(int64) (*Role, error)
	findSuperAdminRoleForSetupFn func(int64) (*Role, error)
	createOrUpdateFn             func(*Role) (*Role, error)
	updateByIDFn                 func(id, data any) (*Role, error)
	deleteByUUIDFn               func(any) error
	countByStatusFn              func(tenantID int64, status string) (int64, error)
}

func (m *mockRoleRepo) FindByUUID(_ context.Context, id any, p ...string) (*Role, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockRoleRepo) UpdateByID(_ context.Context, id, data any) (*Role, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockRoleRepo) CreateOrUpdate(_ context.Context, e *Role) (*Role, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockRoleRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockRoleRepo) FindByID(_ context.Context, id any, p ...string) (*Role, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}

func (m *mockRoleRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Role, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindByUUIDAndTenantID(_ context.Context, roleUUID uuid.UUID, tenantID int64) (*Role, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(roleUUID, tenantID)
	}
	return m.FindByUUID(context.Background(), roleUUID)
}
func (m *mockRoleRepo) FindAllByTenantID(_ context.Context, tenantID int64) ([]Role, error) {
	if m.findAllByTenantIDFn != nil {
		return m.findAllByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindPaginated(_ context.Context, f RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Role]{}, nil
}
func (m *mockRoleRepo) GetPermissionsByRoleUUID(_ context.Context, f RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error) {
	if m.getPermissionsByRoleUUIDFn != nil {
		return m.getPermissionsByRoleUUIDFn(f)
	}
	if m.getPermsByRoleUUIDFn != nil {
		return m.getPermsByRoleUUIDFn(f)
	}
	return &PaginationResult[Permission]{}, nil
}
func (m *mockRoleRepo) FindRegisteredRoleForSetup(_ context.Context, tenantID int64) (*Role, error) {
	if m.findRegisteredRoleForSetupFn != nil {
		return m.findRegisteredRoleForSetupFn(tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindSuperAdminRoleForSetup(_ context.Context, tenantID int64) (*Role, error) {
	if m.findSuperAdminRoleForSetupFn != nil {
		return m.findSuperAdminRoleForSetupFn(tenantID)
	}
	return nil, nil
}

type mockRolePermissionRepo struct {
	mockBaseRepo[RolePermission]
	assignFn                    func(*RolePermission) (*RolePermission, error)
	findPermissionNamesFn       func(int64) ([]string, error)
	findPermissionRefsFn        func(int64) ([]shared.PermissionRef, error)
	createFn                    func(*RolePermission) (*RolePermission, error)
	findByRoleAndPermissionFn   func(int64, int64) (*RolePermission, error)
	findAllByRoleIDFn           func(int64) ([]RolePermission, error)
	findAllByPermissionIDFn     func(int64) ([]RolePermission, error)
	removeByRoleAndPermissionFn func(int64, int64) error
	setDefaultStatusByUUIDFn    func(uuid.UUID, bool) error
}

func (m *mockRolePermissionRepo) Create(_ context.Context, e *RolePermission) (*RolePermission, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockRolePermissionRepo) Assign(_ context.Context, rp *RolePermission) (*RolePermission, error) {
	if m.assignFn != nil {
		return m.assignFn(rp)
	}
	if m.createFn != nil {
		return m.createFn(rp)
	}
	return rp, nil
}
func (m *mockRolePermissionRepo) FindByRoleAndPermission(_ context.Context, roleID, permissionID int64) (*RolePermission, error) {
	if m.findByRoleAndPermissionFn != nil {
		return m.findByRoleAndPermissionFn(roleID, permissionID)
	}
	return nil, nil
}
func (m *mockRolePermissionRepo) FindAllByRoleID(_ context.Context, roleID int64) ([]RolePermission, error) {
	if m.findAllByRoleIDFn != nil {
		return m.findAllByRoleIDFn(roleID)
	}
	return nil, nil
}
func (m *mockRolePermissionRepo) FindAllByPermissionID(_ context.Context, permissionID int64) ([]RolePermission, error) {
	if m.findAllByPermissionIDFn != nil {
		return m.findAllByPermissionIDFn(permissionID)
	}
	return nil, nil
}
func (m *mockRolePermissionRepo) RemoveByRoleAndPermission(_ context.Context, roleID, permissionID int64) error {
	if m.removeByRoleAndPermissionFn != nil {
		return m.removeByRoleAndPermissionFn(roleID, permissionID)
	}
	return nil
}
func (m *mockRolePermissionRepo) SetDefaultStatusByUUID(_ context.Context, id uuid.UUID, isDefault bool) error {
	if m.setDefaultStatusByUUIDFn != nil {
		return m.setDefaultStatusByUUIDFn(id, isDefault)
	}
	return nil
}

type mockServiceRepo struct {
	mockBaseRepo[Service]
	findByUUIDFn                func(any, ...string) (*Service, error)
	findNameByIDFn              func(serviceID, tenantID int64) (string, error)
	findByNameFn                func(string) (*Service, error)
	findByNameAndTenantIDFn     func(string, int64) (*Service, error)
	findByTenantIDFn            func(int64) ([]Service, error)
	findPaginatedFn             func(ServiceRepositoryGetFilter) (*PaginationResult[Service], error)
	findServicesByPolicyUUIDFn  func(uuid.UUID, ServiceRepositoryGetFilter) (*PaginationResult[Service], error)
	setStatusByUUIDFn           func(uuid.UUID, int64, string) error
	countPoliciesByServiceIDFn  func(int64) (int64, error)
	countPoliciesByServiceIDsFn func([]int64) (map[int64]int64, error)
	createOrUpdateFn            func(*Service) (*Service, error)
	updateByIDFn                func(id, data any) (*Service, error)
	deleteByUUIDFn              func(any) error
	countByStatusFn             func(tenantID int64, status string) (int64, error)
}

func (m *mockServiceRepo) FindByUUID(_ context.Context, id any, p ...string) (*Service, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockServiceRepo) UpdateByID(_ context.Context, id, data any) (*Service, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockServiceRepo) CreateOrUpdate(_ context.Context, e *Service) (*Service, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockServiceRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockServiceRepo) FindByName(_ context.Context, name string) (*Service, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name)
	}
	return nil, nil
}
func (m *mockServiceRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Service, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockServiceRepo) FindByTenantID(_ context.Context, tenantID int64) ([]Service, error) {
	if m.findByTenantIDFn != nil {
		return m.findByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockServiceRepo) FindPaginated(_ context.Context, f ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Service]{}, nil
}
func (m *mockServiceRepo) FindServicesByPolicyUUID(_ context.Context, id uuid.UUID, f ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	if m.findServicesByPolicyUUIDFn != nil {
		return m.findServicesByPolicyUUIDFn(id, f)
	}
	return &PaginationResult[Service]{}, nil
}
func (m *mockServiceRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return nil
}
func (m *mockServiceRepo) CountPoliciesByServiceIDs(_ context.Context, ids []int64) (map[int64]int64, error) {
	if m.countPoliciesByServiceIDsFn != nil {
		return m.countPoliciesByServiceIDsFn(ids)
	}
	return map[int64]int64{}, nil
}
func (m *mockServiceRepo) CountPoliciesByServiceID(_ context.Context, serviceID int64) (int64, error) {
	if m.countPoliciesByServiceIDFn != nil {
		return m.countPoliciesByServiceIDFn(serviceID)
	}
	return 0, nil
}

type mockServicePolicyRepo struct {
	mockBaseRepo[ServicePolicy]
	findPolicyDocumentsFn      func(int64) ([][]byte, error)
	findPaginatedFn            func(ServicePolicyRepositoryGetFilter) (*PaginationResult[ServicePolicy], error)
	findByServiceAndPolicyFn   func(int64, int64) (*ServicePolicy, error)
	deleteByServiceAndPolicyFn func(int64, int64) error
	deleteByServiceAndPolicy   func(int64, int64) error
	findPoliciesByServiceIDFn  func(int64) ([]Policy, error)
	createFn                   func(*ServicePolicy) (*ServicePolicy, error)
	createOrUpdateFn           func(*ServicePolicy) (*ServicePolicy, error)
}

func (m *mockServicePolicyRepo) Create(_ context.Context, e *ServicePolicy) (*ServicePolicy, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockServicePolicyRepo) CreateOrUpdate(_ context.Context, e *ServicePolicy) (*ServicePolicy, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockServicePolicyRepo) FindPaginated(_ context.Context, f ServicePolicyRepositoryGetFilter) (*PaginationResult[ServicePolicy], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[ServicePolicy]{}, nil
}
func (m *mockServicePolicyRepo) FindByServiceAndPolicy(_ context.Context, serviceID, policyID int64) (*ServicePolicy, error) {
	if m.findByServiceAndPolicyFn != nil {
		return m.findByServiceAndPolicyFn(serviceID, policyID)
	}
	return nil, nil
}
func (m *mockServicePolicyRepo) DeleteByServiceAndPolicy(_ context.Context, serviceID, policyID int64) error {
	if m.deleteByServiceAndPolicyFn != nil {
		return m.deleteByServiceAndPolicyFn(serviceID, policyID)
	}
	if m.deleteByServiceAndPolicy != nil {
		return m.deleteByServiceAndPolicy(serviceID, policyID)
	}
	return nil
}
func (m *mockServicePolicyRepo) FindPolicyDocumentsByServiceID(_ context.Context, serviceID int64) ([][]byte, error) {
	if m.findPolicyDocumentsFn != nil {
		return m.findPolicyDocumentsFn(serviceID)
	}
	return nil, nil
}
func (m *mockServicePolicyRepo) FindPoliciesByServiceID(_ context.Context, serviceID int64) ([]Policy, error) {
	if m.findPoliciesByServiceIDFn != nil {
		return m.findPoliciesByServiceIDFn(serviceID)
	}
	return nil, nil
}

type mockActorReader struct {
	findActorFn                func(uuid.UUID) (*shared.ActorRef, error)
	effectivePermissionNamesFn func(int64, int64) ([]string, error)
	effectivePermissionsFn     func(int64, int64) ([]shared.PermissionRef, error)
}

// Defaults to an empty set, i.e. the actor holds nothing, so the escalation
// guard fails CLOSED unless a test states what the actor holds. A test that
// grants an elevated permission has to say so — which is the point.
// The fn names what the actor holds; the rows carry ID 0, which matches a
// granted row only when the test leaves its ID unset too.
func (m *mockActorReader) EffectivePermissions(_ context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	if m.effectivePermissionsFn != nil {
		return m.effectivePermissionsFn(userID, tenantID)
	}
	if m.effectivePermissionNamesFn != nil {
		names, err := m.effectivePermissionNamesFn(userID, tenantID)
		return namedRefs(names), err
	}
	return nil, nil
}
func (m *mockActorReader) FindActor(_ context.Context, id uuid.UUID) (*shared.ActorRef, error) {
	if m.findActorFn != nil {
		return m.findActorFn(id)
	}
	return nil, nil
}

// mockTenantIDs serves TenantIDReader.
type mockTenantIDs struct {
	idByUUIDFn func(uuid.UUID) (int64, error)
}

func (m *mockTenantIDs) TenantIDByUUID(_ context.Context, id uuid.UUID) (int64, error) {
	if m.idByUUIDFn != nil {
		return m.idByUUIDFn(id)
	}
	return 0, nil
}

type failingAuthorizationTokenInvalidator struct{}

func (failingAuthorizationTokenInvalidator) InvalidateRoleChange(context.Context, ...int64) error {
	return assert.AnError
}

func (failingAuthorizationTokenInvalidator) InvalidatePermissionChange(context.Context, int64) error {
	return assert.AnError
}

func (failingAuthorizationTokenInvalidator) InvalidateAPIChange(context.Context, ...int64) error {
	return assert.AnError
}

func (failingAuthorizationTokenInvalidator) InvalidateUsers(context.Context, ...int64) error {
	return assert.AnError
}

type mockAPIService struct {
	getFn                func(APIServiceGetFilter) (*APIServiceGetResult, error)
	getByUUIDFn          func(uuid.UUID, int64) (*APIServiceDataResult, error)
	getServiceIDByUUIDFn func(uuid.UUID) (int64, error)
	createFn             func(int64, string, string, string, string, bool, string) (*APIServiceDataResult, error)
	updateFn             func(uuid.UUID, int64, string, string, string, string, string) (*APIServiceDataResult, error)
	setStatusByUUIDFn    func(uuid.UUID, int64, string) (*APIServiceDataResult, error)
	deleteByUUIDFn       func(uuid.UUID, int64) (*APIServiceDataResult, error)
}

func (m *mockAPIService) Get(_ context.Context, f APIServiceGetFilter) (*APIServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &APIServiceGetResult{}, nil
}
func (m *mockAPIService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*APIServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &APIServiceDataResult{}, nil
}
func (m *mockAPIService) GetServiceIDByUUID(_ context.Context, id uuid.UUID, _ int64) (int64, error) {
	if m.getServiceIDByUUIDFn != nil {
		return m.getServiceIDByUUIDFn(id)
	}
	return 0, nil
}
func (m *mockAPIService) Create(_ context.Context, tenantID int64, name, displayName, description, status string, isSystem bool, serviceUUID string, _ string) (*APIServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(tenantID, name, displayName, description, status, isSystem, serviceUUID)
	}
	return &APIServiceDataResult{}, nil
}
func (m *mockAPIService) Update(_ context.Context, id uuid.UUID, tenantID int64, name, displayName, description, status, serviceUUID string, _ *bool) (*APIServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tenantID, name, displayName, description, status, serviceUUID)
	}
	return &APIServiceDataResult{}, nil
}
func (m *mockAPIService) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) (*APIServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return &APIServiceDataResult{}, nil
}
func (m *mockAPIService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*APIServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID)
	}
	return &APIServiceDataResult{}, nil
}

type mockPermissionService struct {
	getFn          func(PermissionServiceGetFilter) (*PermissionServiceGetResult, error)
	getByUUIDFn    func(uuid.UUID, int64) (*PermissionServiceDataResult, error)
	createFn       func(int64, string, string, string, bool, string) (*PermissionServiceDataResult, error)
	updateFn       func(uuid.UUID, int64, string, string, string) (*PermissionServiceDataResult, error)
	setStatusFn    func(uuid.UUID, int64, string) (*PermissionServiceDataResult, error)
	deleteByUUIDFn func(uuid.UUID, int64) (*PermissionServiceDataResult, error)
}

func (m *mockPermissionService) Get(_ context.Context, f PermissionServiceGetFilter) (*PermissionServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &PermissionServiceGetResult{}, nil
}
func (m *mockPermissionService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &PermissionServiceDataResult{}, nil
}
func (m *mockPermissionService) Create(_ context.Context, tenantID int64, name string, description string, status string, isSystem bool, apiUUID string) (*PermissionServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(tenantID, name, description, status, isSystem, apiUUID)
	}
	return &PermissionServiceDataResult{}, nil
}
func (m *mockPermissionService) Update(_ context.Context, id uuid.UUID, tenantID int64, name string, description string, status string) (*PermissionServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tenantID, name, description, status)
	}
	return &PermissionServiceDataResult{}, nil
}
func (m *mockPermissionService) SetStatus(_ context.Context, id uuid.UUID, tenantID int64, status string) (*PermissionServiceDataResult, error) {
	if m.setStatusFn != nil {
		return m.setStatusFn(id, tenantID, status)
	}
	return &PermissionServiceDataResult{}, nil
}
func (m *mockPermissionService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID)
	}
	return &PermissionServiceDataResult{}, nil
}

type mockPolicyService struct {
	getFn                     func(PolicyServiceGetFilter) (*PolicyServiceGetResult, error)
	getByUUIDFn               func(uuid.UUID, int64) (*PolicyServiceDataResult, error)
	getServicesByPolicyUUIDFn func(uuid.UUID, int64, PolicyServiceServicesFilter) (*PolicyServiceServicesResult, error)
	createFn                  func(int64, string, *string, datatypes.JSON, string, string, bool) (*PolicyServiceDataResult, error)
	updateFn                  func(uuid.UUID, int64, string, *string, datatypes.JSON, string, string) (*PolicyServiceDataResult, error)
	setStatusByUUIDFn         func(uuid.UUID, int64, string) (*PolicyServiceDataResult, error)
	deleteByUUIDFn            func(uuid.UUID, int64) (*PolicyServiceDataResult, error)
	getHistoryFn              func(uuid.UUID, int64, int, int) (*PolicyHistoryListResult, error)
	getHistoryVersionFn       func(uuid.UUID, int64, int) (*PolicyHistoryEntryResult, error)
}

func (m *mockPolicyService) Get(_ context.Context, f PolicyServiceGetFilter) (*PolicyServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &PolicyServiceGetResult{}, nil
}
func (m *mockPolicyService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &PolicyServiceDataResult{}, nil
}
func (m *mockPolicyService) GetServicesByPolicyUUID(_ context.Context, id uuid.UUID, tenantID int64, f PolicyServiceServicesFilter) (*PolicyServiceServicesResult, error) {
	if m.getServicesByPolicyUUIDFn != nil {
		return m.getServicesByPolicyUUIDFn(id, tenantID, f)
	}
	return &PolicyServiceServicesResult{}, nil
}
func (m *mockPolicyService) Create(_ context.Context, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, isSystem bool) (*PolicyServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(tenantID, name, description, document, version, status, isSystem)
	}
	return &PolicyServiceDataResult{}, nil
}
func (m *mockPolicyService) Update(_ context.Context, id uuid.UUID, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, _ PolicyChangeContext) (*PolicyServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tenantID, name, description, document, version, status)
	}
	return &PolicyServiceDataResult{}, nil
}
func (m *mockPolicyService) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string, _ *int64) (*PolicyServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return &PolicyServiceDataResult{}, nil
}
func (m *mockPolicyService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID)
	}
	return &PolicyServiceDataResult{}, nil
}
func (m *mockPolicyService) GetHistory(_ context.Context, policyUUID uuid.UUID, tenantID int64, page, limit int) (*PolicyHistoryListResult, error) {
	if m.getHistoryFn != nil {
		return m.getHistoryFn(policyUUID, tenantID, page, limit)
	}
	return &PolicyHistoryListResult{}, nil
}
func (m *mockPolicyService) GetHistoryVersion(_ context.Context, policyUUID uuid.UUID, tenantID int64, versionNumber int) (*PolicyHistoryEntryResult, error) {
	if m.getHistoryVersionFn != nil {
		return m.getHistoryVersionFn(policyUUID, tenantID, versionNumber)
	}
	return &PolicyHistoryEntryResult{}, nil
}

type mockRoleService struct {
	getFn                func(RoleServiceGetFilter) (*RoleServiceGetResult, error)
	getByUUIDFn          func(uuid.UUID, int64) (*RoleServiceDataResult, error)
	getRolePermissionsFn func(RoleServiceGetPermissionsFilter) (*RoleServiceGetPermissionsResult, error)
	createFn             func(string, string, bool, bool, string, string, RoleActor) (*RoleServiceDataResult, error)
	updateFn             func(uuid.UUID, int64, string, string, bool, bool, string, RoleActor) (*RoleServiceDataResult, error)
	setStatusByUUIDFn    func(uuid.UUID, int64, string, uuid.UUID) (*RoleServiceDataResult, error)
	deleteByUUIDFn       func(uuid.UUID, int64, uuid.UUID) (*RoleServiceDataResult, error)
	addRolePermsFn       func(uuid.UUID, int64, []uuid.UUID, RoleActor) (*RoleServiceDataResult, error)
	removeRolePermsFn    func(uuid.UUID, int64, uuid.UUID, RoleActor) (*RoleServiceDataResult, error)
	attachPolicyFn       func(uuid.UUID, uuid.UUID, int64, int64) error
	detachPolicyFn       func(uuid.UUID, uuid.UUID, int64, int64) error
	listPoliciesFn       func(uuid.UUID, int64) ([]PolicyServiceDataResult, error)
	listRolesByPolicyFn  func(uuid.UUID, int64) ([]RoleServiceDataResult, error)
}

func (m *mockRoleService) ListPolicies(_ context.Context, role uuid.UUID, tenantID int64) ([]PolicyServiceDataResult, error) {
	if m.listPoliciesFn != nil {
		return m.listPoliciesFn(role, tenantID)
	}
	return nil, nil
}

func (m *mockRoleService) ListRolesByPolicy(_ context.Context, policy uuid.UUID, tenantID int64) ([]RoleServiceDataResult, error) {
	if m.listRolesByPolicyFn != nil {
		return m.listRolesByPolicyFn(policy, tenantID)
	}
	return nil, nil
}

func (m *mockRoleService) Get(_ context.Context, f RoleServiceGetFilter) (*RoleServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &RoleServiceGetResult{}, nil
}
func (m *mockRoleService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*RoleServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) GetRolePermissions(_ context.Context, f RoleServiceGetPermissionsFilter) (*RoleServiceGetPermissionsResult, error) {
	if m.getRolePermissionsFn != nil {
		return m.getRolePermissionsFn(f)
	}
	return &RoleServiceGetPermissionsResult{}, nil
}
func (m *mockRoleService) Create(_ context.Context, name string, description string, isDefault bool, isSystem bool, status string, tenantUUID string, actor RoleActor) (*RoleServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(name, description, isDefault, isSystem, status, tenantUUID, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) Update(_ context.Context, id uuid.UUID, tenantID int64, name string, description string, isDefault bool, isSystem bool, status string, actor RoleActor) (*RoleServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tenantID, name, description, isDefault, isSystem, status, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string, actor uuid.UUID) (*RoleServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64, actor uuid.UUID) (*RoleServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) AddRolePermissions(_ context.Context, id uuid.UUID, tenantID int64, permissions []uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error) {
	if m.addRolePermsFn != nil {
		return m.addRolePermsFn(id, tenantID, permissions, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) RemoveRolePermissions(_ context.Context, id uuid.UUID, tenantID int64, permission uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error) {
	if m.removeRolePermsFn != nil {
		return m.removeRolePermsFn(id, tenantID, permission, actor)
	}
	return &RoleServiceDataResult{}, nil
}
func (m *mockRoleService) AttachPolicy(_ context.Context, role, policy uuid.UUID, tenantID, actor int64) error {
	if m.attachPolicyFn != nil {
		return m.attachPolicyFn(role, policy, tenantID, actor)
	}
	return nil
}
func (m *mockRoleService) DetachPolicy(_ context.Context, role, policy uuid.UUID, tenantID, actor int64) error {
	if m.detachPolicyFn != nil {
		return m.detachPolicyFn(role, policy, tenantID, actor)
	}
	return nil
}

type mockServiceService struct {
	getFn             func(ServiceServiceGetFilter) (*ServiceServiceGetResult, error)
	getByUUIDFn       func(uuid.UUID, int64) (*ServiceServiceDataResult, error)
	createFn          func(string, string, string, string, bool, string, int64) (*ServiceServiceDataResult, error)
	updateFn          func(uuid.UUID, int64, string, string, string, string, bool, string) (*ServiceServiceDataResult, error)
	setStatusByUUIDFn func(uuid.UUID, int64, string) (*ServiceServiceDataResult, error)
	deleteByUUIDFn    func(uuid.UUID, int64) (*ServiceServiceDataResult, error)
	assignPolicyFn    func(uuid.UUID, uuid.UUID, int64) error
	removePolicyFn    func(uuid.UUID, uuid.UUID, int64) error
}

func (m *mockServiceService) Get(_ context.Context, f ServiceServiceGetFilter) (*ServiceServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &ServiceServiceGetResult{}, nil
}
func (m *mockServiceService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &ServiceServiceDataResult{}, nil
}
func (m *mockServiceService) Create(_ context.Context, name string, displayName string, description string, version string, isSystem bool, status string, tenantID int64) (*ServiceServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(name, displayName, description, version, isSystem, status, tenantID)
	}
	return &ServiceServiceDataResult{}, nil
}
func (m *mockServiceService) Update(_ context.Context, id uuid.UUID, tenantID int64, name string, displayName string, description string, version string, isSystem bool, status string) (*ServiceServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tenantID, name, displayName, description, version, isSystem, status)
	}
	return &ServiceServiceDataResult{}, nil
}
func (m *mockServiceService) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) (*ServiceServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return &ServiceServiceDataResult{}, nil
}
func (m *mockServiceService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID)
	}
	return &ServiceServiceDataResult{}, nil
}
func (m *mockServiceService) AssignPolicy(_ context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, _ *int64) error {
	if m.assignPolicyFn != nil {
		return m.assignPolicyFn(serviceUUID, policyUUID, tenantID)
	}
	return nil
}
func (m *mockServiceService) RemovePolicy(_ context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, _ *int64) error {
	if m.removePolicyFn != nil {
		return m.removePolicyFn(serviceUUID, policyUUID, tenantID)
	}
	return nil
}

type mockAuthorizationService struct {
	policyBundleFn func(ServiceIdentity) (*PolicyBundle, string, error)
	authorizeFn    func(AuthzRequest) Decision
}

func (m *mockAuthorizationService) PolicyBundle(_ context.Context, identity ServiceIdentity) (*PolicyBundle, string, error) {
	if m.policyBundleFn != nil {
		return m.policyBundleFn(identity)
	}
	return &PolicyBundle{Service: identity.ServiceName, Version: "v1"}, `"v1"`, nil
}

func (m *mockAuthorizationService) Authorize(_ context.Context, req AuthzRequest) Decision {
	if m.authorizeFn != nil {
		return m.authorizeFn(req)
	}
	return Decision{Allowed: true, Reason: "matched allow"}
}

var _ = datatypes.JSON{}

// namedRefs turns the names a test says the actor holds into rows with ID 0.
func namedRefs(names []string) []shared.PermissionRef {
	refs := make([]shared.PermissionRef, len(names))
	for i, n := range names {
		refs[i] = shared.PermissionRef{Name: n}
	}
	return refs
}

// mockHistoryRepo is a function-field mock of PolicyVersionHistoryRepository.
type mockHistoryRepo struct {
	createFn        func(*PolicyVersionHistory) (*PolicyVersionHistory, error)
	nextVersionFn   func(int64) (int, error)
	findPaginatedFn func(int64, int, int) (*PaginationResult[PolicyVersionHistory], error)
	findByVersionFn func(int64, int) (*PolicyVersionHistory, error)
}

func (m *mockHistoryRepo) Create(_ context.Context, e *PolicyVersionHistory) (*PolicyVersionHistory, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}

func (m *mockHistoryRepo) NextVersionNumber(_ context.Context, policyID int64) (int, error) {
	if m.nextVersionFn != nil {
		return m.nextVersionFn(policyID)
	}
	return 1, nil
}

func (m *mockHistoryRepo) FindByPolicyIDPaginated(_ context.Context, policyID int64, page, limit int) (*PaginationResult[PolicyVersionHistory], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(policyID, page, limit)
	}
	return &PaginationResult[PolicyVersionHistory]{}, nil
}

func (m *mockHistoryRepo) FindByPolicyIDAndVersion(_ context.Context, policyID int64, versionNumber int) (*PolicyVersionHistory, error) {
	if m.findByVersionFn != nil {
		return m.findByVersionFn(policyID, versionNumber)
	}
	return nil, nil
}

func (failingAuthorizationTokenInvalidator) InvalidatePolicySets(context.Context) {}

// recordingAuthzInvalidator counts the PDP policy-set invalidations (D3).
type recordingAuthzInvalidator struct {
	noopAuthorizationTokenInvalidator
	policySets int
}

func (r *recordingAuthzInvalidator) InvalidatePolicySets(context.Context) { r.policySets++ }

func (m *mockServiceRepo) FindNameByID(_ context.Context, serviceID, tenantID int64) (string, error) {
	if m.findNameByIDFn != nil {
		return m.findNameByIDFn(serviceID, tenantID)
	}
	return "", nil
}

func (m *mockServiceRepo) CountByStatus(_ context.Context, tenantID int64, status string) (int64, error) {
	return m.countByStatusFn(tenantID, status)
}

func (m *mockRoleService) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }
func (m *mockRoleService) ActiveNonSystemRoles(context.Context, int64, []int64) ([]shared.RoleRef, error) {
	return nil, nil
}
func (m *mockRoleService) PermissionNamesByRoleID(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (m *mockRoleService) RolePermissionRefs(context.Context, int64) ([]shared.PermissionRef, error) {
	return nil, nil
}

func (m *mockRoleRepo) FindActiveNonSystemByIDs(_ context.Context, tenantID int64, roleIDs []int64) ([]Role, error) {
	if m.findActiveNonSystemByIDsFn != nil {
		return m.findActiveNonSystemByIDsFn(tenantID, roleIDs)
	}
	return nil, nil
}

func (m *mockRolePermissionRepo) FindPermissionRefsByRoleID(_ context.Context, roleID int64) ([]shared.PermissionRef, error) {
	if m.findPermissionRefsFn != nil {
		return m.findPermissionRefsFn(roleID)
	}
	return nil, nil
}

func (m *mockRolePermissionRepo) FindPermissionNamesByRoleID(_ context.Context, roleID int64) ([]string, error) {
	if m.findPermissionNamesFn != nil {
		return m.findPermissionNamesFn(roleID)
	}
	return nil, nil
}

func (m *mockServiceService) CountByStatus(context.Context, int64, string) (int64, error) {
	return 0, nil
}
func (m *mockServiceService) ServiceInTenant(context.Context, uuid.UUID, int64) (*shared.ServiceRef, error) {
	return nil, nil
}
func (m *mockServiceService) ServiceNameInTenant(context.Context, int64, int64) (string, error) {
	return "", nil
}
func (m *mockServiceService) ServicePolicyDocuments(context.Context, int64) ([][]byte, error) {
	return nil, nil
}

func (m *mockRoleRepo) CountByStatus(_ context.Context, tenantID int64, status string) (int64, error) {
	return m.countByStatusFn(tenantID, status)
}

func (m *mockRoleService) RoleIDInTenant(context.Context, uuid.UUID, int64) (int64, error) {
	return 0, nil
}

func (m *mockRoleService) RoleIsActive(context.Context, int64) (bool, error) {
	return true, nil
}

func (m *mockAPIService) APIIDInTenant(context.Context, uuid.UUID, int64) (int64, error) {
	return 0, nil
}

func (m *mockPermissionService) PermissionInTenant(context.Context, uuid.UUID, int64) (*shared.APIPermissionRef, error) {
	return nil, nil
}
