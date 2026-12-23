//lint:file-ignore U1000 pre-existing mock fields
package setup

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	errValidation = apperror.NewValidation("validation error")
)

func strPtr(v string) *string { return &v }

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

type mockSetupService struct {
	getSetupStatusFn         func() (*SetupStatusResponseDTO, error)
	createTenantFn           func(req CreateTenantRequestDTO) (*CreateTenantResponseDTO, error)
	createAdminFn            func(req CreateAdminRequestDTO) (*CreateAdminResponseDTO, error)
	registerControlServiceFn func(req RegisterControlServiceRequestDTO) (*RegisterControlServiceResponseDTO, error)
	completeSetupFn          func() (*CompleteSetupResponseDTO, error)
	ensureControlClientFn    func(EnsureControlClientRequestDTO) (*EnsureControlClientResponseDTO, error)
	ensureResourceAPIFn      func(EnsureResourceAPIRequestDTO) (*EnsureResourceAPIResponseDTO, error)
	ensureRoleFn             func(EnsureRoleRequestDTO) (*EnsureRoleResponseDTO, error)
	ensureConsoleClientFn    func(EnsureConsoleClientRequestDTO) (*EnsureConsoleClientResponseDTO, error)
}

func (m *mockSetupService) GetSetupStatus(_ context.Context) (*SetupStatusResponseDTO, error) {
	if m.getSetupStatusFn != nil {
		return m.getSetupStatusFn()
	}
	return &SetupStatusResponseDTO{}, nil
}
func (m *mockSetupService) CreateTenant(_ context.Context, req CreateTenantRequestDTO) (*CreateTenantResponseDTO, error) {
	if m.createTenantFn != nil {
		return m.createTenantFn(req)
	}
	return &CreateTenantResponseDTO{}, nil
}
func (m *mockSetupService) CreateAdmin(_ context.Context, req CreateAdminRequestDTO) (*CreateAdminResponseDTO, error) {
	if m.createAdminFn != nil {
		return m.createAdminFn(req)
	}
	return &CreateAdminResponseDTO{}, nil
}
func (m *mockSetupService) RegisterControlService(_ context.Context, req RegisterControlServiceRequestDTO) (*RegisterControlServiceResponseDTO, error) {
	if m.registerControlServiceFn != nil {
		return m.registerControlServiceFn(req)
	}
	return &RegisterControlServiceResponseDTO{}, nil
}
func (m *mockSetupService) CompleteSetup(_ context.Context) (*CompleteSetupResponseDTO, error) {
	if m.completeSetupFn != nil {
		return m.completeSetupFn()
	}
	return &CompleteSetupResponseDTO{}, nil
}

type mockServiceRepo struct {
	mockBaseRepo[Service]
	findByNameAndTenantIDFn func(string, int64) (*Service, error)
	createOrUpdateFn        func(*Service) (*Service, error)
}

func (m *mockServiceRepo) FindNameByID(context.Context, int64, int64) (string, error) {
	return "", nil
}
func (m *mockServiceRepo) FindByName(_ context.Context, _ string) (*Service, error) { return nil, nil }
func (m *mockServiceRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Service, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockServiceRepo) FindByTenantID(context.Context, int64) ([]Service, error) { return nil, nil }
func (m *mockServiceRepo) FindPaginated(context.Context, ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	return &PaginationResult[Service]{}, nil
}
func (m *mockServiceRepo) FindServicesByPolicyUUID(context.Context, uuid.UUID, ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	return &PaginationResult[Service]{}, nil
}
func (m *mockServiceRepo) SetStatusByUUID(context.Context, uuid.UUID, int64, string) error {
	return nil
}
func (m *mockServiceRepo) CountPoliciesByServiceID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (m *mockServiceRepo) CountPoliciesByServiceIDs(context.Context, []int64) (map[int64]int64, error) {
	return map[int64]int64{}, nil
}
func (m *mockServiceRepo) CreateOrUpdate(_ context.Context, service *Service) (*Service, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(service)
	}
	if service.ServiceID == 0 {
		service.ServiceID = 77
	}
	return service, nil
}

