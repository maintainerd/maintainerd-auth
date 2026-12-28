package tenant

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type TenantMemberRepository interface {
	BaseRepositoryMethods[TenantMember]
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByTenantMemberUUID(ctx context.Context, uuid uuid.UUID) (*TenantMember, error)
	FindByTenantAndUser(ctx context.Context, tenantID int64, userID int64) (*TenantMember, error)
	FindByTenant(ctx context.Context, filter TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error)
	FindAllByUser(ctx context.Context, userID int64) ([]TenantMember, error)
	FindOwnerByTenantID(ctx context.Context, tenantID int64) (*TenantMember, error)
}

type TenantMemberRepositoryListFilter struct {
	TenantID  int64
	Role      *string
	Search    *string // part of a username, email or profile name
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type tenantMemberRepository struct {
	*BaseRepository[TenantMember]
}

func NewTenantMemberRepository(db *gorm.DB) TenantMemberRepository {
	return &tenantMemberRepository{
		BaseRepository: database.NewBaseRepository[TenantMember](db, "tenant_member_uuid", "tenant_member_id"),
	}
}

func (r *tenantMemberRepository) FindByTenantMemberUUID(ctx context.Context, uuid uuid.UUID) (*TenantMember, error) {
	var tu TenantMember
	err := r.Conn(ctx).Where("tenant_member_uuid = ?", uuid).First(&tu).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &tu, nil
}

func (r *tenantMemberRepository) FindByTenantAndUser(ctx context.Context, tenantID int64, userID int64) (*TenantMember, error) {
	var tu TenantMember
	err := r.Conn(ctx).Where("user_id = ?", userID).Scopes(database.TenantScope(tenantID)).First(&tu).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &tu, nil
}

func (r *tenantMemberRepository) FindByTenant(ctx context.Context, filter TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
	query := r.Conn(ctx).Model(&TenantMember{}).Scopes(database.TenantScope(filter.TenantID))
	if filter.Role != nil {
		query = query.Where("role = ?", *filter.Role)
	}
	if filter.Search != nil && *filter.Search != "" {
		like := "%" + database.EscapeLike(strings.ToLower(*filter.Search)) + "%"
		query = query.Where(`user_id IN (
			SELECT u.user_id FROM users u WHERE u.tenant_id = ? AND (lower(u.username) LIKE ? OR lower(u.email) LIKE ?
				OR EXISTS (SELECT 1 FROM profiles p WHERE p.user_id = u.user_id AND p.deleted_at IS NULL
					AND lower(concat_ws(' ', p.first_name, p.last_name, p.display_name)) LIKE ?)))`,
			filter.TenantID, like, like, like)
	}

	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[TenantMember](query, filter.Page, filter.Limit)
}

func (r *tenantMemberRepository) FindAllByUser(ctx context.Context, userID int64) ([]TenantMember, error) {
	var tus []TenantMember
	err := r.Conn(ctx).Where("user_id = ?", userID).Find(&tus).Error
	if err != nil {
		return nil, err
	}
	return tus, nil
}

func (r *tenantMemberRepository) FindOwnerByTenantID(ctx context.Context, tenantID int64) (*TenantMember, error) {
	var tu TenantMember
	err := r.Conn(ctx).Where("role = ?", "owner").Scopes(database.TenantScope(tenantID)).First(&tu).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &tu, nil
}
