//lint:file-ignore U1000 pre-existing mock helpers and struct fields
package user

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/shared"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	errNotFound   = apperror.NewNotFoundWithReason("not found")
	errValidation = apperror.NewValidation("validation error")
	errForbidden  = apperror.NewForbidden("access denied")
)

const tenantID int64 = 1

var (
	testTenantUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testUserUUID     = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	testResourceUUID = uuid.MustParse("00000000-0000-0000-0000-000000000099")
)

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

func withUserNoTenant(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		User: &authctx.AuthUser{UserID: 42, UserUUID: testUserUUID},
	})
}

func withTenantAndActor(r *http.Request, actorUserID int64) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
		User:   &authctx.AuthUser{UserID: actorUserID, UserUUID: testUserUUID},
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
func int64Ptr(v int64) *int64 { return &v }

func validPagination() PaginationRequestDTO {
	return PaginationRequestDTO{Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc}
}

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

// mockUserOTPRepo mocks notifier.UserOTPRepository for account phone-verification tests.
type mockUserOTPRepo struct {
	createFn          func(*notifier.UserOTP) (*notifier.UserOTP, error)
	findValidFn       func(channel, recipient string) (*notifier.UserOTP, error)
	findValidByUserFn func(userID int64, channel string) (*notifier.UserOTP, error)
	recordFailFn      func(id int64, maxAttempts int) error
	markUsedFn        func(id int64) error
	gotUserID         int64 // owner passed to the last FindValid call
}

func (m *mockUserOTPRepo) WithTx(*gorm.DB) notifier.UserOTPRepository { return m }
func (m *mockUserOTPRepo) Create(_ context.Context, e *notifier.UserOTP) (*notifier.UserOTP, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserOTPRepo) CreateOrUpdate(_ context.Context, e *notifier.UserOTP) (*notifier.UserOTP, error) {
	return e, nil
}
func (m *mockUserOTPRepo) FindValid(_ context.Context, userID int64, channel, recipient string) (*notifier.UserOTP, error) {
	m.gotUserID = userID
	if m.findValidFn != nil {
		return m.findValidFn(channel, recipient)
	}
	return nil, nil
}
func (m *mockUserOTPRepo) FindValidByUserAndChannel(_ context.Context, userID int64, channel string) (*notifier.UserOTP, error) {
	if m.findValidByUserFn != nil {
		return m.findValidByUserFn(userID, channel)
	}
	return nil, nil
}
func (m *mockUserOTPRepo) RecordFailure(_ context.Context, id int64, maxAttempts int) error {
	if m.recordFailFn != nil {
		return m.recordFailFn(id, maxAttempts)
	}
	return nil
}
func (m *mockUserOTPRepo) MarkUsed(_ context.Context, id int64) error {
	if m.markUsedFn != nil {
		return m.markUsedFn(id)
	}
	return nil
}
func (m *mockUserOTPRepo) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

type mockUserRepo struct {
	findByUUIDIncludingDeletedFn func(uuid.UUID) (*User, error)
	effectivePermissionNamesFn   func(int64, int64) ([]string, error)
	isTenantOwnerFn              func(int64, int64) (bool, error)
	mockBaseRepo[User]
	findByUUIDFn             func(any, ...string) (*User, error)
	findByIDFn               func(any, ...string) (*User, error)
	findByUsernameFn         func(string) (*User, error)
	findByEmailFn            func(string) (*User, error)
	findByEmailAndTenantIDFn func(string, int64) (*User, error)
	findByPhoneFn            func(string) (*User, error)
	findSuperAdminFn         func() (*User, error)
	findRolesFn              func(int64) ([]Role, error)
	findRolesPaginatedFn     func(GetUserRolesFilter) (*PaginationResult[Role], error)
	findBySubAndClientIDFn   func(string, string) (*User, error)
	findPaginatedFn          func(UserRepositoryGetFilter) (*PaginationResult[User], error)
	setEmailVerifiedFn       func(uuid.UUID, bool) error
	setStatusFn              func(uuid.UUID, string) error
	setForcePasswordChangeFn func(uuid.UUID, bool) error
	updateEmailFn            func(uuid.UUID, string) error
	updateUsernameFn         func(uuid.UUID, string) error
	createFn                 func(*User) (*User, error)
	updateByUUIDFn           func(any, any) (*User, error)
	updateByIDFn             func(any, any) (*User, error)
	deleteByUUIDFn           func(any) error
}