type mockPolicyRepo struct {
	mockBaseRepo[Policy]
	findByNameAndVersionFn func(string, string, int64) (*Policy, error)
	// created captures the policy setup builds when none exists, which is what
	// replaced the seeded row.
	created *Policy
}

func (m *mockPolicyRepo) Create(_ context.Context, policy *Policy) (*Policy, error) {
	m.created = policy
	if policy.PolicyID == 0 {
		policy.PolicyID = 88
	}
	return policy, nil
}

func (m *mockPolicyRepo) FindByUUIDAndTenantID(context.Context, uuid.UUID, int64) (*Policy, error) {
	return nil, nil
}
func (m *mockPolicyRepo) FindByName(context.Context, string, int64) (*Policy, error) { return nil, nil }
func (m *mockPolicyRepo) FindByNameAndVersion(_ context.Context, name string, version string, tenantID int64) (*Policy, error) {
	if m.findByNameAndVersionFn != nil {
		return m.findByNameAndVersionFn(name, version, tenantID)
	}
	return &Policy{PolicyID: 88, PolicyUUID: uuid.New(), TenantID: tenantID, Name: name, Version: version}, nil
}
func (m *mockPolicyRepo) FindPaginated(context.Context, PolicyRepositoryGetFilter) (*PaginationResult[Policy], error) {
	return &PaginationResult[Policy]{}, nil
}
func (m *mockPolicyRepo) SetStatusByUUID(context.Context, uuid.UUID, int64, string) error { return nil }
func (m *mockPolicyRepo) SetSystemStatusByUUID(uuid.UUID, int64, bool) error              { return nil }
func (m *mockPolicyRepo) DeleteByUUIDAndTenantID(context.Context, uuid.UUID, int64) error { return nil }

type mockServicePolicyRepo struct {
	mockBaseRepo[ServicePolicy]
	findByServiceAndPolicyFn func(int64, int64) (*ServicePolicy, error)
	createFn                 func(*ServicePolicy) (*ServicePolicy, error)
}

func (m *mockServicePolicyRepo) FindPaginated(context.Context, ServicePolicyRepositoryGetFilter) (*PaginationResult[ServicePolicy], error) {
	return &PaginationResult[ServicePolicy]{}, nil
}
func (m *mockServicePolicyRepo) FindByServiceAndPolicy(_ context.Context, serviceID int64, policyID int64) (*ServicePolicy, error) {
	if m.findByServiceAndPolicyFn != nil {
		return m.findByServiceAndPolicyFn(serviceID, policyID)
	}
	return nil, nil
}
func (m *mockServicePolicyRepo) DeleteByServiceAndPolicy(context.Context, int64, int64) error {
	return nil
}
func (m *mockServicePolicyRepo) FindPoliciesByServiceID(context.Context, int64) ([]Policy, error) {
	return nil, nil
}
func (m *mockServicePolicyRepo) FindPolicyDocumentsByServiceID(context.Context, int64) ([][]byte, error) {
	return nil, nil
}
func (m *mockServicePolicyRepo) Create(_ context.Context, policy *ServicePolicy) (*ServicePolicy, error) {
	if m.createFn != nil {
		return m.createFn(policy)
	}
	return policy, nil
}

type mockTenantRepo struct {
	mockBaseRepo[Tenant]
	findAllFn          func(...string) ([]Tenant, error)
	findByUUIDFn       func(any, ...string) (*Tenant, error)
	findByNameFn       func(string) (*Tenant, error)
	findByIdentifierFn func(string) (*Tenant, error)
	findSystemFn       func() (*Tenant, error)
	findPaginatedFn    func(tenant.TenantRepositoryGetFilter) (*PaginationResult[Tenant], error)
	setStatusByUUIDFn  func(uuid.UUID, string) error
	createFn           func(*Tenant) (*Tenant, error)
	createOrUpdateFn   func(*Tenant) (*Tenant, error)
}

