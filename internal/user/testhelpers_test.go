package user

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// mustUserService builds the user service with a recorder that discards its
// rows, unless the deps carry one.
func mustUserService(d UserServiceDeps) UserService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	svc, err := NewUserService(d)
	if err != nil {
		panic(err)
	}
	return svc
}

// adminUserSvc builds a userService with the repos the administrative paths
// touch, plus the sqlmock the raw table writes/reads run against.
func adminUserSvc(
	t *testing.T,
	userRepo *mockUserRepo,
	uiRepo *mockUserIdentityRepo,
	history UserPasswordHistoryRepository,
) (sqlmock.Sqlmock, UserService) {
	t.Helper()
	db, mock := newMockGormDB(t)
	svc := mustUserService(UserServiceDeps{DB: db, UserRepo: userRepo, UserIdentityRepo: uiRepo, UserRoleRepo: &mockUserRoleRepo{}, RoleRepo: &mockRoleRepo{}, TenantRepo: &mockTenantRepo{}, IdentityProviderRepo: &mockIdentityProviderRepo{}, ClientRepo: &mockClientRepo{}, CacheInvalidator: cache.NopInvalidator{}, PasswordHistoryRepo: history})
	return mock, svc
}

// adminTargetAndActor wires FindByUUID so the first call resolves the target
// user and every later call resolves the acting admin, both in tenant 1.
func adminTargetAndActor(repo *mockUserRepo, target *User) {
	calls := 0
	repo.findByUUIDFn = func(any, ...string) (*User, error) {
		calls++
		if calls == 1 {
			return target, nil
		}
		return userWithAccess(99, 1), nil
	}
}

func adminTargetUser() *User {
	return &User{
		UserID:         1,
		UserUUID:       uuid.New(),
		TenantID:       1,
		Username:       "target",
		Email:          "target@example.com",
		Status:         shared.StatusActive,
		UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1, IsSystem: true}}},
	}
}

// expectProviderLookup answers the tenant-scoped, non-deleted provider query.
func expectProviderLookup(mock sqlmock.Sqlmock, idpID int64, idpUUID uuid.UUID, status string) {
	mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{
			"identity_provider_id", "identity_provider_uuid", "tenant_id", "name", "provider", "status",
		}).AddRow(idpID, idpUUID, int64(1), "Google", "google", status))
}

// adminSetPlaintext is long and unusual enough to clear the default policy
// (min_length 12, min_strength_score 2, common-password blocklist).
const adminSetPlaintext = "lantern-otter-basalt-77"
