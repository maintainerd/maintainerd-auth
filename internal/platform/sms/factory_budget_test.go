package sms

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// fakeConfigs is a ConfigSource: own holds per-tenant active configs, system is
// the system tenant's.
type fakeConfigs struct {
	own       map[int64]*Config
	system    *Config
	ownErr    error
	systemErr error
}

func (f *fakeConfigs) ActiveConfig(_ context.Context, tenantID int64) (*Config, error) {
	return f.own[tenantID], f.ownErr
}

func (f *fakeConfigs) SystemConfig(context.Context) (*Config, error) {
	return f.system, f.systemErr
}

func developmentEnv(t *testing.T) {
	t.Helper()
	origEnv := config.AppEnv
	config.AppEnv = "development" // the log provider config below is development-only
	t.Cleanup(func() { config.AppEnv = origEnv })
}

// PLT-003: every provider built from sms_config enforces that config's
// daily_send_limit, so SMS login, MFA and phone verification share one budget.
func TestNewProviderFromConfig_EnforcesDailySendLimit(t *testing.T) {
	security.InitRateLimiter(nil)
	security.ResetSMSDailyBudgetCounters()
	t.Cleanup(security.ResetSMSDailyBudgetCounters)
	developmentEnv(t)

	m := NewMessenger(&fakeConfigs{own: map[int64]*Config{7: {TenantID: 7, Provider: "log", DailySendLimit: 2}}}, nil, nil)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		p, err := NewProviderFromConfig(ctx, m, 7)
		require.NoError(t, err)
		require.NoError(t, p.Send(ctx, "+15550001111", "code"), "send %d is within the limit", i+1)
	}
	p, err := NewProviderFromConfig(ctx, m, 7)
	if err == nil {
		err = p.Send(ctx, "+15550001111", "code")
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "budget exceeded")
}

// PLT-003: the deployment-wide ceiling applies across tenants, including
// tenants whose own config sets no limit.
func TestNewProviderFromConfig_EnforcesGlobalDailyCeiling(t *testing.T) {
	security.InitRateLimiter(nil)
	security.ResetSMSDailyBudgetCounters()
	t.Cleanup(security.ResetSMSDailyBudgetCounters)
	origEnv, origGlobal := config.AppEnv, config.SMSGlobalDailyLimit
	config.AppEnv, config.SMSGlobalDailyLimit = "development", 2
	t.Cleanup(func() { config.AppEnv, config.SMSGlobalDailyLimit = origEnv, origGlobal })

	m := NewMessenger(&fakeConfigs{own: map[int64]*Config{
		7: {TenantID: 7, Provider: "log"}, 8: {TenantID: 8, Provider: "log"}, 9: {TenantID: 9, Provider: "log"},
	}}, nil, nil)

	ctx := context.Background()
	for _, tenant := range []int64{7, 8} {
		p, err := NewProviderFromConfig(ctx, m, tenant)
		require.NoError(t, err)
		require.NoError(t, p.Send(ctx, "+15550001111", "code"))
	}
	p, err := NewProviderFromConfig(ctx, m, 9)
	require.NoError(t, err)
	err = p.Send(ctx, "+15550001111", "code")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global")
}

// The tenant's own active config wins; without one the system tenant's backs it
// (and its budget scope), and with neither the lookup fails.
func TestNewProviderFromConfig_Fallbacks(t *testing.T) {
	security.InitRateLimiter(nil)
	security.ResetSMSDailyBudgetCounters()
	t.Cleanup(security.ResetSMSDailyBudgetCounters)
	developmentEnv(t)
	ctx := context.Background()
	sys := &Config{TenantID: 1, Provider: "log"}

	t.Run("own config", func(t *testing.T) {
		p, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{own: map[int64]*Config{7: {TenantID: 7, Provider: "log"}}, system: sys}, nil, nil), 7)
		require.NoError(t, err)
		assert.Equal(t, "tenant:7", p.(*budgetedProvider).scope)
	})
	t.Run("falls back to the system tenant", func(t *testing.T) {
		p, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{system: sys}, nil, nil), 7)
		require.NoError(t, err)
		assert.Equal(t, "tenant:1", p.(*budgetedProvider).scope)
	})
	t.Run("no config anywhere", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{}, nil, nil), 7)
		require.EqualError(t, err, "sms: no active sms_config for tenant 7 or system tenant")
	})
	t.Run("system lookup fails", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{systemErr: errors.New("down")}, nil, nil), 7)
		require.EqualError(t, err, "sms: no active sms_config for tenant 7 or system tenant")
	})
	t.Run("own lookup fails", func(t *testing.T) {
		boom := errors.New("down")
		_, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{ownErr: boom, system: sys}, nil, nil), 7)
		require.ErrorIs(t, err, boom)
		assert.Contains(t, err.Error(), "sms: lookup config for tenant 7")
	})
	t.Run("nil messenger or source", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, nil, 7)
		require.Error(t, err)
		_, err = NewProviderFromConfig(ctx, NewMessenger(nil, nil, nil), 7)
		require.Error(t, err)
	})
	t.Run("undecryptable token", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{own: map[int64]*Config{7: {TenantID: 7, Provider: "log", AuthTokenEncrypted: "not-ciphertext"}}}, nil, nil), 7)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sms: decrypt auth token")
	})
	t.Run("unknown provider", func(t *testing.T) {
		_, err := NewProviderFromConfig(ctx, NewMessenger(&fakeConfigs{own: map[int64]*Config{7: {TenantID: 7, Provider: "nope"}}}, nil, nil), 7)
		require.Error(t, err)
	})
}
