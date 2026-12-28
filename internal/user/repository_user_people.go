package user

import (
	"context"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// peopleSearchLimit bounds the users a log search by login looks for.
const peopleSearchLimit = 100

// PeopleReader names users for the lists of other packages, such as the
// sign-in log.
type PeopleReader struct{ db *gorm.DB }

// NewPeopleReader creates a PeopleReader backed by db.
func NewPeopleReader(db *gorm.DB) *PeopleReader {
	return &PeopleReader{db: db}
}

// FindPeople names the given users of one tenant.
func (r *PeopleReader) FindPeople(ctx context.Context, tenantID int64, userIDs []int64) ([]shared.PersonRef, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var people []shared.PersonRef
	err := r.db.WithContext(ctx).Model(&User{}).
		Select(`users.user_id, users.user_uuid,
			COALESCE(NULLIF(profiles.display_name, ''), NULLIF(CONCAT_WS(' ', profiles.first_name, profiles.last_name), ''), users.username, users.email) AS name,
			COALESCE(NULLIF(users.email, ''), users.username) AS login`).
		Joins("LEFT JOIN profiles ON profiles.user_id = users.user_id AND profiles.is_default = TRUE AND profiles.deleted_at IS NULL").
		Scopes(database.TenantScopeOn("users", tenantID)).
		Where("users.user_id IN ?", userIDs).
		Scan(&people).Error
	return people, err
}

// FindIDsByLoginPrefix finds users of one tenant by the start of their email or
// username.
func (r *PeopleReader) FindIDsByLoginPrefix(ctx context.Context, tenantID int64, prefix string) ([]int64, error) {
	var ids []int64
	like := database.EscapeLike(prefix) + "%"
	err := r.db.WithContext(ctx).Model(&User{}).
		Scopes(database.TenantScope(tenantID)).
		Where(`(email ILIKE ? ESCAPE '\' OR username ILIKE ? ESCAPE '\')`, like, like).
		Limit(peopleSearchLimit).
		Pluck("user_id", &ids).Error
	return ids, err
}
