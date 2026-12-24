package secpolicy

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const settingsByTenantSQL = `SELECT \* FROM "security_settings" WHERE tenant_id = \$1`

func settingsRow(tenantID int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"security_setting_id", "security_setting_uuid", "tenant_id"}).AddRow(1, testResourceUUID, tenantID)
}

func TestSettingsReadMemo(t *testing.T) {
	t.Run("one query per tenant under the memo", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(settingsByTenantSQL).WithArgs(int64(1), 1).WillReturnRows(settingsRow(1))
		mock.ExpectQuery(settingsByTenantSQL).WithArgs(int64(2), 1).WillReturnRows(settingsRow(2))
		repo := NewSecuritySettingRepository(db)
		ctx := WithSettingsReadMemo(context.Background())
		for i := 0; i < 3; i++ {
			ss, err := repo.FindByTenantID(ctx, 1)
			require.NoError(t, err)
			require.NotNil(t, ss)
			assert.Equal(t, int64(1), ss.TenantID)
		}
		// Another tenant is its own entry, and a nested call keeps the memo.
		ss, err := repo.FindByTenantID(WithSettingsReadMemo(ctx), 2)
		require.NoError(t, err)
		assert.Equal(t, int64(2), ss.TenantID)
		_, err = repo.FindByTenantID(ctx, 2)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("without the memo every call reads", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(settingsByTenantSQL).WillReturnRows(settingsRow(1))
		mock.ExpectQuery(settingsByTenantSQL).WillReturnRows(settingsRow(1))
		repo := NewSecuritySettingRepository(db)
		for i := 0; i < 2; i++ {
			_, err := repo.FindByTenantID(context.Background(), 1)
			require.NoError(t, err)
		}
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a missing row is remembered, a failed read is not", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(settingsByTenantSQL).WithArgs(int64(1), 1).WillReturnError(assert.AnError)
		mock.ExpectQuery(settingsByTenantSQL).WithArgs(int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"security_setting_id", "security_setting_uuid", "tenant_id"}))
		repo := NewSecuritySettingRepository(db)
		ctx := WithSettingsReadMemo(context.Background())
		_, err := repo.FindByTenantID(ctx, 1)
		require.Error(t, err)
		for i := 0; i < 2; i++ {
			ss, err := repo.FindByTenantID(ctx, 1)
			require.NoError(t, err)
			assert.Nil(t, ss)
		}
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a caller editing its copy does not edit the memo", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(settingsByTenantSQL).WillReturnRows(settingsRow(1))
		repo := NewSecuritySettingRepository(db)
		ctx := WithSettingsReadMemo(context.Background())
		first, err := repo.FindByTenantID(ctx, 1)
		require.NoError(t, err)
		first.TenantID = 99
		again, err := repo.FindByTenantID(ctx, 1)
		require.NoError(t, err)
		assert.Equal(t, int64(1), again.TenantID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
