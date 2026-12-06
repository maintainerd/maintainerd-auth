package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// Every user adapter query runs on the transaction ctx carries, so a user
// service's RunInTx covers them without a WithTx copy (ADR-0005).
func TestUserAdapters_JoinTheTransactionInCtx(t *testing.T) {
	cases := []struct {
		name   string
		insert bool
		call   func(context.Context, *gorm.DB) error
	}{
		{"system tenant", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserTenantRepo(db).FindSystem(ctx)
			return err
		}},
		{"role by name", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserRoleRepo(db).FindByNameAndTenantID(ctx, "registered", 1)
			return err
		}},
		{"client by uuid and tenant", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserClientRepo(db).FindByUUIDAndTenantID(ctx, uuid.New(), 1)
			return err
		}},
		{"default client", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserClientRepo(db).FindDefaultByTenantID(ctx, 1)
			return err
		}},
		{"client by identifier and provider", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserClientRepo(db).FindByClientIDAndIdentityProvider(ctx, "c", "p")
			return err
		}},
		{"client by identifier", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserClientRepo(db).FindByIdentifier(ctx, "c")
			return err
		}},
		{"clients by ids", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserClientRepo(db).FindByIDs(ctx, []int64{1, 2})
			return err
		}},
		{"identity provider by identifier", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserIDPRepo(db).FindByIdentifier(ctx, "p")
			return err
		}},
		{"default identity provider", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserIDPRepo(db).FindDefaultByTenantID(ctx, 1)
			return err
		}},
		{"create backup codes", true, func(ctx context.Context, db *gorm.DB) error {
			return newUserMFABackupCodeRepo(db).CreateBulk(ctx, []*user.UserMFABackupCode{{UserID: 1, CodeHash: "h"}})
		}},
		{"unused backup codes", false, func(ctx context.Context, db *gorm.DB) error {
			_, err := newUserMFABackupCodeRepo(db).FindUnusedByUserID(ctx, 1)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, done := newIdentityAdapterDB(t)
			defer done()
			mock.ExpectBegin()
			if tc.insert {
				mock.ExpectExec(`INSERT INTO "user_mfa_backup_codes"`).WillReturnResult(sqlmock.NewResult(1, 1))
			} else {
				mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			}
			mock.ExpectCommit()
			if err := database.RunInTx(context.Background(), db, func(ctx context.Context) error { return tc.call(ctx, db) }); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