// AnyExists follows findAllFn so the existing setup cases drive both.
func (m *mockTenantRepo) AnyExists(_ context.Context) (bool, error) {
	tenants, err := m.FindAll(context.Background())
	return len(tenants) > 0, err
}
func (m *mockTenantRepo) FindAll(_ context.Context, p ...string) ([]Tenant, error) {
	if m.findAllFn != nil {
		return m.findAllFn(p...)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindByUUID(_ context.Context, id any, p ...string) (*Tenant, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindByName(_ context.Context, name string) (*Tenant, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindByIdentifier(identifier string) (*Tenant, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindSystem(_ context.Context) (*Tenant, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return nil, nil
}
func (m *mockTenantRepo) FindPaginated(_ context.Context, f tenant.TenantRepositoryGetFilter) (*PaginationResult[Tenant], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Tenant]{}, nil
}
func (m *mockTenantRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, status)
	}
	return nil
}
func (m *mockTenantRepo) PolicyReferencesSlug(context.Context, string) (bool, error) {
	return false, nil
}
func (m *mockTenantRepo) ReleaseSlug(context.Context, string, int64) error { return nil }
func (m *mockTenantRepo) SlugReservedForOther(context.Context, string, int64, time.Time) (bool, error) {
	return false, nil
}
func (m *mockTenantRepo) Create(_ context.Context, e *Tenant) (*Tenant, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockTenantRepo) CreateOrUpdate(_ context.Context, e *Tenant) (*Tenant, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}

func (m *mockTenantRepo) DeleteCascade(_ context.Context, _ int64, _ []any) error {
	return nil
}

type mockUserRepo struct {
	effectivePermissionNamesFn func(int64, int64) ([]string, error)
	mockBaseRepo[User]
	findByUUIDFn             func(any, ...string) (*User, error)
	findByUsernameFn         func(string) (*User, error)
	findByEmailFn            func(string) (*User, error)
	findByEmailAndTenantIDFn func(string, int64) (*User, error)
	findByPhoneFn            func(string) (*User, error)
	findSuperAdminFn         func() (*User, error)
	findRolesFn              func(int64) ([]user.Role, error)
	findBySubAndClientIDFn   func(string, string) (*User, error)
	findPaginatedFn          func(user.UserRepositoryGetFilter) (*PaginationResult[User], error)
	setEmailVerifiedFn       func(uuid.UUID, bool) error
	setStatusFn              func(uuid.UUID, string) error
	setForcePasswordChangeFn func(uuid.UUID, bool) error
	clearEmailChangeFn       func(uuid.UUID) error
	updateEmailFn            func(uuid.UUID, string) error
	updateUsernameFn         func(uuid.UUID, string) error
	createFn                 func(*User) (*User, error)
	updateByUUIDFn           func(any, any) (*User, error)
}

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
func (m *mockUserRepo) UpdateByUUID(_ context.Context, id, data any) (*User, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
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
func (m *mockUserRepo) FindByUUIDIncludingDeleted(context.Context, uuid.UUID) (*User, error) {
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
func (m *mockUserRepo) FindRoles(_ context.Context, userID int64) ([]user.Role, error) {
	if m.findRolesFn != nil {
		return m.findRolesFn(userID)
	}
	return nil, nil
}
func (m *mockUserRepo) FindRolesPaginated(_ context.Context, _ user.GetUserRolesFilter) (*PaginationResult[user.Role], error) {
	return &PaginationResult[user.Role]{}, nil
}
func (m *mockUserRepo) FindBySubAndClientID(_ context.Context, sub, clientID string) (*User, error) {
	if m.findBySubAndClientIDFn != nil {
		return m.findBySubAndClientIDFn(sub, clientID)
	}
	return nil, nil
}
func (m *mockUserRepo) FindPaginated(_ context.Context, f user.UserRepositoryGetFilter) (*PaginationResult[User], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[User]{}, nil
}
func (m *mockUserRepo) SetEmailVerified(_ context.Context, userUUID uuid.UUID, verified bool) error {
	if m.setEmailVerifiedFn != nil {
		return m.setEmailVerifiedFn(userUUID, verified)
	}
	return nil
}
func (m *mockUserRepo) SetStatus(_ context.Context, userUUID uuid.UUID, status string) error {
	if m.setStatusFn != nil {
		return m.setStatusFn(userUUID, status)
	}
	return nil
}
func (m *mockUserRepo) SetForcePasswordChange(_ context.Context, userUUID uuid.UUID, force bool) error {
	if m.setForcePasswordChangeFn != nil {
		return m.setForcePasswordChangeFn(userUUID, force)
	}
	return nil
}
func (m *mockUserRepo) ClearEmailChange(userUUID uuid.UUID) error {
	if m.clearEmailChangeFn != nil {
		return m.clearEmailChangeFn(userUUID)
	}
	return nil
}
func (m *mockUserRepo) UpdateEmail(_ context.Context, userUUID uuid.UUID, email string) error {
	if m.updateEmailFn != nil {
		return m.updateEmailFn(userUUID, email)
	}
	return nil
}
func (m *mockUserRepo) UpdateUsername(_ context.Context, userUUID uuid.UUID, username string) error {
	if m.updateUsernameFn != nil {
		return m.updateUsernameFn(userUUID, username)
	}
	return nil
}

type mockProfileRepo struct {
	mockBaseRepo[Profile]
	findByUserIDFn         func(int64) (*Profile, error)
	findDefaultByUserIDFn  func(int64) (*Profile, error)
	findAllByUserIDFn      func(user.ProfileRepositoryGetFilter) (*PaginationResult[Profile], error)
	updateByUserIDFn       func(int64, *Profile) error
	deleteByUserIDFn       func(int64) error
	unsetDefaultProfilesFn func(int64) error
	createFn               func(*Profile) (*Profile, error)
}

func (m *mockProfileRepo) Create(_ context.Context, e *Profile) (*Profile, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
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
func (m *mockProfileRepo) FindAllByUserID(_ context.Context, f user.ProfileRepositoryGetFilter) (*PaginationResult[Profile], error) {
	if m.findAllByUserIDFn != nil {
		return m.findAllByUserIDFn(f)
	}
	return &PaginationResult[Profile]{}, nil
}
func (m *mockProfileRepo) UpdateByUserID(_ context.Context, userID int64, updatedProfile *Profile) error {
	if m.updateByUserIDFn != nil {
		return m.updateByUserIDFn(userID, updatedProfile)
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
	return nil
}

type mockClientRepo struct {
	existsByIdentifierFn func(string) (bool, error)
	mockBaseRepo[Client]
	findByUUIDFn                        func(any, ...string) (*Client, error)
	findByUUIDAndTenantIDFn             func(uuid.UUID, int64) (*Client, error)
	findByNameAndIdentityProviderFn     func(string, int64, int64) (*Client, error)
	findByNameAndTenantIDFn             func(string, int64) (*Client, error)
	findByClientIDFn                    func(string, int64) (*Client, error)
	findAllByTenantIDFn                 func(int64) ([]Client, error)
	findSystemFn                        func() (*Client, error)
	findDefaultByTenantIDFn             func(int64) (*Client, error)
	findPaginatedFn                     func(client.ClientRepositoryGetFilter) (*PaginationResult[Client], error)
	setStatusByUUIDFn                   func(uuid.UUID, int64, string) error
	findByClientIDAndIdentityProviderFn func(string, string) (*Client, error)
	deleteByUUIDAndTenantIDFn           func(uuid.UUID, int64) error
}

// ExistsByIdentifier backs the client-identifier collision retry; setup never
// exercises it, so the default reports "free".
func (m *mockClientRepo) ExistsByIdentifier(_ context.Context, identifier string) (bool, error) {
	if m.existsByIdentifierFn != nil {
		return m.existsByIdentifierFn(identifier)
	}
	return false, nil
}
func (m *mockClientRepo) FindByUUID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByUUIDAndTenantIDForUpdate(ctx context.Context, id uuid.UUID, tenantID int64) (*Client, error) {
	return m.FindByUUIDAndTenantID(ctx, id, tenantID)
}
func (m *mockClientRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*Client, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByNameAndIdentityProvider(_ context.Context, name string, identityProviderID int64, tenantID int64) (*Client, error) {
	if m.findByNameAndIdentityProviderFn != nil {
		return m.findByNameAndIdentityProviderFn(name, identityProviderID, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Client, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByClientID(_ context.Context, clientID string, tenantID int64) (*Client, error) {
	if m.findByClientIDFn != nil {
		return m.findByClientIDFn(clientID, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByIDsAndTenantID(context.Context, []int64, int64) ([]Client, error) {
	return nil, nil
}
func (m *mockClientRepo) FindAllByTenantID(_ context.Context, tenantID int64) ([]Client, error) {
	if m.findAllByTenantIDFn != nil {
		return m.findAllByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindSystem(_ context.Context) (*Client, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return nil, nil
}
func (m *mockClientRepo) FindDefaultByTenantID(_ context.Context, tenantID int64) (*Client, error) {
	if m.findDefaultByTenantIDFn != nil {
		return m.findDefaultByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindPaginated(_ context.Context, f client.ClientRepositoryGetFilter) (*PaginationResult[Client], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Client]{}, nil
}
func (m *mockClientRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return nil
}
func (m *mockClientRepo) FindByClientIDAndIdentityProvider(_ context.Context, clientID, identityProviderIdentifier string) (*Client, error) {
	if m.findByClientIDAndIdentityProviderFn != nil {
		return m.findByClientIDAndIdentityProviderFn(clientID, identityProviderIdentifier)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByIdentifier(_ context.Context, identifier string) (*Client, error) {
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifier(_ context.Context, tenantIdentifier string) (*Client, error) {
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error) {
	return m.FindSystemByTenantIdentifier(ctx, tenantIdentifier)
}
func (m *mockClientRepo) DeleteByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil
}

type mockRoleRepo struct {
	mockBaseRepo[Role]
	findByNameAndTenantIDFn      func(string, int64) (*Role, error)
	findAllByTenantIDFn          func(int64) ([]Role, error)
	findPaginatedFn              func(RoleRepositoryGetFilter) (*PaginationResult[Role], error)
	setStatusByUUIDFn            func(uuid.UUID, string) error
	setDefaultStatusByUUIDFn     func(uuid.UUID, bool) error
	setSystemStatusByUUIDFn      func(uuid.UUID, bool) error
	findRegisteredRoleForSetupFn func(int64) (*Role, error)
	findSuperAdminRoleForSetupFn func(int64) (*Role, error)
}

func (m *mockRoleRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Role, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindByUUIDAndTenantID(_ context.Context, roleUUID uuid.UUID, tenantID int64) (*Role, error) {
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
func (m *mockRoleRepo) GetPermissionsByRoleUUID(context.Context, iam.RoleRepositoryGetPermissionsFilter) (*PaginationResult[iam.Permission], error) {
	return &PaginationResult[iam.Permission]{}, nil
}
func (m *mockRoleRepo) SetStatusByUUID(id uuid.UUID, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, status)
	}
	return nil
}
func (m *mockRoleRepo) SetDefaultStatusByUUID(id uuid.UUID, isDefault bool) error {
	if m.setDefaultStatusByUUIDFn != nil {
		return m.setDefaultStatusByUUIDFn(id, isDefault)
	}
	return nil
}
func (m *mockRoleRepo) SetSystemStatusByUUID(id uuid.UUID, isSystem bool) error {
	if m.setSystemStatusByUUIDFn != nil {
		return m.setSystemStatusByUUIDFn(id, isSystem)
	}
	return nil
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

type mockUserRoleRepo struct {
	mockBaseRepo[UserRole]
	findByUserIDFn             func(int64) ([]UserRole, error)
	findByUserIDAndRoleIDFn    func(int64, int64) (*UserRole, error)
	findDefaultRolesByUserIDFn func(int64) ([]UserRole, error)
	deleteByUserIDFn           func(int64) error
	deleteByUserIDAndRoleIDFn  func(int64, int64) error
	createFn                   func(*UserRole) (*UserRole, error)
}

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

type mockUserIdentityRepo struct {
	//lint:file-ignore U1000 pre-existing mock fields
	findByTenantAndSubFn func(int64, string) (*UserIdentity, error)
	mockBaseRepo[UserIdentity]
	findByUserIDFn                      func(int64) ([]UserIdentity, error)
	findByUserIDAndClientIDFn           func(int64, int64) (*UserIdentity, error)
	findByProviderAndSubFn              func(string, string) (*UserIdentity, error)
	findByUserIDAndProviderFn           func(int64, string) (*UserIdentity, error)
	findByUserIDAndIdentityProviderIDFn func(int64, int64) (*UserIdentity, error)
	findByIdentityProviderIDFn          func(int64) ([]UserIdentity, error)
	deleteByUserIDFn                    func(int64) error
	createFn                            func(*UserIdentity) (*UserIdentity, error)
}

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
func (m *mockUserIdentityRepo) FindUserIdentitiesPaginated(_ context.Context, _ user.GetUserIdentitiesFilter) (*PaginationResult[user.UserIdentity], error) {
	return &PaginationResult[user.UserIdentity]{}, nil
}
func (m *mockUserIdentityRepo) FindByUserIDAndClientReachable(_ context.Context, userID, clientID int64) (*UserIdentity, error) {
	if m.findByUserIDAndClientIDFn != nil {
		return m.findByUserIDAndClientIDFn(userID, clientID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByProviderAndSub(provider, sub string) (*UserIdentity, error) {
	if m.findByProviderAndSubFn != nil {
		return m.findByProviderAndSubFn(provider, sub)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByUserIDAndProvider(_ context.Context, userID int64, provider string) (*UserIdentity, error) {
	if m.findByUserIDAndProviderFn != nil {
		return m.findByUserIDAndProviderFn(userID, provider)
	}
	return nil, nil
}

// FindByUserIDAndIdentityProviderID disambiguates two identities that share a
// provider slug (the built-in "maintainerd" vs a federated one) by IdP id.
func (m *mockUserIdentityRepo) FindByUserIDAndIdentityProviderID(_ context.Context, userID, idpID int64) (*UserIdentity, error) {
	if m.findByUserIDAndIdentityProviderIDFn != nil {
		return m.findByUserIDAndIdentityProviderIDFn(userID, idpID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByIdentityProviderID(_ context.Context, idpID int64) ([]UserIdentity, error) {
	if m.findByIdentityProviderIDFn != nil {
		return m.findByIdentityProviderIDFn(idpID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) DeleteByUserID(_ context.Context, userID int64) error {
	if m.deleteByUserIDFn != nil {
		return m.deleteByUserIDFn(userID)
	}
	return nil
}
func (m *mockUserIdentityRepo) FindByTenantProviderAndSub(_ context.Context, tenantID int64, provider, sub string) (*UserIdentity, error) {
	return nil, nil
}

type mockTenantMemberRepo struct {
	mockBaseRepo[TenantMember]
	findByTenantMemberUUIDFn func(uuid.UUID) (*TenantMember, error)
	findByTenantAndUserFn    func(int64, int64) (*TenantMember, error)
	findByTenantFn           func(tenant.TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error)
	findAllByUserFn          func(int64) ([]TenantMember, error)
	findOwnerByTenantIDFn    func(int64) (*TenantMember, error)
	createFn                 func(*TenantMember) (*TenantMember, error)
}

func (m *mockTenantMemberRepo) Create(_ context.Context, e *TenantMember) (*TenantMember, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockTenantMemberRepo) FindByTenantMemberUUID(_ context.Context, id uuid.UUID) (*TenantMember, error) {
	if m.findByTenantMemberUUIDFn != nil {
		return m.findByTenantMemberUUIDFn(id)
	}
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByTenantAndUser(_ context.Context, tenantID int64, userID int64) (*TenantMember, error) {
	if m.findByTenantAndUserFn != nil {
		return m.findByTenantAndUserFn(tenantID, userID)
	}
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByTenant(_ context.Context, filter tenant.TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
	if m.findByTenantFn != nil {
		return m.findByTenantFn(filter)
	}
	return &PaginationResult[TenantMember]{}, nil
}
func (m *mockTenantMemberRepo) FindAllByUser(_ context.Context, userID int64) ([]TenantMember, error) {
	if m.findAllByUserFn != nil {
		return m.findAllByUserFn(userID)
	}
	return nil, nil
}

func (m *mockTenantMemberRepo) FindOwnerByTenantID(_ context.Context, tenantID int64) (*TenantMember, error) {
	if m.findOwnerByTenantIDFn != nil {
		return m.findOwnerByTenantIDFn(tenantID)
	}
	return nil, nil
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
	return false, nil
}

// The orchestrator-provisioning RPCs. Default to a zero response so a test that
// does not exercise them still satisfies the SetupService interface.

func (m *mockSetupService) EnsureControlClient(_ context.Context, req EnsureControlClientRequestDTO) (*EnsureControlClientResponseDTO, error) {
	if m.ensureControlClientFn != nil {
		return m.ensureControlClientFn(req)
	}
	return &EnsureControlClientResponseDTO{}, nil
}

func (m *mockSetupService) EnsureResourceAPI(_ context.Context, req EnsureResourceAPIRequestDTO) (*EnsureResourceAPIResponseDTO, error) {
	if m.ensureResourceAPIFn != nil {
		return m.ensureResourceAPIFn(req)
	}
	return &EnsureResourceAPIResponseDTO{}, nil
}

func (m *mockSetupService) EnsureRole(_ context.Context, req EnsureRoleRequestDTO) (*EnsureRoleResponseDTO, error) {
	if m.ensureRoleFn != nil {
		return m.ensureRoleFn(req)
	}
	return &EnsureRoleResponseDTO{}, nil
}

func (m *mockSetupService) EnsureConsoleClient(_ context.Context, req EnsureConsoleClientRequestDTO) (*EnsureConsoleClientResponseDTO, error) {
	if m.ensureConsoleClientFn != nil {
		return m.ensureConsoleClientFn(req)
	}
	return &EnsureConsoleClientResponseDTO{}, nil
}

// Repos the orchestrator-provisioning RPCs need. They return empty results, so a
// test using them exercises validation and control flow rather than persistence.

type mockAPIRepo struct{ mockBaseRepo[API] }

func (m *mockAPIRepo) FindByUUIDAndTenantID(context.Context, uuid.UUID, int64) (*API, error) {
	return nil, nil
}
func (m *mockAPIRepo) FindByName(context.Context, string, int64) (*API, error)         { return nil, nil }
func (m *mockAPIRepo) FindByIdentifier(context.Context, string) (*API, error)          { return nil, nil }
func (m *mockAPIRepo) SetStatusByUUID(context.Context, uuid.UUID, int64, string) error { return nil }
func (m *mockAPIRepo) CountByServiceID(context.Context, int64, int64) (int64, error)   { return 0, nil }
func (m *mockAPIRepo) CountByServiceIDs(context.Context, []int64, int64) (map[int64]int64, error) {
	return map[int64]int64{}, nil
}
func (m *mockAPIRepo) DeleteByUUIDAndTenantID(context.Context, uuid.UUID, int64) error { return nil }
func (m *mockAPIRepo) CountPermissionNameCollisions(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (m *mockAPIRepo) FindPaginated(context.Context, APIRepositoryGetFilter) (*PaginationResult[API], error) {
	return &PaginationResult[API]{}, nil
}

type mockPermissionRepo struct {
	mockBaseRepo[Permission]
	findByNameFn             func(string, int64) (*Permission, error)
	findByNameAndServiceIDFn func(string, int64, int64) (*Permission, error)
}

func (m *mockPermissionRepo) FindByUUIDAndTenantID(context.Context, uuid.UUID, int64) (*Permission, error) {
	return nil, nil
}
func (m *mockPermissionRepo) FindByUUIDsAndTenantID(context.Context, []string, int64) ([]Permission, error) {
	return nil, nil
}
func (m *mockPermissionRepo) FindByName(_ context.Context, name string, tenantID int64) (*Permission, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockPermissionRepo) FindByNameAndServiceID(_ context.Context, name string, tenantID, serviceID int64) (*Permission, error) {
	if m.findByNameAndServiceIDFn != nil {
		return m.findByNameAndServiceIDFn(name, tenantID, serviceID)
	}
	return nil, nil
}
func (m *mockPermissionRepo) DeleteByUUIDAndTenantID(context.Context, uuid.UUID, int64) error {
	return nil
}
func (m *mockPermissionRepo) FindPaginated(context.Context, PermissionRepositoryGetFilter) (*PaginationResult[Permission], error) {
	return &PaginationResult[Permission]{}, nil
}

type mockRolePermissionRepo struct{ mockBaseRepo[RolePermission] }

func (m *mockRolePermissionRepo) Assign(_ context.Context, rp *RolePermission) (*RolePermission, error) {
	return rp, nil
}
func (m *mockRolePermissionRepo) FindByRoleAndPermission(context.Context, int64, int64) (*RolePermission, error) {
	return nil, nil
}
func (m *mockRolePermissionRepo) FindAllByRoleID(context.Context, int64) ([]RolePermission, error) {
	return nil, nil
}
func (m *mockRolePermissionRepo) FindAllByPermissionID(context.Context, int64) ([]RolePermission, error) {
	return nil, nil
}
func (m *mockRolePermissionRepo) RemoveByRoleAndPermission(context.Context, int64, int64) error {
	return nil
}
func (m *mockRolePermissionRepo) SetDefaultStatusByUUID(context.Context, uuid.UUID, bool) error {
	return nil
}

type mockClientURIRepo struct{ mockBaseRepo[ClientURI] }

func (m *mockClientURIRepo) FindByUUIDAndTenantID(context.Context, string, int64) (*ClientURI, error) {
	return nil, nil
}
func (m *mockClientURIRepo) FindByURIAndType(context.Context, string, string, int64, int64) (*ClientURI, error) {
	return nil, nil
}
func (m *mockClientURIRepo) FindByClientIDAndType(context.Context, int64, string, int64) ([]ClientURI, error) {
	return nil, nil
}
func (m *mockClientURIRepo) DeleteByUUIDAndTenantID(context.Context, string, int64) error { return nil }

// namedRefs turns the names a test says the actor holds into rows with ID 0.
func namedRefs(names []string) []shared.PermissionRef {
	refs := make([]shared.PermissionRef, len(names))
	for i, n := range names {
		refs[i] = shared.PermissionRef{Name: n}
	}
	return refs
}

func (m *mockServiceRepo) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }

func (m *mockUserRepo) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }

func (m *mockClientRepo) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }

func (m *mockRoleRepo) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }
func (m *mockRoleRepo) FindActiveNonSystemByIDs(context.Context, int64, []int64) ([]Role, error) {
	return nil, nil
}
func (m *mockRolePermissionRepo) FindPermissionNamesByRoleID(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (m *mockRolePermissionRepo) FindPermissionRefsByRoleID(context.Context, int64) ([]shared.PermissionRef, error) {
	return nil, nil
}

func (m *mockClientRepo) FindActiveSystemByTenantIDAndName(context.Context, int64, string) (*Client, error) {
	return nil, nil
}
