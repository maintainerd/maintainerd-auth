package secpolicy

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecuritySettingsAuditRepository_FindBySecuritySettingID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE security_setting_id = \$1 ORDER BY created_at DESC`).
			WithArgs(int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"security_settings_audit_id", "security_settings_audit_uuid", "tenant_id", "security_setting_id", "change_type"}).
				AddRow(1, testResourceUUID, 1, 1, "update_mfa_config"))

		result, err := NewSecuritySettingsAuditRepository(db).FindBySecuritySettingID(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, "update_mfa_config", result[0].ChangeType)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE security_setting_id = \$1`).
			WithArgs(int64(1)).
			WillReturnError(assert.AnError)

		result, err := NewSecuritySettingsAuditRepository(db).FindBySecuritySettingID(context.Background(), 1)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSecuritySettingsAuditRepository_FindByTenantID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE tenant_id = \$1 ORDER BY created_at DESC`).
			WithArgs(int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"security_settings_audit_id", "security_settings_audit_uuid", "tenant_id", "security_setting_id", "change_type"}).
				AddRow(1, testResourceUUID, 1, 1, "update_mfa_config"))

		result, err := NewSecuritySettingsAuditRepository(db).FindByTenantID(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, "update_mfa_config", result[0].ChangeType)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE tenant_id = \$1`).
			WithArgs(int64(1)).
			WillReturnError(assert.AnError)

		result, err := NewSecuritySettingsAuditRepository(db).FindByTenantID(context.Background(), 1)
		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSecuritySettingsAuditRepository_FindPaginated(t *testing.T) {
	t.Run("with TenantID filter", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		tenantID := int64(1)

		mock.ExpectQuery(`SELECT count\(\*\) FROM "security_settings_audit" WHERE tenant_id = \$1`).
			WithArgs(tenantID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE tenant_id = \$1 ORDER BY created_at DESC LIMIT \$2`).
			WithArgs(tenantID, 10).
			WillReturnRows(sqlmock.NewRows([]string{"security_settings_audit_id", "security_settings_audit_uuid", "tenant_id", "security_setting_id", "change_type"}).
				AddRow(1, testResourceUUID, tenantID, 1, "update_mfa_config"))

		result, err := NewSecuritySettingsAuditRepository(db).FindPaginated(context.Background(), SecuritySettingsAuditRepositoryGetFilter{
			TenantID: &tenantID,
			Page:     1,
			Limit:    10,
		})
		require.NoError(t, err)
		require.Len(t, result.Data, 1)
		assert.Equal(t, "update_mfa_config", result.Data[0].ChangeType)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with all filters", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		tenantID := int64(1)
		securitySettingID := int64(5)
		changeType := "update_mfa_config"
		createdBy := int64(10)

		mock.ExpectQuery(`SELECT count\(\*\) FROM "security_settings_audit" WHERE security_setting_id = \$1 AND change_type = \$2 AND created_by = \$3 AND tenant_id = \$4`).
			WithArgs(securitySettingID, changeType, createdBy, tenantID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "security_settings_audit" WHERE security_setting_id = \$1 AND change_type = \$2 AND created_by = \$3 AND tenant_id = \$4 ORDER BY created_at DESC LIMIT \$5`).
			WithArgs(securitySettingID, changeType, createdBy, tenantID, 10).
			WillReturnRows(sqlmock.NewRows([]string{"security_settings_audit_id", "security_settings_audit_uuid", "tenant_id", "security_setting_id", "change_type"}).
				AddRow(1, testResourceUUID, tenantID, securitySettingID, changeType))

		result, err := NewSecuritySettingsAuditRepository(db).FindPaginated(context.Background(), SecuritySettingsAuditRepositoryGetFilter{
			TenantID:          &tenantID,
			SecuritySettingID: &securitySettingID,
			ChangeType:        &changeType,
			CreatedBy:         &createdBy,
			Page:              1,
			Limit:             10,
		})
		require.NoError(t, err)
		require.Len(t, result.Data, 1)
		assert.Equal(t, changeType, result.Data[0].ChangeType)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSecuritySettingsAuditRepository_Mutations(t *testing.T) {
	t.Run("FindByTenantID joins the transaction in ctx", func(t *testing.T) {
		db, mock := newSecpolicyMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`FROM "security_settings_audit"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
		mock.ExpectCommit()

		repo := NewSecuritySettingsAuditRepository(db)
		require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			_, err := repo.FindByTenantID(ctx, 1)
			return err
		}))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("NewSecuritySettingsAuditRepository returns non-nil", func(t *testing.T) {
		db, _ := newSecpolicyMockGormDB(t)
		repo := NewSecuritySettingsAuditRepository(db)
		assert.NotNil(t, repo)
	})
}
