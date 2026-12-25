package mfa

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserMFAEmailRepository interface {
	FindByUserID(ctx context.Context, userID int64) (*UserMFAEmail, error)
	Create(ctx context.Context, record *UserMFAEmail) (*UserMFAEmail, error)
	Save(ctx context.Context, record *UserMFAEmail) error
	DeleteByUserID(ctx context.Context, userID int64) error
}

type userMFAEmailRepository struct {
	db *gorm.DB
}

func NewUserMFAEmailRepository(db *gorm.DB) UserMFAEmailRepository {
	return &userMFAEmailRepository{db: db}
}

func (r *userMFAEmailRepository) FindByUserID(ctx context.Context, userID int64) (*UserMFAEmail, error) {
	var record UserMFAEmail
	err := database.Conn(ctx, r.db).Where("user_id = ?", userID).First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &record, nil
}

func (r *userMFAEmailRepository) Create(ctx context.Context, record *UserMFAEmail) (*UserMFAEmail, error) {
	if err := database.Conn(ctx, r.db).Create(record).Error; err != nil {
		return nil, err
	}
	return record, nil
}

func (r *userMFAEmailRepository) Save(ctx context.Context, record *UserMFAEmail) error {
	return database.Conn(ctx, r.db).Save(record).Error
}

func (r *userMFAEmailRepository) DeleteByUserID(ctx context.Context, userID int64) error {
	return database.Conn(ctx, r.db).Where("user_id = ?", userID).Delete(&UserMFAEmail{}).Error
}
