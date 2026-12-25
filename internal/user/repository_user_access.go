package user

import (
	"context"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// UserAccessRepository answers the questions an access change (a role,
// permission or API edit, a membership change) asks of the user domain: who
// held the role, which of their tokens to revoke, and which cache keys (the
// identity sub) to drop. iam consumes it through its own port
// (iam.UserAccessStore); the user domain owns the tables (ARC-004 row 6).
type UserAccessRepository interface {
	// UserIDsByRoleIDs returns the distinct users holding any of the roles.
	UserIDsByRoleIDs(ctx context.Context, roleIDs []int64) ([]int64, error)
	// RevokeTokens marks every token of the users revoked.
	RevokeTokens(ctx context.Context, userIDs []int64) error
	// IdentitySubs returns the distinct non-empty identity subs of the users.
	IdentitySubs(ctx context.Context, userIDs []int64) ([]string, error)
}

type userAccessRepository struct{ db *gorm.DB }

func NewUserAccessRepository(db *gorm.DB) UserAccessRepository {
	return &userAccessRepository{db: db}
}

func (r *userAccessRepository) UserIDsByRoleIDs(ctx context.Context, roleIDs []int64) ([]int64, error) {
	var userIDs []int64
	err := database.Conn(ctx, r.db).Model(&UserRole{}).
		Where("role_id IN ?", roleIDs).
		Distinct().
		Pluck("user_id", &userIDs).Error
	return userIDs, err
}

func (r *userAccessRepository) RevokeTokens(ctx context.Context, userIDs []int64) error {
	return database.Conn(ctx, r.db).Model(&UserToken{}).
		Where("user_id IN ?", userIDs).
		Update("is_revoked", true).Error
}

func (r *userAccessRepository) IdentitySubs(ctx context.Context, userIDs []int64) ([]string, error) {
	var subs []string
	err := database.Conn(ctx, r.db).Model(&UserIdentity{}).
		Where("user_id IN ? AND sub <> ''", userIDs).
		Distinct().
		Pluck("sub", &subs).Error
	return subs, err
}
