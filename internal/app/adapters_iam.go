package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type iamClientRepo struct {
	*database.BaseRepository[iam.Client]
}

func newIAMClientRepo(db *gorm.DB) iam.ClientRepository {
	return &iamClientRepo{database.NewBaseRepository[iam.Client](db, "client_uuid", "client_id")}
}

func (r *iamClientRepo) WithTx(tx *gorm.DB) iam.ClientRepository {
	return &iamClientRepo{r.BaseRepository.WithTx(tx)}
}

type iamTenantRepo struct {
	*database.BaseRepository[iam.Tenant]
}

func newIAMTenantRepo(db *gorm.DB) iam.TenantRepository {
	return &iamTenantRepo{database.NewBaseRepository[iam.Tenant](db, "tenant_uuid", "tenant_id")}
}

func (r *iamTenantRepo) WithTx(tx *gorm.DB) iam.TenantRepository {
	return &iamTenantRepo{r.BaseRepository.WithTx(tx)}
}

type iamUserRepo struct {
	*database.BaseRepository[iam.User]
	// perms is the one effective-permissions query (user.UserRepository), so the
	// iam escalation guards and the user ones cannot drift apart (ARC-005).
	perms user.UserRepository
}

func newIAMUserRepo(db *gorm.DB, users user.UserRepository) iam.UserRepository {
	return &iamUserRepo{database.NewBaseRepository[iam.User](db, "user_uuid", "user_id"), users}
}

func (r *iamUserRepo) WithTx(tx *gorm.DB) iam.UserRepository {
	return &iamUserRepo{r.BaseRepository.WithTx(tx), r.perms.WithTx(tx)}
}

// EffectivePermissions resolves what the user can actually do in a tenant
// right now; see user.UserRepository.EffectivePermissions.
func (r *iamUserRepo) EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	return r.perms.EffectivePermissions(ctx, userID, tenantID)
}
