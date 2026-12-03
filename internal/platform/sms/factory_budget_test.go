package sms

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// PLT-003: every provider built from sms_config enforces that config's
// daily_send_limit, so SMS login, MFA and phone verification share one budget.
func TestNewProviderFromDB_EnforcesDailySendLimit(t *testing.T) {
	security.InitRateLimiter(nil)
	security.ResetSMSDailyBudgetCounters()
	t.Cleanup(security.ResetSMSDailyBudgetCounters)
	origEnv := config.AppEnv
	config.AppEnv = "development" // the log provider row below is development-only
	t.Cleanup(func() { config.AppEnv = origEnv })

	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)

	columns := []string{"tenant_id", "provider", "account_sid", "auth_token_encrypted", "from_number", "status", "daily_send_limit"}
	for i := 0; i < 3; i++ {
		mock.ExpectQuery(`FROM "?sms_config"?`).
			WillReturnRows(sqlmock.NewRows(columns).AddRow(7, "log", "", "", "", "active", 2))
	}

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		p, err := NewProviderFromDB(ctx, db, 7)
		require.NoError(t, err)
		require.NoError(t, p.Send(ctx, "+15550001111", "code"), "send %d is within the limit", i+1)
	}
	p, err := NewProviderFromDB(ctx, db, 7)
	if err == nil {
		err = p.Send(ctx, "+15550001111", "code")
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "budget exceeded")
}

// PLT-003: the deployment-wide ceiling applies across tenants, including
// tenants whose own config sets no limit.
func TestNewProviderFromDB_EnforcesGlobalDailyCeiling(t *testing.T) {
	security.InitRateLimiter(nil)
	security.ResetSMSDailyBudgetCounters()
	t.Cleanup(security.ResetSMSDailyBudgetCounters)
	origEnv, origGlobal := config.AppEnv, config.SMSGlobalDailyLimit
	config.AppEnv, config.SMSGlobalDailyLimit = "development", 2
	t.Cleanup(func() { config.AppEnv, config.SMSGlobalDailyLimit = origEnv, origGlobal })

	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)

	columns := []string{"tenant_id", "provider", "account_sid", "auth_token_encrypted", "from_number", "status", "daily_send_limit"}
	for _, tenant := range []int64{7, 8, 9} {
		mock.ExpectQuery(`FROM "?sms_config"?`).
			WillReturnRows(sqlmock.NewRows(columns).AddRow(tenant, "log", "", "", "", "active", 0))
	}

	ctx := context.Background()
	for _, tenant := range []int64{7, 8} {
		p, err := NewProviderFromDB(ctx, db, tenant)
		require.NoError(t, err)
		require.NoError(t, p.Send(ctx, "+15550001111", "code"))
	}
	p, err := NewProviderFromDB(ctx, db, 9)
	require.NoError(t, err)
	err = p.Send(ctx, "+15550001111", "code")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global")
}
