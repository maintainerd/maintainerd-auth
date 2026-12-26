package secpolicy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// A nil policy means lockout is OFF: internal/authn's login path early-returns
// before counting a failed attempt when LoadLockoutPolicy returns nil. So every
// assertion here is really "brute-force protection is still switched on".
func TestLoadLockoutPolicy_NeverDisablesLockoutOnFailure(t *testing.T) {
	t.Run("nil repo falls back to defaults", func(t *testing.T) {
		// INVERTED: this used to return nil, i.e. no lockout at all for every
		// call site constructed without a settings repository.
		cfg := LoadLockoutPolicy(context.Background(), nil, 1)
		require.NotNil(t, cfg)
		assert.True(t, cfg.Enabled)
		assert.Equal(t, 5, cfg.MaxFailedAttempts)
	})

	t.Run("repo error falls back to defaults", func(t *testing.T) {
		// INVERTED: a transient database error used to disable lockout for the
		// tenant entirely — unlimited online guessing, while the admin UI still
		// showed max_failed_attempts: 5.
		repo := &mockSecuritySettingRepo{
			findByTenantIDFn: func(int64) (*SecuritySetting, error) {
				return nil, errors.New("connection refused")
			},
		}
		cfg := LoadLockoutPolicy(context.Background(), repo, 1)
		require.NotNil(t, cfg)
		assert.True(t, cfg.Enabled)
		assert.Equal(t, 5, cfg.MaxFailedAttempts)
		assert.Equal(t, 30*time.Minute, cfg.LockoutDuration)
	})

	t.Run("unnormalizable stored config falls back to defaults", func(t *testing.T) {
		// INVERTED: a single stale config row used to switch lockout off.
		repo := &mockSecuritySettingRepo{
			findByTenantIDFn: func(int64) (*SecuritySetting, error) {
				return &SecuritySetting{
					LockoutConfig: datatypes.JSON(`{"max_failed_attempts":"not-a-number"}`),
				}, nil
			},
		}
		cfg := LoadLockoutPolicy(context.Background(), repo, 1)
		require.NotNil(t, cfg)
		assert.True(t, cfg.Enabled)
		assert.Equal(t, 5, cfg.MaxFailedAttempts)
	})

	t.Run("no settings row yet falls back to defaults", func(t *testing.T) {
		repo := &mockSecuritySettingRepo{
			findByTenantIDFn: func(int64) (*SecuritySetting, error) { return nil, nil },
		}
		cfg := LoadLockoutPolicy(context.Background(), repo, 1)
		require.NotNil(t, cfg)
		assert.True(t, cfg.Enabled)
	})

	t.Run("a valid stored config is still honoured over the defaults", func(t *testing.T) {
		repo := &mockSecuritySettingRepo{
			findByTenantIDFn: func(int64) (*SecuritySetting, error) {
				return &SecuritySetting{
					LockoutConfig: datatypes.JSON(`{"max_failed_attempts":3,"lockout_duration_minutes":10}`),
				}, nil
			},
		}
		cfg := LoadLockoutPolicy(context.Background(), repo, 1)
		require.NotNil(t, cfg)
		assert.Equal(t, 3, cfg.MaxFailedAttempts)
		assert.Equal(t, 10*time.Minute, cfg.LockoutDuration)
	})

	t.Run("an explicitly disabled policy is still honoured", func(t *testing.T) {
		// Falling back to defaults must not override a deliberate opt-out.
		repo := &mockSecuritySettingRepo{
			findByTenantIDFn: func(int64) (*SecuritySetting, error) {
				return &SecuritySetting{LockoutConfig: datatypes.JSON(`{"enabled":false}`)}, nil
			},
		}
		cfg := LoadLockoutPolicy(context.Background(), repo, 1)
		require.NotNil(t, cfg)
		assert.False(t, cfg.Enabled)
	})
}

// PLT-055: the defaults are weaker than a strict tenant's settings (MFA
// "optional", sign-up open), so a failed read is an error and never the defaults.
func TestLoadPolicies_FailedReadIsAnError(t *testing.T) {
	down := errors.New("connection refused")
	repo := &mockSecuritySettingRepo{findByTenantIDFn: func(int64) (*SecuritySetting, error) { return nil, down }}

	_, err := LoadMFAPolicy(context.Background(), repo, 1)
	require.ErrorIs(t, err, down)
	_, err = LoadRegistrationPolicy(context.Background(), repo, 1)
	require.ErrorIs(t, err, down)
	_, err = LoadPasswordPolicy(context.Background(), repo, 1)
	require.ErrorIs(t, err, down)

	// repo == nil keeps its documented contract: nil means "no settings
	// available, every method is allowed".
	policy, err := LoadMFAPolicy(context.Background(), nil, 1)
	require.NoError(t, err)
	assert.Nil(t, policy)
}

func TestLoadMFAPolicy_HonoursStoredEnforcedMode(t *testing.T) {
	repo := &mockSecuritySettingRepo{
		findByTenantIDFn: func(int64) (*SecuritySetting, error) {
			return &SecuritySetting{MFAConfig: datatypes.JSON(`{"mode":"enforced"}`)}, nil
		},
	}
	policy, err := LoadMFAPolicy(context.Background(), repo, 1)
	require.NoError(t, err)
	require.NotNil(t, policy)
	assert.Equal(t, "enforced", policy.Mode)
}

// A public client cannot hold a credential, so PKCE is the only thing between an
// observed authorization code and the victim's tokens. The resolver only ever
// ESCALATES, which meant a client row carrying require_pkce=false could not be
// raised by anything once a tenant turned the default off. RFC 9700 §2.1.1.
func TestResolveEffectiveTokenPolicy_PublicClientForcesPKCE(t *testing.T) {
	tenantPKCEOff := map[string]any{"require_pkce": false}

	t.Run("a tenant can turn PKCE off for a confidential client", func(t *testing.T) {
		policy, err := ResolveEffectiveTokenPolicy(tenantPKCEOff, SecuritySettingClientOverrides{})
		require.NoError(t, err)
		assert.False(t, policy.RequirePKCE)
	})

	t.Run("a public client is forced on regardless", func(t *testing.T) {
		policy, err := ResolveEffectiveTokenPolicy(tenantPKCEOff, SecuritySettingClientOverrides{PublicClient: true})
		require.NoError(t, err)
		assert.True(t, policy.RequirePKCE)
	})

	t.Run("a public client's own require_pkce=false cannot override it", func(t *testing.T) {
		off := false
		policy, err := ResolveEffectiveTokenPolicy(tenantPKCEOff, SecuritySettingClientOverrides{
			PublicClient: true,
			RequirePKCE:  &off,
		})
		require.NoError(t, err)
		assert.True(t, policy.RequirePKCE)
	})
}