func (m *mockUserRepo) WithTx(_ *gorm.DB) UserRepository { return m }
func (m *mockUserRepo) Create(_ context.Context, e *User) (*User, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserRepo) FindByUUID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByUUIDIncludingDeleted(_ context.Context, id uuid.UUID) (*User, error) {
	if m.findByUUIDIncludingDeletedFn != nil {
		return m.findByUUIDIncludingDeletedFn(id)
	}
	// Default: behave like FindByUUID, so handler tests stubbing that keep working.
	return m.FindByUUID(context.Background(), id)
}
func (m *mockUserRepo) FindByID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserRepo) UpdateByUUID(_ context.Context, id, data any) (*User, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
}
func (m *mockUserRepo) UpdateByID(_ context.Context, id, data any) (*User, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockUserRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockUserRepo) FindByUsername(username string) (*User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByEmail(email string) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByEmailAndTenantID(_ context.Context, email string, tenantID int64) (*User, error) {
	if m.findByEmailAndTenantIDFn != nil {
		return m.findByEmailAndTenantIDFn(email, tenantID)
	}
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByUsernameAndTenantID(_ context.Context, username string, tenantID int64) (*User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByPhoneAndTenantID(_ context.Context, phone string, tenantID int64) (*User, error) {
	if m.findByPhoneFn != nil {
		return m.findByPhoneFn(phone)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByPhone(phone string) (*User, error) {
	if m.findByPhoneFn != nil {
		return m.findByPhoneFn(phone)
	}
	return nil, nil
}
func (m *mockUserRepo) FindSuperAdmin(_ context.Context) (*User, error) {
	if m.findSuperAdminFn != nil {
		return m.findSuperAdminFn()
	}
	return nil, nil
}
func (m *mockUserRepo) FindRoles(_ context.Context, userID int64) ([]Role, error) {
	if m.findRolesFn != nil {
		return m.findRolesFn(userID)
	}
	return nil, nil
}
func (m *mockUserRepo) FindRolesPaginated(_ context.Context, f GetUserRolesFilter) (*PaginationResult[Role], error) {
	if m.findRolesPaginatedFn != nil {
		return m.findRolesPaginatedFn(f)
	}
	return &PaginationResult[Role]{}, nil
}
func (m *mockUserRepo) FindBySubAndClientID(_ context.Context, sub, clientID string) (*User, error) {
	if m.findBySubAndClientIDFn != nil {
		return m.findBySubAndClientIDFn(sub, clientID)
	}
	return nil, nil
}
func (m *mockUserRepo) FindPaginated(_ context.Context, f UserRepositoryGetFilter) (*PaginationResult[User], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[User]{}, nil
}
func (m *mockUserRepo) SetEmailVerified(_ context.Context, id uuid.UUID, verified bool) error {
	if m.setEmailVerifiedFn != nil {
		return m.setEmailVerifiedFn(id, verified)
	}
	return nil
}
func (m *mockUserRepo) SetStatus(_ context.Context, id uuid.UUID, status string) error {
	if m.setStatusFn != nil {
		return m.setStatusFn(id, status)
	}
	return nil
}
func (m *mockUserRepo) SetForcePasswordChange(_ context.Context, id uuid.UUID, force bool) error {
	if m.setForcePasswordChangeFn != nil {
		return m.setForcePasswordChangeFn(id, force)
	}
	return nil
}
func (m *mockUserRepo) UpdateEmail(_ context.Context, id uuid.UUID, email string) error {
	if m.updateEmailFn != nil {
		return m.updateEmailFn(id, email)
	}
	return nil
}
func (m *mockUserRepo) UpdateUsername(_ context.Context, id uuid.UUID, username string) error {
	if m.updateUsernameFn != nil {
		return m.updateUsernameFn(id, username)
	}
	return nil
}

type mockProfileRepo struct {
	mockBaseRepo[Profile]
	findByUUIDFn           func(any, ...string) (*Profile, error)
	findByUserIDFn         func(int64) (*Profile, error)
	findDefaultByUserIDFn  func(int64) (*Profile, error)
	findAllByUserIDFn      func(ProfileRepositoryGetFilter) (*PaginationResult[Profile], error)
	updateByUserIDFn       func(int64, *Profile) error
	deleteByUserIDFn       func(int64) error
	unsetDefaultProfilesFn func(int64) error
	unsetDefaultFn         func(int64) error
	createFn               func(*Profile) (*Profile, error)
	createOrUpdateFn       func(*Profile) (*Profile, error)
	updateByUUIDFn         func(any, any) (*Profile, error)
	deleteByUUIDFn         func(any) error
}

func (m *mockProfileRepo) WithTx(_ *gorm.DB) ProfileRepository { return m }
func (m *mockProfileRepo) Create(_ context.Context, e *Profile) (*Profile, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockProfileRepo) CreateOrUpdate(_ context.Context, e *Profile) (*Profile, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockProfileRepo) FindByUUID(_ context.Context, id any, p ...string) (*Profile, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockProfileRepo) UpdateByUUID(id, data any) (*Profile, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
}
func (m *mockProfileRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockProfileRepo) FindByUserID(_ context.Context, userID int64) (*Profile, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockProfileRepo) FindDefaultByUserID(_ context.Context, userID int64) (*Profile, error) {
	if m.findDefaultByUserIDFn != nil {
		return m.findDefaultByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockProfileRepo) FindAllByUserID(_ context.Context, f ProfileRepositoryGetFilter) (*PaginationResult[Profile], error) {
	if m.findAllByUserIDFn != nil {
		return m.findAllByUserIDFn(f)
	}
	return &PaginationResult[Profile]{}, nil
}
func (m *mockProfileRepo) UpdateByUserID(_ context.Context, userID int64, p *Profile) error {
	if m.updateByUserIDFn != nil {
		return m.updateByUserIDFn(userID, p)
	}
	return nil
}
func (m *mockProfileRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}
func (m *mockProfileRepo) UnsetDefaultProfiles(_ context.Context, userID int64) error {
	if m.unsetDefaultProfilesFn != nil {
		return m.unsetDefaultProfilesFn(userID)
	}
	if m.unsetDefaultFn != nil {
		return m.unsetDefaultFn(userID)
	}
	return nil
}

type mockUserSettingRepo struct {
	mockBaseRepo[UserSetting]
	findByUUIDFn     func(any, ...string) (*UserSetting, error)
	findByUserIDFn   func(int64) (*UserSetting, error)
	updateByUserIDFn func(int64, *UserSetting) error
	deleteByUserIDFn func(int64) error
	createFn         func(*UserSetting) (*UserSetting, error)
	updateByUUIDFn   func(any, any) (*UserSetting, error)
	deleteByUUIDFn   func(any) error
}

func (m *mockUserSettingRepo) WithTx(_ *gorm.DB) UserSettingRepository { return m }
func (m *mockUserSettingRepo) Create(_ context.Context, e *UserSetting) (*UserSetting, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserSettingRepo) FindByUUID(_ context.Context, id any, p ...string) (*UserSetting, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserSettingRepo) UpdateByUUID(id, data any) (*UserSetting, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
}
func (m *mockUserSettingRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockUserSettingRepo) FindByUserID(_ context.Context, userID int64) (*UserSetting, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserSettingRepo) UpdateByUserID(_ context.Context, userID int64, us *UserSetting) error {
	if m.updateByUserIDFn != nil {
		return m.updateByUserIDFn(userID, us)
	}
	return nil
}
func (m *mockUserSettingRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}

type mockTenantRepo struct {
	findSystemFn func() (*Tenant, error)
	mockBaseRepo[Tenant]
	findByUUIDFn func(any, ...string) (*Tenant, error)
}

// Defaults to the system tenant used by the membership-candidate lookup.
func (m *mockTenantRepo) FindSystem(_ context.Context) (*Tenant, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return &Tenant{TenantID: 1, IsSystem: true}, nil
}

func (m *mockTenantRepo) WithTx(_ *gorm.DB) TenantRepository { return m }
func (m *mockTenantRepo) FindByUUID(_ context.Context, id any, p ...string) (*Tenant, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}

type mockRoleRepo struct {
	mockBaseRepo[Role]
	findByUUIDFn            func(any, ...string) (*Role, error)
	findByNameAndTenantIDFn func(string, int64) (*Role, error)
	findPaginatedFn         func(RoleRepositoryGetFilter) (*PaginationResult[Role], error)
}

func (m *mockRoleRepo) WithTx(_ *gorm.DB) RoleRepository { return m }
func (m *mockRoleRepo) FindByUUID(_ context.Context, id any, p ...string) (*Role, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindByUUIDs(_ context.Context, uuids []string, p ...string) ([]Role, error) {
	results := make([]Role, 0, len(uuids))
	for _, id := range uuids {
		r, err := m.FindByUUID(context.Background(), id, p...)
		if err != nil {
			return nil, err
		}
		if r != nil {
			results = append(results, *r)
		}
	}
	return results, nil
}
func (m *mockRoleRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Role, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindPaginated(_ context.Context, f RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Role]{}, nil
}

type mockClientRepo struct {
	mockBaseRepo[Client]
	findByUUIDAndTenantIDFn             func(uuid.UUID, int64) (*Client, error)
	findByIDFn                          func(any, ...string) (*Client, error)
	findDefaultByTenantIDFn             func(int64) (*Client, error)
	findByClientIDAndIdentityProviderFn func(string, string) (*Client, error)
	findByIdentifierFn                  func(string) (*Client, error)
}

func (m *mockClientRepo) WithTx(_ *gorm.DB) ClientRepository { return m }
func (m *mockClientRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*Client, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockClientRepo) FindDefaultByTenantID(_ context.Context, tenantID int64) (*Client, error) {
	if m.findDefaultByTenantIDFn != nil {
		return m.findDefaultByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByClientIDAndIdentityProvider(_ context.Context, clientID, idpIdentifier string) (*Client, error) {
	if m.findByClientIDAndIdentityProviderFn != nil {
		return m.findByClientIDAndIdentityProviderFn(clientID, idpIdentifier)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByIdentifier(_ context.Context, identifier string) (*Client, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifier(tenantIdentifier string) (*Client, error) {
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifierAndName(tenantIdentifier, name string) (*Client, error) {
	return m.FindSystemByTenantIdentifier(tenantIdentifier)
}

func (m *mockClientRepo) FindByIDs(_ context.Context, ids []int64) ([]Client, error) {
	results := make([]Client, 0, len(ids))
	for _, id := range ids {
		c, err := m.FindByID(context.Background(), id)
		if err != nil {
			return nil, err
		}
		if c != nil {
			results = append(results, *c)
		}
	}
	return results, nil
}

type mockIdentityProviderRepo struct {
	mockBaseRepo[IdentityProvider]
	findByIDFn              func(any, ...string) (*IdentityProvider, error)
	findByIdentifierFn      func(string) (*IdentityProvider, error)
	findDefaultByTenantIDFn func(int64) (*IdentityProvider, error)
}

func (m *mockIdentityProviderRepo) WithTx(_ *gorm.DB) IdentityProviderRepository { return m }
func (m *mockIdentityProviderRepo) FindByID(_ context.Context, id any, preloads ...string) (*IdentityProvider, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, preloads...)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindByIdentifier(_ context.Context, identifier string) (*IdentityProvider, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindDefaultByTenantID(_ context.Context, tenantID int64) (*IdentityProvider, error) {
	if m.findDefaultByTenantIDFn != nil {
		return m.findDefaultByTenantIDFn(tenantID)
	}
	return &IdentityProvider{IdentityProviderID: 1}, nil
}

type mockUserIdentityRepo struct {
	findByTenantAndSubFn func(int64, string) (*UserIdentity, error)
	mockBaseRepo[UserIdentity]
	findByUserIDFn                func(int64) ([]UserIdentity, error)
	findUserIdentitiesPaginatedFn func(GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error)
	findByUserIDAndClientIDFn     func(int64, int64) (*UserIdentity, error)
	findByUserIDAndProviderFn     func(int64, string) (*UserIdentity, error)
	findByUserIDAndIDPIDFn        func(int64, int64) (*UserIdentity, error)
	findByIdentityProviderIDFn    func(int64) ([]UserIdentity, error)
	findByTenantProviderAndSubFn  func(int64, string, string) (*UserIdentity, error)
	deleteByUserIDFn              func(int64) error
	createFn                      func(*UserIdentity) (*UserIdentity, error)
}

func (m *mockUserIdentityRepo) WithTx(_ *gorm.DB) UserIdentityRepository { return m }
func (m *mockUserIdentityRepo) Create(_ context.Context, e *UserIdentity) (*UserIdentity, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserIdentityRepo) FindByUserID(_ context.Context, userID int64) ([]UserIdentity, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindUserIdentitiesPaginated(_ context.Context, f GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error) {
	if m.findUserIdentitiesPaginatedFn != nil {
		return m.findUserIdentitiesPaginatedFn(f)
	}
	return &PaginationResult[UserIdentity]{}, nil
}
func (m *mockUserIdentityRepo) FindByUserIDAndClientReachable(_ context.Context, userID, clientID int64) (*UserIdentity, error) {
	if m.findByUserIDAndClientIDFn != nil {
		return m.findByUserIDAndClientIDFn(userID, clientID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByUserIDAndProvider(_ context.Context, userID int64, provider string) (*UserIdentity, error) {
	if m.findByUserIDAndProviderFn != nil {
		return m.findByUserIDAndProviderFn(userID, provider)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByUserIDAndIdentityProviderID(_ context.Context, userID int64, idpID int64) (*UserIdentity, error) {
	if m.findByUserIDAndIDPIDFn != nil {
		return m.findByUserIDAndIDPIDFn(userID, idpID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByIdentityProviderID(_ context.Context, idpID int64) ([]UserIdentity, error) {
	if m.findByIdentityProviderIDFn != nil {
		return m.findByIdentityProviderIDFn(idpID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByTenantProviderAndSub(_ context.Context, tenantID int64, provider, sub string) (*UserIdentity, error) {
	if m.findByTenantProviderAndSubFn != nil {
		return m.findByTenantProviderAndSubFn(tenantID, provider, sub)
	}
	return nil, nil
}

func (m *mockUserIdentityRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}

type mockUserRoleRepo struct {
	mockBaseRepo[UserRole]
	findByUserIDFn             func(int64) ([]UserRole, error)
	findByUserIDAndRoleIDFn    func(int64, int64) (*UserRole, error)
	findDefaultRolesByUserIDFn func(int64) ([]UserRole, error)
	deleteByUserIDFn           func(int64) error
	deleteByUserIDAndRoleIDFn  func(int64, int64) error
	createFn                   func(*UserRole) (*UserRole, error)
}

func (m *mockUserRoleRepo) WithTx(_ *gorm.DB) UserRoleRepository { return m }
func (m *mockUserRoleRepo) Create(_ context.Context, e *UserRole) (*UserRole, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserRoleRepo) FindByUserID(_ context.Context, userID int64) ([]UserRole, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserRoleRepo) FindByUserIDAndRoleID(_ context.Context, userID, roleID int64) (*UserRole, error) {
	if m.findByUserIDAndRoleIDFn != nil {
		return m.findByUserIDAndRoleIDFn(userID, roleID)
	}
	return nil, nil
}
func (m *mockUserRoleRepo) FindDefaultRolesByUserID(_ context.Context, userID int64) ([]UserRole, error) {
	if m.findDefaultRolesByUserIDFn != nil {
		return m.findDefaultRolesByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserRoleRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}
func (m *mockUserRoleRepo) DeleteByUserIDAndRoleID(_ context.Context, userID, roleID int64) error {
	if m.deleteByUserIDAndRoleIDFn != nil {
		return m.deleteByUserIDAndRoleIDFn(userID, roleID)
	}
	return nil
}

type mockUserService struct {
	adminUnlinkIdentityFn      func(userUUID uuid.UUID, tenantID int64, identityUUID uuid.UUID, actorUserID int64, actorUserUUID uuid.UUID) error
	unlockUserFn               func(userUUID uuid.UUID, tenantID int64) error
	assertCanManageFn          func(uuid.UUID, int64, uuid.UUID) error
	listMembershipCandidatesFn func(*string, int, int) ([]MembershipCandidateDTO, int64, error)
	getFn                      func(UserServiceGetFilter) (*UserServiceGetResult, error)
	getByUUIDFn                func(uuid.UUID, int64) (*UserServiceDataResult, error)
	createFn                   func(string, *string, *string, string, string, datatypes.JSON, string, uuid.UUID) (*UserServiceDataResult, error)
	updateFn                   func(uuid.UUID, int64, string, *string, *string, string, datatypes.JSON, uuid.UUID) (*UserServiceDataResult, error)
	setStatusFn                func(uuid.UUID, int64, string, uuid.UUID) (*UserServiceDataResult, error)
	verifyEmailFn              func(uuid.UUID, int64) (*UserServiceDataResult, error)
	verifyPhoneFn              func(uuid.UUID, int64) (*UserServiceDataResult, error)
	completeAccountFn          func(uuid.UUID, int64) (*UserServiceDataResult, error)
	deleteByUUIDFn             func(uuid.UUID, int64, uuid.UUID) (*UserServiceDataResult, error)
	assignUserRolesFn          func(uuid.UUID, []uuid.UUID, int64) (*UserServiceDataResult, error)
	removeUserRoleFn           func(uuid.UUID, uuid.UUID, int64) (*UserServiceDataResult, error)
	getUserRolesFn             func(uuid.UUID, int64, GetUserRolesFilter) ([]RoleServiceDataResult, int64, error)
	getUserIdentitiesFn        func(uuid.UUID, int64, GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error)
	getUserIdentsFn            func(uuid.UUID, int64, GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error)
	findBySubAndClientIDFn     func(string, string) (*User, error)
	findByUserIDFn             func(int64) (*User, error)
	forcePasswordChangeFn      func(uuid.UUID, bool) error
	setPasswordFn              func(uuid.UUID, int64, string, bool, uuid.UUID) error
	adminLinkIdentityFn        func(uuid.UUID, int64, uuid.UUID, string, uuid.UUID) (*UserIdentityServiceDataResult, error)
	getUserMFAFn               func(uuid.UUID, int64) (*UserMFAResponseDTO, error)
	ensureUserInTenantFn       func(uuid.UUID, int64) (int64, error)
	grantRoleByNameFn          func(uuid.UUID, int64, string) error
	anonymizeUserFn            func(int64) error
}

// ListMembershipCandidates is exercised via the HTTP handler test, not here.
func (m *mockUserService) ListMembershipCandidates(_ context.Context, search *string, page, limit int) ([]MembershipCandidateDTO, int64, error) {
	if m.listMembershipCandidatesFn != nil {
		return m.listMembershipCandidatesFn(search, page, limit)
	}
	return nil, 0, nil
}

func (m *mockUserService) Get(_ context.Context, f UserServiceGetFilter) (*UserServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &UserServiceGetResult{}, nil
}
func (m *mockUserService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) Create(_ context.Context, username string, email *string, phone *string, password string, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(username, email, phone, password, status, metadata, tenantUUID, creatorUserUUID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) Update(_ context.Context, userUUID uuid.UUID, tenantID int64, username string, email *string, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(userUUID, tenantID, username, email, phone, status, metadata, updaterUserUUID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) SetStatus(_ context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	if m.setStatusFn != nil {
		return m.setStatusFn(userUUID, tenantID, status, updaterUserUUID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) VerifyEmail(_ context.Context, userUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	if m.verifyEmailFn != nil {
		return m.verifyEmailFn(userUUID, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) VerifyPhone(_ context.Context, userUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	if m.verifyPhoneFn != nil {
		return m.verifyPhoneFn(userUUID, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) CompleteAccount(_ context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	if m.completeAccountFn != nil {
		return m.completeAccountFn(userUUID, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) DeleteByUUID(_ context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(userUUID, tenantID, deleterUserUUID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) SetLogoutNotifier(LogoutNotifier) {}

func (m *mockUserService) AnonymizeUser(_ context.Context, userID int64) error {
	if m.anonymizeUserFn != nil {
		return m.anonymizeUserFn(userID)
	}
	return nil
}
func (m *mockUserService) AssignUserRoles(_ context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	if m.assignUserRolesFn != nil {
		return m.assignUserRolesFn(userUUID, roleUUIDs, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) RemoveUserRole(_ context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	if m.removeUserRoleFn != nil {
		return m.removeUserRoleFn(userUUID, roleUUID, tenantID)
	}
	return &UserServiceDataResult{}, nil
}
func (m *mockUserService) GetUserRoles(_ context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
	if m.getUserRolesFn != nil {
		return m.getUserRolesFn(userUUID, tenantID, filter)
	}
	return nil, 0, nil
}
func (m *mockUserService) GetUserIdentities(_ context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
	if m.getUserIdentitiesFn != nil {
		return m.getUserIdentitiesFn(userUUID, tenantID, filter)
	}
	if m.getUserIdentsFn != nil {
		return m.getUserIdentsFn(userUUID, tenantID, filter)
	}
	return nil, 0, nil
}
func (m *mockUserService) GetUserSessions(_ context.Context, _ uuid.UUID, _ int64) ([]*SessionDataResult, error) {
	return nil, nil
}
func (m *mockUserService) RevokeUserSession(_ context.Context, _ uuid.UUID, _ int64, _ uuid.UUID) error {
	return nil
}
func (m *mockUserService) RevokeAllUserSessions(_ context.Context, _ uuid.UUID, _ int64) error {
	return nil
}
func (m *mockUserService) AdminUnlinkIdentity(_ context.Context, userUUID uuid.UUID, tenantID int64, identityUUID uuid.UUID, actorUserID int64, actorUserUUID uuid.UUID) error {
	if m.adminUnlinkIdentityFn != nil {
		return m.adminUnlinkIdentityFn(userUUID, tenantID, identityUUID, actorUserID, actorUserUUID)
	}
	return nil
}
func (m *mockUserService) UnlockUser(_ context.Context, userUUID uuid.UUID, tenantID int64) error {
	if m.unlockUserFn != nil {
		return m.unlockUserFn(userUUID, tenantID)
	}
	return nil
}
func (m *mockUserService) AssertCanManage(_ context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error {
	if m.assertCanManageFn != nil {
		return m.assertCanManageFn(userUUID, tenantID, actorUserUUID)
	}
	return nil
}
func (m *mockUserService) FindBySubAndClientID(_ context.Context, sub string, clientID string) (*User, error) {
	if m.findBySubAndClientIDFn != nil {
		return m.findBySubAndClientIDFn(sub, clientID)
	}
	return nil, nil
}
func (m *mockUserService) FindClientByIdentifier(_ context.Context, identifier string) (*Client, error) {
	return nil, nil
}

func (m *mockUserService) FindByUserID(_ context.Context, userID int64) (*User, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserService) ForcePasswordChange(_ context.Context, userUUID uuid.UUID, tenantID int64, force bool, _ uuid.UUID) error {
	if m.forcePasswordChangeFn != nil {
		return m.forcePasswordChangeFn(userUUID, force)
	}
	return nil
}
func (m *mockUserService) SetPassword(_ context.Context, userUUID uuid.UUID, tenantID int64, newPassword string, temporary bool, actorUserUUID uuid.UUID) error {
	if m.setPasswordFn != nil {
		return m.setPasswordFn(userUUID, tenantID, newPassword, temporary, actorUserUUID)
	}
	return nil
}
func (m *mockUserService) AdminLinkIdentity(_ context.Context, userUUID uuid.UUID, tenantID int64, providerUUID uuid.UUID, sub string, actorUserUUID uuid.UUID) (*UserIdentityServiceDataResult, error) {
	if m.adminLinkIdentityFn != nil {
		return m.adminLinkIdentityFn(userUUID, tenantID, providerUUID, sub, actorUserUUID)
	}
	return &UserIdentityServiceDataResult{UserIdentityUUID: uuid.New(), Provider: "google", Sub: sub}, nil
}
func (m *mockUserService) GetUserMFA(_ context.Context, userUUID uuid.UUID, tenantID int64) (*UserMFAResponseDTO, error) {
	if m.getUserMFAFn != nil {
		return m.getUserMFAFn(userUUID, tenantID)
	}
	return &UserMFAResponseDTO{}, nil
}

func (m *mockUserService) EnsureUserInTenant(_ context.Context, userUUID uuid.UUID, tenantID int64) (int64, error) {
	if m.ensureUserInTenantFn != nil {
		return m.ensureUserInTenantFn(userUUID, tenantID)
	}
	return 0, nil
}

func (m *mockUserService) GrantRoleByName(_ context.Context, userUUID uuid.UUID, tenantID int64, roleName string) error {
	if m.grantRoleByNameFn != nil {
		return m.grantRoleByNameFn(userUUID, tenantID, roleName)
	}
	return nil
}

type mockIdentityUnlinker struct {
	adminUnlinkIdentityFn func(context.Context, int64, int64, uuid.UUID, string) error
}

func (m *mockIdentityUnlinker) AdminUnlinkIdentity(ctx context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error {
	if m.adminUnlinkIdentityFn != nil {
		return m.adminUnlinkIdentityFn(ctx, tenantID, actorUserID, userUUID, identityUUID)
	}
	return nil
}

type mockProfileService struct {
	// ops records the audit op of each write, in call order.
	ops                      []ProfileOp
	createOrUpdateFn         func(uuid.UUID, string, *string, *string, *string, *time.Time, *string, *string, *string, *string, *string, map[string]any) (*ProfileServiceDataResult, error)
	createOrUpdateSpecificFn func(uuid.UUID, uuid.UUID, string, *string, *string, *string, *time.Time, *string, *string, *string, *string, *string, map[string]any) (*ProfileServiceDataResult, error)
	getByUUIDFn              func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error)
	getByUserUUIDFn          func(uuid.UUID) (*ProfileServiceDataResult, error)
	getAllFn                 func(uuid.UUID, *string, *string, *string, int, int, string, string) (*ProfileServiceListResult, error)
	setDefaultFn             func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error)
	deleteByUUIDFn           func(uuid.UUID, uuid.UUID) (*ProfileServiceDataResult, error)
	setProfilePictureFn      func(uuid.UUID, int64, *ProfilePicture) (string, error)
	clearProfilePictureFn    func(uuid.UUID, int64) error
	getProfilePictureFn      func(uuid.UUID) (*ProfilePicture, error)
	getProfilePictureETagFn  func(uuid.UUID) (string, error)
	ensureProfileOwnedByFn   func(uuid.UUID, int64) error
	ensureProfileInTenantFn  func(uuid.UUID, int64) error
}

func (m *mockProfileService) CreateOrUpdateProfile(_ context.Context, userUUID uuid.UUID, firstName string, middleName, lastName, displayName *string, birthdate *time.Time, gender *string, email *string, timezone, language *string, profileURL *string, metadata map[string]any) (*ProfileServiceDataResult, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(userUUID, firstName, middleName, lastName, displayName, birthdate, gender, email, timezone, language, profileURL, metadata)
	}
	return &ProfileServiceDataResult{}, nil
}
func (m *mockProfileService) CreateOrUpdateSpecificProfile(_ context.Context, op ProfileOp, profileUUID uuid.UUID, userUUID uuid.UUID, firstName string, middleName, lastName, displayName *string, birthdate *time.Time, gender *string, email *string, timezone, language *string, profileURL *string, metadata map[string]any) (*ProfileServiceDataResult, error) {
	m.ops = append(m.ops, op)
	if m.createOrUpdateSpecificFn != nil {
		return m.createOrUpdateSpecificFn(profileUUID, userUUID, firstName, middleName, lastName, displayName, birthdate, gender, email, timezone, language, profileURL, metadata)
	}
	return &ProfileServiceDataResult{}, nil
}
func (m *mockProfileService) GetByUUID(_ context.Context, profileUUID uuid.UUID, userUUID uuid.UUID) (*ProfileServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(profileUUID, userUUID)
	}
	return &ProfileServiceDataResult{}, nil
}
func (m *mockProfileService) GetByUserUUID(_ context.Context, userUUID uuid.UUID) (*ProfileServiceDataResult, error) {
	if m.getByUserUUIDFn != nil {
		return m.getByUserUUIDFn(userUUID)
	}
	return nil, nil
}
func (m *mockProfileService) GetAll(_ context.Context, userUUID uuid.UUID, firstName, lastName, email *string, page, limit int, sortBy, sortOrder string) (*ProfileServiceListResult, error) {
	if m.getAllFn != nil {
		return m.getAllFn(userUUID, firstName, lastName, email, page, limit, sortBy, sortOrder)
	}
	return &ProfileServiceListResult{}, nil
}
func (m *mockProfileService) SetDefault(_ context.Context, profileUUID uuid.UUID, userUUID uuid.UUID) (*ProfileServiceDataResult, error) {
	if m.setDefaultFn != nil {
		return m.setDefaultFn(profileUUID, userUUID)
	}
	return &ProfileServiceDataResult{}, nil
}
func (m *mockProfileService) DeleteByUUID(_ context.Context, op ProfileOp, profileUUID uuid.UUID, userUUID uuid.UUID) (*ProfileServiceDataResult, error) {
	m.ops = append(m.ops, op)
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(profileUUID, userUUID)
	}
	return &ProfileServiceDataResult{}, nil
}

type mockUserSettingService struct {
	createOrUpdateFn            func(uuid.UUID, *string, *string, *string) (*UserSettingServiceDataResult, error)
	createOrUpdateUserSettingFn func(uuid.UUID, *string, *string, *string) (*UserSettingServiceDataResult, error)
	getByUUIDFn                 func(uuid.UUID, int64) (*UserSettingServiceDataResult, error)
	getByUserUUIDFn             func(uuid.UUID) (*UserSettingServiceDataResult, error)
	deleteByUUIDFn              func(uuid.UUID, int64) (*UserSettingServiceDataResult, error)
}

func (m *mockUserSettingService) CreateOrUpdateUserSetting(_ context.Context, userUUID uuid.UUID, timezone, preferredLanguage, locale *string) (*UserSettingServiceDataResult, error) {
	if m.createOrUpdateUserSettingFn != nil {
		return m.createOrUpdateUserSettingFn(userUUID, timezone, preferredLanguage, locale)
	}
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(userUUID, timezone, preferredLanguage, locale)
	}
	return &UserSettingServiceDataResult{}, nil
}
func (m *mockUserSettingService) GetByUUID(_ context.Context, userSettingUUID uuid.UUID, userID int64) (*UserSettingServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(userSettingUUID, userID)
	}
	return &UserSettingServiceDataResult{}, nil
}
func (m *mockUserSettingService) GetByUserUUID(_ context.Context, userUUID uuid.UUID) (*UserSettingServiceDataResult, error) {
	if m.getByUserUUIDFn != nil {
		return m.getByUserUUIDFn(userUUID)
	}
	return nil, nil
}
func (m *mockUserSettingService) DeleteByUUID(_ context.Context, userSettingUUID uuid.UUID, userID int64) (*UserSettingServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(userSettingUUID, userID)
	}
	return &UserSettingServiceDataResult{}, nil
}

type mockUserTokenRepo struct {
	mockBaseRepo[UserToken]
	findByUserIDFn              func(int64) ([]UserToken, error)
	findActiveTokensByUserIDFn  func(int64) ([]UserToken, error)
	findByUserIDAndTokenTypeFn  func(int64, string) ([]UserToken, error)
	revokeByUUIDFn              func(uuid.UUID) error
	revokeAllByUserIDFn         func(int64) error
	deleteByUserIDFn            func(int64) error
	deleteExpiredTokensFn       func(time.Time) error
	findActiveSessionsFn        func(int64) ([]UserToken, error)
	findActiveSessionByUUIDFn   func(int64, uuid.UUID) (*UserToken, error)
	countActiveSessionsFn       func(int64) (int64, error)
	touchSessionFn              func(int64, uuid.UUID, time.Time) error
	revokeSessionByUUIDFn       func(int64, uuid.UUID) error
	revokeAllSessionsByUserIDFn func(int64) error
	createFn                    func(*UserToken) (*UserToken, error)
	findLiveByTokenFn           func(tokenType, tokenHash string) (*UserToken, error)
	consumeByUUIDFn             func(uuid.UUID) (bool, error)
}

func (m *mockUserTokenRepo) FindLiveByToken(_ context.Context, tokenType, tokenHash string) (*UserToken, error) {
	if m.findLiveByTokenFn != nil {
		return m.findLiveByTokenFn(tokenType, tokenHash)
	}
	return nil, nil
}

func (m *mockUserTokenRepo) WithTx(_ *gorm.DB) UserTokenRepository { return m }
func (m *mockUserTokenRepo) Create(_ context.Context, e *UserToken) (*UserToken, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserTokenRepo) FindByUserID(_ context.Context, userID int64) ([]UserToken, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserTokenRepo) FindActiveTokensByUserID(_ context.Context, userID int64) ([]UserToken, error) {
	if m.findActiveTokensByUserIDFn != nil {
		return m.findActiveTokensByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserTokenRepo) FindByUserIDAndTokenType(_ context.Context, userID int64, tokenType string) ([]UserToken, error) {
	if m.findByUserIDAndTokenTypeFn != nil {
		return m.findByUserIDAndTokenTypeFn(userID, tokenType)
	}
	return nil, nil
}
func (m *mockUserTokenRepo) ConsumeByUUID(_ context.Context, id uuid.UUID) (bool, error) {
	if m.consumeByUUIDFn != nil {
		return m.consumeByUUIDFn(id)
	}
	return true, nil
}
func (m *mockUserTokenRepo) RevokeByUUID(_ context.Context, tokenUUID uuid.UUID) error {
	if m.revokeByUUIDFn != nil {
		return m.revokeByUUIDFn(tokenUUID)
	}
	return nil
}
func (m *mockUserTokenRepo) RevokeAllByUserID(_ context.Context, userID int64) error {
	if m.revokeAllByUserIDFn != nil {
		return m.revokeAllByUserIDFn(userID)
	}
	return nil
}
func (m *mockUserTokenRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}
func (m *mockUserTokenRepo) DeleteExpiredTokens(_ context.Context, before time.Time) error {
	if m.deleteExpiredTokensFn != nil {
		return m.deleteExpiredTokensFn(before)
	}
	return nil
}
func (m *mockUserTokenRepo) FindActiveSessions(_ context.Context, userID int64) ([]UserToken, error) {
	if m.findActiveSessionsFn != nil {
		return m.findActiveSessionsFn(userID)
	}
	return nil, nil
}
func (m *mockUserTokenRepo) FindActiveSessionByUUID(_ context.Context, userID int64, sessionUUID uuid.UUID) (*UserToken, error) {
	if m.findActiveSessionByUUIDFn != nil {
		return m.findActiveSessionByUUIDFn(userID, sessionUUID)
	}
	return nil, nil
}
func (m *mockUserTokenRepo) CountActiveSessions(_ context.Context, userID int64) (int64, error) {
	if m.countActiveSessionsFn != nil {
		return m.countActiveSessionsFn(userID)
	}
	return 0, nil
}
func (m *mockUserTokenRepo) TouchSession(_ context.Context, userID int64, sessionUUID uuid.UUID, now time.Time) error {
	if m.touchSessionFn != nil {
		return m.touchSessionFn(userID, sessionUUID, now)
	}
	return nil
}
func (m *mockUserTokenRepo) RevokeSessionByUUID(_ context.Context, userID int64, sessionUUID uuid.UUID) error {
	if m.revokeSessionByUUIDFn != nil {
		return m.revokeSessionByUUIDFn(userID, sessionUUID)
	}
	return nil
}
func (m *mockUserTokenRepo) RevokeAllSessionsByUserID(_ context.Context, userID int64) error {
	if m.revokeAllSessionsByUserIDFn != nil {
		return m.revokeAllSessionsByUserIDFn(userID)
	}
	return nil
}

type mockUserMFABackupCodeRepo struct {
	mockBaseRepo[UserMFABackupCode]
	createBulkFn         func([]*UserMFABackupCode) error
	findUnusedByUserIDFn func(int64) ([]UserMFABackupCode, error)
	markUsedFn           func(int64) error
	deleteAllByUserIDFn  func(int64) error
}

func (m *mockUserMFABackupCodeRepo) WithTx(_ *gorm.DB) UserMFABackupCodeRepository { return m }
func (m *mockUserMFABackupCodeRepo) CreateBulk(_ context.Context, codes []*UserMFABackupCode) error {
	if m.createBulkFn != nil {
		return m.createBulkFn(codes)
	}
	return nil
}
func (m *mockUserMFABackupCodeRepo) FindUnusedByUserID(_ context.Context, userID int64) ([]UserMFABackupCode, error) {
	if m.findUnusedByUserIDFn != nil {
		return m.findUnusedByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserMFABackupCodeRepo) MarkUsed(_ context.Context, id int64) error {
	if m.markUsedFn != nil {
		return m.markUsedFn(id)
	}
	return nil
}
func (m *mockUserMFABackupCodeRepo) DeleteAllByUserID(_ context.Context, userID int64) error {
	if m.deleteAllByUserIDFn != nil {
		return m.deleteAllByUserIDFn(userID)
	}
	return nil
}

// Defaults to an empty set, so the privilege-escalation guard fails CLOSED
// unless a test states what the actor holds.
// The fn names what the actor holds; the rows carry ID 0, which matches a
// granted row only when the test leaves its ID unset too.
func (m *mockUserRepo) EffectivePermissions(_ context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	if m.effectivePermissionNamesFn != nil {
		names, err := m.effectivePermissionNamesFn(userID, tenantID)
		return namedRefs(names), err
	}
	return nil, nil
}

func (m *mockUserRepo) IsTenantOwner(_ context.Context, userID, tenantID int64) (bool, error) {
	if m.isTenantOwnerFn != nil {
		return m.isTenantOwnerFn(userID, tenantID)
	}
	return false, nil
}

// Avatar handling. Inert defaults so a test that does not exercise pictures
// still satisfies ProfileService.

func (m *mockProfileService) SetProfilePicture(_ context.Context, profileUUID uuid.UUID, userID int64, picture *ProfilePicture) (string, error) {
	if m.setProfilePictureFn != nil {
		return m.setProfilePictureFn(profileUUID, userID, picture)
	}
	return ProfilePictureURL(profileUUID), nil
}

func (m *mockProfileService) ClearProfilePicture(_ context.Context, profileUUID uuid.UUID, userID int64) error {
	if m.clearProfilePictureFn != nil {
		return m.clearProfilePictureFn(profileUUID, userID)
	}
	return nil
}

func (m *mockProfileService) GetProfilePicture(_ context.Context, profileUUID uuid.UUID) (*ProfilePicture, error) {
	if m.getProfilePictureFn != nil {
		return m.getProfilePictureFn(profileUUID)
	}
	return nil, apperror.NewNotFound("profile picture")
}

func (m *mockProfileService) GetProfilePictureETag(_ context.Context, profileUUID uuid.UUID) (string, error) {
	if m.getProfilePictureETagFn != nil {
		return m.getProfilePictureETagFn(profileUUID)
	}
	return "", apperror.NewNotFound("profile picture")
}

func (m *mockProfileService) EnsureProfileInTenant(_ context.Context, profileUUID uuid.UUID, tenantID int64) error {
	if m.ensureProfileInTenantFn != nil {
		return m.ensureProfileInTenantFn(profileUUID, tenantID)
	}
	return nil
}

func (m *mockProfileService) EnsureProfileOwnedBy(_ context.Context, profileUUID uuid.UUID, userID int64) error {
	if m.ensureProfileOwnedByFn != nil {
		return m.ensureProfileOwnedByFn(profileUUID, userID)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Mock: AccessTokenMinter
// ---------------------------------------------------------------------------

// mockAccessTokenMinter delegates to the real minter unless mintFn is set.
type mockAccessTokenMinter struct {
	mintFn func(context.Context, jwt.AccessTokenRequest) (string, error)
}

func (m *mockAccessTokenMinter) MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error) {
	if m.mintFn != nil {
		return m.mintFn(ctx, req)
	}
	return jwt.Minter{}.MintAccessToken(ctx, req)
}

// namedRefs turns the names a test says the actor holds into rows with ID 0.
func namedRefs(names []string) []shared.PermissionRef {
	refs := make([]shared.PermissionRef, len(names))
	for i, n := range names {
		refs[i] = shared.PermissionRef{Name: n}
	}
	return refs
}

// captureAuditLogger records the serialized change payloads so a test can assert
// what does — and does not — reach the management audit log.
type captureAuditLogger struct {
	changes []string
	entries []auditlog.LogEntry
}

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.changes = append(c.changes, e.Changes)
	c.entries = append(c.entries, e)
	return nil
}

// discardAudit is a required recorder whose rows nobody reads.
func discardAudit() *auditlog.Recorder {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{})
	if err != nil {
		panic(err)
	}
	return rec
}

// testAudit is a service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l)
	require.NoError(t, err)
	return rec, l
}

// mockEventService records every integration event the service emits and
// answers with emitFn (nil returns the event, as a gate-open emit does).
type mockEventService struct {
	emitFn  func(*event.IntegrationEvent) (*event.IntegrationEvent, error)
	emitted []string
}

func (m *mockEventService) Emit(_ context.Context, e *event.IntegrationEvent) (*event.IntegrationEvent, error) {
	m.emitted = append(m.emitted, e.EventType)
	if m.emitFn != nil {
		return m.emitFn(e)
	}
	return e, nil
}
