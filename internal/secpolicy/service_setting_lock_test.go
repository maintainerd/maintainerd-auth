package secpolicy

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-013: a section save rewrites all seven config columns, so it must lock
// the row BEFORE reading it; otherwise a concurrent save of another section
// (MFA vs password) is reverted by whichever commits last.
func TestSecuritySettingService_UpdateConfig_LocksBeforeRead(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	repo := &mockSecuritySettingRepo{
		findByTenantIDFn: func(int64) (*SecuritySetting, error) { return nil, nil },
		createFn: func(e *SecuritySetting) (*SecuritySetting, error) {
			e.SecuritySettingID = 1
			return e, nil
		},
		findByUUIDFn: func(any, ...string) (*SecuritySetting, error) { return newSecSetting(1), nil },
	}
	svc := NewSecuritySettingService(db, repo, &mockSecuritySettingsAuditRepo{})
	_, err := svc.UpdateMFAConfig(context.Background(), 1, map[string]any{"mode": "optional"}, 10, "1.2.3.4", "agent")

	require.NoError(t, err)
	require.NotEmpty(t, repo.calls)
	assert.Equal(t, []string{"lock", "find"}, repo.calls[:2])
}

// DAT-017: '' is not a valid inet, so an update without a client IP failed its
// audit insert and rolled the settings change back. Absent values are NULL.
func TestSecuritySettingService_UpdateConfig_AuditStoresNullForMissingClientInfo(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	var audit *SecuritySettingsAudit
	repo := &mockSecuritySettingRepo{
		findByTenantIDFn: func(int64) (*SecuritySetting, error) { return nil, nil },
		createFn: func(e *SecuritySetting) (*SecuritySetting, error) {
			e.SecuritySettingID = 1
			return e, nil
		},
		findByUUIDFn: func(any, ...string) (*SecuritySetting, error) { return newSecSetting(1), nil },
	}
	auditRepo := &mockSecuritySettingsAuditRepo{createFn: func(a *SecuritySettingsAudit) (*SecuritySettingsAudit, error) {
		audit = a
		return a, nil
	}}
	_, err := NewSecuritySettingService(db, repo, auditRepo).
		UpdateMFAConfig(context.Background(), 1, map[string]any{"mode": "optional"}, 10, "", "")
	require.NoError(t, err)
	require.NotNil(t, audit)
	assert.Nil(t, audit.IPAddress)
	assert.Nil(t, audit.UserAgent)
}

func TestSecuritySettingRepository_LockByTenantID(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectExec(`SELECT 1 FROM security_settings WHERE tenant_id = \$1 FOR UPDATE`).
		WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, NewSecuritySettingRepository(db).LockByTenantID(context.Background(), 7))
	assert.NoError(t, mock.ExpectationsWereMet())
}
